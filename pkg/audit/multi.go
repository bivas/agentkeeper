package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// MultiAuditor fans Write/WriteBatch out to N constituent sinks. The
// primary (sinks[0]) is the durability tier — its error propagates to the
// caller. Secondaries (sinks[i>=1]) are best-effort: their errors are
// logged + counted but intentionally swallowed so the caller's request
// never fails after the file sink already accepted the event.
//
// Semantics are pinned by audit-http-sink.md §4 and Cross-Entity Invariant
// 3 (data-model.md): the primary MUST be a file-backed Auditor. The
// constructor refuses non-FileWriter primaries so an accidental
// [http, file] ordering cannot subvert SC-003 / Q2=A.
type MultiAuditor struct {
	logger *zap.Logger
	sinks  []Auditor

	tracer         trace.Tracer
	multiSpanName  string
	failureCounter metric.Int64Counter
	closed         sync.Once
}

var _ Auditor = (*MultiAuditor)(nil)

// newMultiAuditor validates the [primary] + secondaries shape and returns a
// MultiAuditor that's ready for concurrent use. Returns an error when no
// sinks are passed, when sinks[0] is not a *FileWriter (Cross-Entity
// Invariant 3), or when the OTel meter cannot be initialised.
func newMultiAuditor(logger *zap.Logger, sinks ...Auditor) (*MultiAuditor, error) {
	if logger == nil {
		return nil, errors.New("audit.NewMultiAuditor: logger is required")
	}
	if len(sinks) == 0 {
		return nil, errors.New("audit.NewMultiAuditor: at least one sink is required")
	}
	if _, ok := sinks[0].(*FileWriter); !ok {
		return nil, errors.New("audit.NewMultiAuditor: primary sink (sinks[0]) MUST be a *FileWriter (Cross-Entity Invariant 3)")
	}

	meter := otel.Meter(meterName)
	failureCounter, err := meter.Int64Counter("audit_multi_sink_failures_total",
		metric.WithDescription("Total best-effort secondary-sink failures observed by the MultiAuditor"),
		metric.WithUnit("{failure}"))
	if err != nil {
		return nil, fmt.Errorf("audit.NewMultiAuditor: initialising metrics: %w", err)
	}

	return &MultiAuditor{
		logger:         logger,
		sinks:          append([]Auditor(nil), sinks...),
		tracer:         otel.Tracer(tracerName),
		multiSpanName:  "audit.MultiAuditor.Write",
		failureCounter: failureCounter,
	}, nil
}

// Write delegates to the primary sink first; on success, it fans out to
// every secondary and swallows their individual failures. The primary's
// WriteResult is returned to the caller verbatim.
func (m *MultiAuditor) Write(ctx context.Context, e Event) (WriteResult, error) {
	ctx, span := m.tracer.Start(ctx, m.multiSpanName,
		trace.WithAttributes(attribute.Int("sinks_count", len(m.sinks))),
	)
	defer span.End()

	primary, err := m.sinks[0].Write(ctx, e)
	if err != nil {
		return WriteResult{}, err
	}

	if primary.ID != "" {
		span.SetAttributes(attribute.String("event.id", primary.ID))
	}

	// FR-061 / Finding 1b — the FileWriter primary mutates a copy of
	// Event (Go pass-by-value), so the caller's `e` reaches us still
	// carrying ID == "". Backfill the primary-assigned ID before
	// fanning out to secondaries so the HTTP sink can emit the
	// `X-Agentkeeper-Request-Id` header per audit-http-sink.md §1.
	e.ID = primary.ID

	for i := 1; i < len(m.sinks); i++ {
		if _, sinkErr := m.sinks[i].Write(ctx, e); sinkErr != nil {
			m.recordSecondaryFailure(ctx, i, primary.ID, sinkErr)
		}
	}

	return primary, nil
}

// WriteBatch fans out per-sink delegation so the file-sink can amortise
// fsync cost while the HTTP sink can pipeline POSTs. Secondary failures
// surface only via metrics + logs; the primary's []BatchResult is the
// caller-visible source of truth.
func (m *MultiAuditor) WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error) {
	// Symmetric with Write (line 75) — Finding 13 / QR-L2: WriteBatch
	// MUST emit a trace span so operators chasing batched-emission
	// anomalies have a correlation surface alongside the
	// audit_multi_sink_failures_total counter.
	ctx, span := m.tracer.Start(ctx, "audit.MultiAuditor.WriteBatch",
		trace.WithAttributes(
			attribute.Int("sinks_count", len(m.sinks)),
			attribute.Int("batch_size", len(events)),
		),
	)
	defer span.End()

	primary, err := m.sinks[0].WriteBatch(ctx, events)
	if err != nil {
		return nil, err
	}

	// FR-061 / Finding 1b — mirror Write's primary-ID backfill for
	// batched secondaries without mutating the caller-owned events slice.
	backfilled := make([]Event, len(events))
	copy(backfilled, events)
	for i := range backfilled {
		if i < len(primary) && primary[i].Accepted && primary[i].ID != "" {
			backfilled[i].ID = primary[i].ID
		}
	}

	for i := 1; i < len(m.sinks); i++ {
		if _, sinkErr := m.sinks[i].WriteBatch(ctx, backfilled); sinkErr != nil {
			m.recordSecondaryFailure(ctx, i, "", sinkErr)
		}
	}
	return primary, nil
}

// Close calls Close on every constituent sink in reverse declaration order
// (LIFO — secondary first, primary last) so an in-flight HTTP retry sees
// the file sink still open. Returns the first non-nil error encountered;
// subsequent close errors are logged but not returned.
//
// Close is idempotent: a sync.Once guards the actual close path so
// callers may invoke it from both shutdownAll and a deferred fall-back.
func (m *MultiAuditor) Close(ctx context.Context) error {
	var firstErr error
	m.closed.Do(func() {
		for i := len(m.sinks) - 1; i >= 0; i-- {
			if err := m.sinks[i].Close(ctx); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				m.logger.Warn("audit.multi.close_error",
					zap.Int("sink_index", i),
					zap.Error(err),
				)
			}
		}
	})
	return firstErr
}

// Health gates the composite Healthy / WriterReady on the primary sink
// per audit-http-sink.md §4 Health (FR-061 / Finding 4 / QR-L1). The
// primary is the durability tier — if it's healthy, the MultiAuditor
// is healthy regardless of secondary degradation. Secondary
// unhealthiness is observable via the audit_multi_sink_failures_total
// counter and the `audit.multi.secondary_unhealthy` Warn log; flipping
// /healthz on a degraded best-effort tier would mis-signal a primary
// failure to operators.
//
// The primary's CurrentFile / FileSizeBytes are surfaced verbatim so
// /healthz consumers can still read the durability tier's vitals.
func (m *MultiAuditor) Health() HealthStatus {
	status := m.sinks[0].Health()
	for i := 1; i < len(m.sinks); i++ {
		if secondary := m.sinks[i].Health(); !secondary.Healthy {
			m.logger.Warn("audit.multi.secondary_unhealthy",
				zap.Int("sink_index", i),
				zap.Bool("primary_healthy", status.Healthy),
			)
		}
	}
	return status
}

func (m *MultiAuditor) recordSecondaryFailure(ctx context.Context, idx int, eventID string, err error) {
	m.logger.Warn("audit.multi.sink_failure",
		zap.Int("sink_index", idx),
		zap.String("event_id", eventID),
		zap.Error(err),
	)
	m.failureCounter.Add(ctx, 1,
		metric.WithAttributes(
			attribute.Int("sink_index", idx),
			attribute.String("error_kind", classifySecondaryErr(err)),
		),
	)
}

// classifySecondaryErr maps a secondary-sink Write error to a small,
// stable label set so the audit_multi_sink_failures_total counter has
// bounded cardinality. Anything not matched here is "other".
func classifySecondaryErr(err error) string {
	if err == nil {
		return "ok"
	}
	switch {
	case errors.Is(err, ErrAuditorRejected):
		return "rejected"
	case errors.Is(err, ErrEmissionFailed):
		return "emission_failed"
	case errors.Is(err, ErrWriterUnavailable):
		return "writer_unavailable"
	case errors.Is(err, ErrBatchTooLarge):
		return "batch_too_large"
	case errors.Is(err, context.Canceled):
		return "ctx_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "ctx_deadline"
	}
	if msg := err.Error(); strings.Contains(msg, "validation") {
		return "validation"
	}
	return "other"
}
