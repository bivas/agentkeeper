package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

const (
	// httpDefaultTimeout / httpDefaultMaxAttempts pin the §2 defaults
	// (audit-http-sink.md). Backoff defaults live as a package-level
	// `var` (httpDefaultBackoffs) below because Go disallows slice
	// literals as constants.
	httpDefaultTimeout     = 5 * time.Second
	httpMinTimeout         = 1 * time.Second
	httpMaxTimeout         = 30 * time.Second
	httpDefaultMaxAttempts = 4
	httpMinMaxAttempts     = 1
	httpMaxMaxAttempts     = 10
	httpJitterPercent      = 20      // ±20% symmetric jitter applied at sleep time
	httpBodyLogLimit       = 1 << 10 // 1 KiB cap on body excerpts in 4xx warn logs
	httpEventsPath         = "/v1/events"

	// httpSinkSpanName is the span emitted per Write attempt sequence.
	httpSinkSpanName = "audit.HTTPSink.Write"
)

// httpDefaultBackoffs is the §2-pinned retry schedule (before jitter).
// Mutating this slice is not allowed at runtime; constructors always copy
// the value into a per-instance slice so a caller passing nil cannot share
// state with another caller.
var httpDefaultBackoffs = []time.Duration{
	100 * time.Millisecond,
	500 * time.Millisecond,
	2 * time.Second,
}

// HTTPSink is an Auditor implementation that POSTs each Event to
// {BaseURL}/v1/events with the bounded retry policy pinned in
// specs/010-kind-up-dev/contracts/audit-http-sink.md §1 + §2.
//
// Concurrency contract: Write / WriteBatch / Health / Close are safe for
// concurrent use. The retry loop is fully synchronous within the calling
// goroutine — there is no in-process queue or background worker (forbidden
// pattern §7.4).
type HTTPSink struct {
	cfg        HTTPConfig
	logger     *zap.Logger
	httpClient *http.Client
	userAgent  string

	tracer     trace.Tracer
	propagator propagation.TextMapPropagator

	emitTotal    metric.Int64Counter
	emitDuration metric.Float64Histogram
	emitAttempts metric.Int64Histogram

	mu      sync.RWMutex
	closed  bool
	healthy bool

	// rand is per-instance to keep tests deterministic when callers swap
	// it. Production constructions seed from time.Now().UnixNano(); tests
	// can replace via the test-only seam in http_sink_test.go.
	randMu sync.Mutex
	rand   *rand.Rand
}

var _ Auditor = (*HTTPSink)(nil)

// newHTTPSink validates cfg, fills defaults, and returns a ready HTTPSink.
// Returns an error when BaseURL is empty (the file-only mode is the
// caller's responsibility — the HTTP sink doesn't support a no-op state)
// or when the OTel meter cannot be initialised.
func newHTTPSink(cfg HTTPConfig, logger *zap.Logger) (*HTTPSink, error) {
	if logger == nil {
		return nil, errors.New("audit.NewHTTPAuditor: logger is required")
	}
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, errors.New("audit.NewHTTPAuditor: BaseURL is required")
	}

	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")

	if cfg.Timeout == 0 {
		cfg.Timeout = httpDefaultTimeout
	}
	if cfg.Timeout < httpMinTimeout || cfg.Timeout > httpMaxTimeout {
		return nil, fmt.Errorf("audit.NewHTTPAuditor: Timeout %s out of range [%s, %s]",
			cfg.Timeout, httpMinTimeout, httpMaxTimeout)
	}

	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = httpDefaultMaxAttempts
	}
	if cfg.MaxAttempts < httpMinMaxAttempts || cfg.MaxAttempts > httpMaxMaxAttempts {
		return nil, fmt.Errorf("audit.NewHTTPAuditor: MaxAttempts %d out of range [%d, %d]",
			cfg.MaxAttempts, httpMinMaxAttempts, httpMaxMaxAttempts)
	}

	if len(cfg.Backoffs) == 0 {
		cfg.Backoffs = append([]time.Duration(nil), httpDefaultBackoffs...)
	} else {
		cfg.Backoffs = append([]time.Duration(nil), cfg.Backoffs...)
	}
	if got, want := len(cfg.Backoffs), cfg.MaxAttempts-1; got != want {
		return nil, fmt.Errorf("audit.NewHTTPAuditor: len(Backoffs)=%d but MaxAttempts-1=%d", got, want)
	}
	for i := 1; i < len(cfg.Backoffs); i++ {
		if cfg.Backoffs[i] < cfg.Backoffs[i-1] {
			return nil, fmt.Errorf("audit.NewHTTPAuditor: Backoffs must monotonically increase (Backoffs[%d]=%s < Backoffs[%d]=%s)",
				i, cfg.Backoffs[i], i-1, cfg.Backoffs[i-1])
		}
	}

	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: cfg.Timeout}
	}

	service := cfg.Service
	if service == "" {
		service = "unknown"
	}
	version := cfg.Version
	if version == "" {
		version = "0.0.0"
	}

	s := &HTTPSink{
		cfg:        cfg,
		logger:     logger,
		httpClient: client,
		userAgent:  fmt.Sprintf("agentkeeper-audit/%s/%s", service, version),
		tracer:     otel.Tracer(tracerName),
		propagator: otel.GetTextMapPropagator(),
		healthy:    true,
		rand:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}

	if err := s.initMetrics(); err != nil {
		return nil, fmt.Errorf("audit.NewHTTPAuditor: initialising metrics: %w", err)
	}

	return s, nil
}

func (s *HTTPSink) initMetrics() error {
	meter := otel.Meter(meterName)

	var err error
	s.emitTotal, err = meter.Int64Counter("audit_http_emit_total",
		metric.WithDescription("Total audit HTTP sink emissions, classified by status"),
		metric.WithUnit("{emission}"))
	if err != nil {
		return err
	}

	s.emitDuration, err = meter.Float64Histogram("audit_http_emit_duration_seconds",
		metric.WithDescription("Duration of audit HTTP sink emissions, classified by status"),
		metric.WithUnit("s"))
	if err != nil {
		return err
	}

	s.emitAttempts, err = meter.Int64Histogram("audit_http_emit_attempts",
		metric.WithDescription("Distribution of attempts per audit HTTP sink Write"),
		metric.WithUnit("{attempt}"))
	if err != nil {
		return err
	}

	return nil
}

// Write validates + sanitises the event, then POSTs the JSON body to
// {BaseURL}/v1/events with the bounded retry schedule. Returns
// ErrAuditorRejected on a 4xx (other than 408 / 429), ErrEmissionFailed when
// the schedule is exhausted, or the wrapped ctx error when ctx cancels mid
// flight. On success the returned WriteResult.ID and WriteResult.Timestamp
// are intentionally zero — the file sink (the durable tier) is the source
// of truth for the caller's persisted-event identity (audit-http-sink.md §1
// "Body" + §4 Write).
func (s *HTTPSink) Write(ctx context.Context, event Event) (WriteResult, error) {
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		return WriteResult{}, ErrWriterUnavailable
	}
	s.mu.RUnlock()

	if err := Validate(event); err != nil {
		return WriteResult{}, err
	}

	event = Sanitize(event, s.logger)
	// audit-http-sink.md §1 Headers requires X-Agentkeeper-Request-Id
	// to echo the FileWriter-assigned event.id for log correlation on
	// the auditor side. §1 Body requires the wire body to ship id
	// empty + timestamp zero (the auditor populates both server-side).
	// Capture the inbound ID into capturedID BEFORE the body reset so
	// the header invariant survives. Pre-T120 the reset stripped the
	// ID before the retry loop consumed it, leaving every POST with
	// an empty header.
	capturedID := event.ID
	event.ID = ""
	event.Timestamp = time.Time{}

	body, err := json.Marshal(event)
	if err != nil {
		return WriteResult{}, fmt.Errorf("audit.HTTPSink: marshalling event: %w", err)
	}

	endpoint := s.cfg.BaseURL + httpEventsPath

	ctx, span := s.tracer.Start(ctx, httpSinkSpanName,
		trace.WithAttributes(
			attribute.String("auditor.base_url", s.cfg.BaseURL),
		),
	)
	defer span.End()

	start := time.Now()
	attempts := 0
	var lastErr error

	for attempt := 1; attempt <= s.cfg.MaxAttempts; attempt++ {
		if ctxErr := ctx.Err(); ctxErr != nil {
			lastErr = errors.Join(ErrEmissionFailed, ctxErr)
			break
		}

		attempts = attempt
		retryAfter, err := s.doAttempt(ctx, endpoint, body, capturedID)
		switch {
		case err == nil:
			s.recordSuccess(ctx, start, attempts, endpoint, capturedID)
			return WriteResult{}, nil

		case errors.Is(err, ErrAuditorRejected):
			s.recordRejected(ctx, start, attempts, endpoint, capturedID, err)
			return WriteResult{}, err

		default:
			lastErr = err
			if attempt == s.cfg.MaxAttempts {
				// Bare break exits the inner switch (Go switch
				// semantics); the surrounding for terminates on
				// the next iteration's `attempt <= MaxAttempts`
				// check. The `goto exhausted` below is the
				// authoritative loop-exit path when ctx
				// cancels mid-sleep — see Finding 14 / QR-L3.
				break
			}
			sleep := s.computeBackoff(attempt-1, retryAfter)
			s.logger.Warn("audit.http.retry",
				zap.String("event_id", capturedID),
				zap.String("endpoint", endpoint),
				zap.Int("attempt", attempt),
				zap.Int64("next_backoff_ms", sleep.Milliseconds()),
				zap.Error(err),
			)
			if waitErr := s.sleepRespectingCtx(ctx, sleep); waitErr != nil {
				lastErr = errors.Join(ErrEmissionFailed, waitErr)
				goto exhausted
			}
		}
	}

exhausted:
	s.recordFailure(ctx, start, attempts, endpoint, capturedID, lastErr)

	if errors.Is(lastErr, ErrEmissionFailed) {
		return WriteResult{}, lastErr
	}
	return WriteResult{}, errors.Join(ErrEmissionFailed, lastErr)
}

// doAttempt issues a single POST and classifies the response. Returns
// (retryAfter, nil) on 2xx, (0, ErrAuditorRejected) on terminal 4xx, or
// (retryAfter, transient-err) for 408/429/5xx/network — the caller then
// decides whether the budget allows a retry.
func (s *HTTPSink) doAttempt(ctx context.Context, endpoint string, body []byte, eventID string) (time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("building request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", s.userAgent)
	if eventID != "" {
		req.Header.Set("X-Agentkeeper-Request-Id", eventID)
	}
	// W3C trace context — auditor side correlates POST → server span.
	s.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _, _ = io.Copy(io.Discard, resp.Body); _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return 0, nil
	case resp.StatusCode == http.StatusTooManyRequests:
		return parseRetryAfter(resp.Header.Get("Retry-After")), fmt.Errorf("auditor 429: %s", resp.Status)
	case resp.StatusCode == http.StatusRequestTimeout:
		return 0, fmt.Errorf("auditor 408: %s", resp.Status)
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		bodyBytes := readLimited(resp.Body, httpBodyLogLimit)
		return 0, fmt.Errorf("%w: status=%d body=%s", ErrAuditorRejected, resp.StatusCode, truncateForLog(string(bodyBytes)))
	case resp.StatusCode >= 500 && resp.StatusCode < 600:
		return 0, fmt.Errorf("auditor %d: %s", resp.StatusCode, resp.Status)
	default:
		return 0, fmt.Errorf("auditor unexpected status %d: %s", resp.StatusCode, resp.Status)
	}
}

// computeBackoff returns the next sleep duration with ±jitterPercent
// symmetric jitter applied. Zero-clamped so a degenerate jitter draw never
// produces a negative duration. When retryAfter > 0 the schedule clamps to
// min(retryAfter, scheduled+jitter) per audit-http-sink.md §1 "429".
func (s *HTTPSink) computeBackoff(idx int, retryAfter time.Duration) time.Duration {
	if idx >= len(s.cfg.Backoffs) {
		idx = len(s.cfg.Backoffs) - 1
	}
	base := s.cfg.Backoffs[idx]
	jitterRange := int64(base) * int64(httpJitterPercent) / 100
	var jitter int64
	if jitterRange > 0 {
		s.randMu.Lock()
		jitter = s.rand.Int63n(2*jitterRange+1) - jitterRange
		s.randMu.Unlock()
	}
	sleep := time.Duration(int64(base) + jitter)
	if sleep < 0 {
		sleep = 0
	}
	if retryAfter > 0 && retryAfter < sleep {
		sleep = retryAfter
	}
	return sleep
}

// sleepRespectingCtx sleeps for d but never past ctx.Done(). Returns
// ctx.Err() if ctx cancels mid-sleep so the caller can surface
// ErrEmissionFailed wrapping the cancellation.
func (s *HTTPSink) sleepRespectingCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	if dl, ok := ctx.Deadline(); ok {
		remaining := time.Until(dl)
		if remaining <= 0 {
			return ctx.Err()
		}
		if remaining < d {
			d = remaining
		}
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *HTTPSink) recordSuccess(ctx context.Context, start time.Time, attempts int, endpoint, eventID string) {
	latency := time.Since(start)
	s.emitTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "success")))
	if attempts > 1 {
		s.emitTotal.Add(ctx, int64(attempts-1), metric.WithAttributes(attribute.String("status", "retry")))
	}
	s.emitDuration.Record(ctx, latency.Seconds(), metric.WithAttributes(attribute.String("status", "success")))
	s.emitAttempts.Record(ctx, int64(attempts))
	s.logger.Info("audit.http.emit",
		zap.String("event_id", eventID),
		zap.String("endpoint", endpoint),
		zap.Int("attempts", attempts),
		zap.Int64("latency_ms", latency.Milliseconds()),
	)
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		span.SetAttributes(
			attribute.String("event.id", eventID),
			attribute.Int("attempts", attempts),
			attribute.String("status", "success"),
		)
	}
}

func (s *HTTPSink) recordRejected(ctx context.Context, start time.Time, attempts int, endpoint, eventID string, err error) {
	latency := time.Since(start)
	s.emitTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "rejected")))
	s.emitDuration.Record(ctx, latency.Seconds(), metric.WithAttributes(attribute.String("status", "rejected")))
	s.emitAttempts.Record(ctx, int64(attempts))
	s.logger.Warn("audit.http.rejected",
		zap.String("event_id", eventID),
		zap.String("endpoint", endpoint),
		zap.Error(err),
	)
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		span.SetAttributes(
			attribute.String("event.id", eventID),
			attribute.Int("attempts", attempts),
			attribute.String("status", "rejected"),
		)
	}
}

func (s *HTTPSink) recordFailure(ctx context.Context, start time.Time, attempts int, endpoint, eventID string, err error) {
	latency := time.Since(start)
	s.emitTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "failure")))
	s.emitDuration.Record(ctx, latency.Seconds(), metric.WithAttributes(attribute.String("status", "failure")))
	s.emitAttempts.Record(ctx, int64(attempts))
	s.logger.Error("audit.http.failed",
		zap.String("event_id", eventID),
		zap.String("endpoint", endpoint),
		zap.Int("attempts", attempts),
		zap.Error(err),
	)
	if span := trace.SpanFromContext(ctx); span.SpanContext().IsValid() {
		span.SetAttributes(
			attribute.String("event.id", eventID),
			attribute.Int("attempts", attempts),
			attribute.String("status", "failure"),
		)
	}
}

// WriteBatch delegates per-event Write under the same retry schedule. The
// returned []BatchResult mirrors FileWriter.WriteBatch shape so the
// MultiAuditor can pair file + http delegates without reshape.
func (s *HTTPSink) WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error) {
	if len(events) > 1000 {
		return nil, ErrBatchTooLarge
	}
	results := make([]BatchResult, len(events))
	for i, ev := range events {
		results[i].Index = i
		_, err := s.Write(ctx, ev)
		if err != nil {
			results[i].Accepted = false
			results[i].Error = err
		} else {
			results[i].Accepted = true
		}
	}
	return results, nil
}

// Close marks the sink unavailable for new Writes. The underlying
// *http.Client has no resources to release; outstanding requests respect
// their per-attempt context. Close is idempotent.
func (s *HTTPSink) Close(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.healthy = false
	return nil
}

// Health reports whether the sink is currently accepting writes. The HTTP
// sink does not run an active health probe — callers requiring a deeper
// check should pair it with a primary file sink (the MultiAuditor's
// logical-AND of constituent sinks gates /healthz semantics).
func (s *HTTPSink) Health() HealthStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return HealthStatus{
		Healthy:     s.healthy && !s.closed,
		WriterReady: s.healthy && !s.closed,
	}
}

// parseRetryAfter parses the Retry-After header value per RFC 9110 §10.2.3.
// Supports the "delta-seconds" form (the only one §1 of the contract
// requires honour). HTTP-date is intentionally not parsed — defensive
// against header-injection style attacks. Returns 0 when the header is
// absent or unparseable.
func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs <= 0 {
		return 0
	}
	return time.Duration(secs) * time.Second
}

func readLimited(r io.Reader, n int64) []byte {
	buf, _ := io.ReadAll(io.LimitReader(r, n))
	return buf
}

func truncateForLog(s string) string {
	const maxLen = 256
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "...(truncated)"
}
