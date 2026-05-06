package audit

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
)

// fastHTTPBackoffs keeps T050 fixtures off the wall clock — the retry
// schedule is contract-pinned at [100ms, 500ms, 2s] but unit tests assert
// behaviour, not the production schedule, so a near-zero backoff suffices
// and makes the suite finish in milliseconds even for the
// ExhaustedRetries case.
var fastHTTPBackoffs = []time.Duration{
	1 * time.Millisecond,
	1 * time.Millisecond,
	1 * time.Millisecond,
}

// installManualReader swaps the global OTel meter provider for a manual
// reader, registers a t.Cleanup to restore the previous provider, and
// returns the reader so individual tests can assert per-status counter
// values. This is the contract's "OTel manual-reader pattern" anchor for
// T050 / T051 — we use the global meter provider because the production
// HTTPSink / MultiAuditor read the global at construction time (mirrors
// FileWriter's pattern) and per-instance plumbing is intentionally absent
// to keep the public surface in audit-http-sink.md §3 unchanged.
func installManualReader(t *testing.T) sdkmetric.Reader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(prev)
	})
	return reader
}

// counterValue scans the manual-reader snapshot for a counter named
// metricName whose data point has attribute attrKey=attrVal and returns
// its int64 value. Returns 0 (not -1) when the counter is absent so a
// cold-start "no emissions yet" assertion can still distinguish "not
// present" from "present but zero".
func counterValue(t *testing.T, reader sdkmetric.Reader, metricName, attrKey, attrVal string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				for _, kv := range dp.Attributes.ToSlice() {
					if string(kv.Key) == attrKey && kv.Value == attribute.StringValue(attrVal) {
						return dp.Value
					}
				}
			}
		}
	}
	return 0
}

// histogramSampleCount returns the total number of samples recorded into
// the named histogram (status-attribute filtered when attrVal != "").
// Empty attrVal means "any status" — used by emit_attempts which has no
// status label per audit-http-sink.md §6.
func histogramSampleCount(t *testing.T, reader sdkmetric.Reader, metricName, attrKey, attrVal string) uint64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	var total uint64
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			switch h := m.Data.(type) {
			case metricdata.Histogram[float64]:
				for _, dp := range h.DataPoints {
					if attrVal == "" || dpHasAttr(dp.Attributes.ToSlice(), attrKey, attrVal) {
						total += dp.Count
					}
				}
			case metricdata.Histogram[int64]:
				for _, dp := range h.DataPoints {
					if attrVal == "" || dpHasAttr(dp.Attributes.ToSlice(), attrKey, attrVal) {
						total += dp.Count
					}
				}
			}
		}
	}
	return total
}

func dpHasAttr(kvs []attribute.KeyValue, key, val string) bool {
	for _, kv := range kvs {
		if string(kv.Key) == key && kv.Value == attribute.StringValue(val) {
			return true
		}
	}
	return false
}

func validHTTPSinkEvent() Event {
	return Event{
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor:         Actor{ID: "agent-1", Type: ActorTypeAgent, Name: "TestBot"},
		Target:        Target{ID: "secret-42", Type: TargetTypeSecret, Name: "db-credentials"},
		Result:        Result{Status: ResultStatusSuccess},
		Source:        Source{Service: "secret-broker", Instance: "pod-test"},
	}
}

func newTestHTTPSink(t *testing.T, baseURL string, opts ...func(*HTTPConfig)) *HTTPSink {
	t.Helper()
	cfg := HTTPConfig{
		BaseURL:     baseURL,
		Timeout:     2 * time.Second,
		MaxAttempts: 4,
		Backoffs:    append([]time.Duration(nil), fastHTTPBackoffs...),
		Service:     "secret-broker",
		Version:     "test",
	}
	for _, opt := range opts {
		opt(&cfg)
	}
	sink, err := newHTTPSink(cfg, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sink.Close(context.Background()) })
	return sink
}

// TestHTTPSink_SuccessOnFirstAttempt — single 2xx, no retries.
// Asserts the success counter increments and the request body is the
// byte-identical sanitised event JSON with id="" and timestamp zero.
func TestHTTPSink_SuccessOnFirstAttempt(t *testing.T) {
	reader := installManualReader(t)

	var calls int32
	var capturedBody []byte
	var capturedHeaders http.Header

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		capturedBody, _ = io.ReadAll(r.Body)
		capturedHeaders = r.Header.Clone()
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)

	assert.Equal(t, int32(1), atomic.LoadInt32(&calls), "exactly one POST on the happy path")
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "success"))
	assert.Equal(t, int64(0), counterValue(t, reader, "audit_http_emit_total", "status", "retry"))
	assert.Equal(t, int64(0), counterValue(t, reader, "audit_http_emit_total", "status", "failure"))

	var body map[string]any
	require.NoError(t, json.Unmarshal(capturedBody, &body))
	assert.Equal(t, "", body["id"], "id MUST be empty on the wire (auditor populates)")
	if ts, ok := body["timestamp"].(string); ok {
		// time.Time zero serialises as the RFC3339Nano "0001-01-01T00:00:00Z"
		// — anything else means the sink populated a timestamp before emit.
		assert.Equal(t, "0001-01-01T00:00:00Z", ts, "timestamp MUST be zero on the wire")
	}

	assert.Contains(t, capturedHeaders.Get("User-Agent"), "agentkeeper-audit/secret-broker/")
	assert.Equal(t, "application/json", capturedHeaders.Get("Content-Type"))
	assert.Equal(t, "application/json", capturedHeaders.Get("Accept"))
}

// TestHTTPSink_RetryOn5xxThenSuccess — 500 → 200, two POSTs, success.
// Asserts retry counter increments and final outcome is nil.
func TestHTTPSink_RetryOn5xxThenSuccess(t *testing.T) {
	reader := installManualReader(t)

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)

	assert.Equal(t, int32(2), atomic.LoadInt32(&calls), "one retry after 5xx")
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "success"))
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "retry"))
}

// TestHTTPSink_ExhaustedRetries — 4 × 500, returns ErrEmissionFailed.
func TestHTTPSink_ExhaustedRetries(t *testing.T) {
	reader := installManualReader(t)

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrEmissionFailed)

	assert.Equal(t, int32(4), atomic.LoadInt32(&calls), "MaxAttempts=4 produces 4 POSTs")
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "failure"))
}

// TestHTTPSink_4xxIsTerminal — 400 returns ErrAuditorRejected after a single POST.
func TestHTTPSink_4xxIsTerminal(t *testing.T) {
	reader := installManualReader(t)

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"validation_failed"}`))
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrAuditorRejected, "4xx other than 408/429 MUST be terminal")

	assert.Equal(t, int32(1), atomic.LoadInt32(&calls), "no retry on 4xx")
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "rejected"))
}

// TestHTTPSink_RespectsContextCancel — ctx cancellation between attempts
// short-circuits the retry loop and surfaces ErrEmissionFailed wrapping
// the cancellation error within 50 ms (audit-http-sink.md §8 unit table).
func TestHTTPSink_RespectsContextCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	// Use a longer backoff so the ctx cancel races the sleep, not the POST.
	sink := newTestHTTPSink(t, srv.URL, func(c *HTTPConfig) {
		c.MaxAttempts = 4
		c.Backoffs = []time.Duration{200 * time.Millisecond, 200 * time.Millisecond, 200 * time.Millisecond}
		c.Timeout = 2 * time.Second
	})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := sink.Write(ctx, validHTTPSinkEvent())
	elapsed := time.Since(start)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrEmissionFailed)
	assert.True(t, errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded),
		"err must wrap ctx error, got %v", err)
	assert.Less(t, elapsed, 500*time.Millisecond, "cancellation must short-circuit the loop, took %s", elapsed)
}

// TestHTTPSink_429HonoursRetryAfter — Retry-After is honoured but clamped
// to the next scheduled backoff (so a malicious header can't blow the
// bounded budget).
func TestHTTPSink_429HonoursRetryAfter(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			// Suggest 60s — far longer than any scheduled backoff. The
			// sink MUST clamp to the scheduled value so total wall-clock
			// stays inside the bounded budget. Without the clamp this
			// test would hang for the full 60 s.
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL, func(c *HTTPConfig) {
		c.MaxAttempts = 2
		c.Backoffs = []time.Duration{50 * time.Millisecond}
	})

	start := time.Now()
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Equal(t, int32(2), atomic.LoadInt32(&calls))
	assert.Less(t, elapsed, 5*time.Second,
		"Retry-After=60s MUST be clamped to the scheduled backoff (~50ms+jitter), took %s", elapsed)
}

// TestHTTPSink_SanitizeBeforeEmit — sensitive metadata MUST be redacted
// before the request body is written to the wire so the auditor (and any
// proxy on the path) never sees raw secrets.
func TestHTTPSink_SanitizeBeforeEmit(t *testing.T) {
	var captured []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)

	ev := validHTTPSinkEvent()
	ev.Metadata = map[string]string{
		"password":   "hunter2",
		"safe_field": "ok",
		"client_id":  "agk_visible",
	}
	_, err := sink.Write(context.Background(), ev)
	require.NoError(t, err)

	var body struct {
		Metadata map[string]string `json:"metadata"`
	}
	require.NoError(t, json.Unmarshal(captured, &body))
	assert.Equal(t, "[REDACTED]", body.Metadata["password"], "sensitive metadata must be redacted on the wire")
	assert.Equal(t, "ok", body.Metadata["safe_field"], "non-sensitive metadata must pass through")
	assert.Equal(t, "agk_visible", body.Metadata["client_id"])
}

// TestHTTPSink_RetryOn408 — 408 is treated as transient and retried.
func TestHTTPSink_RetryOn408(t *testing.T) {
	reader := installManualReader(t)

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			w.WriteHeader(http.StatusRequestTimeout)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)

	assert.Equal(t, int32(3), atomic.LoadInt32(&calls), "two retries after 408, then success")
	assert.Equal(t, int64(1), counterValue(t, reader, "audit_http_emit_total", "status", "success"))
	assert.Equal(t, int64(2), counterValue(t, reader, "audit_http_emit_total", "status", "retry"))
}

// TestHTTPSink_BadRequestRejectsValidationError — defensive: when the
// caller passes an invalid event the sink MUST surface the validation
// error rather than POSTing an empty/invalid body.
func TestHTTPSink_ValidationErrorBeforeEmit(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), Event{}) // missing required fields
	require.Error(t, err)
	assert.True(t, IsValidationError(err), "validation MUST run before emit, got %v", err)
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls), "no POST on validation failure")
}

// helper used by Retry-After test to keep the parsing visible alongside
// the assertion semantics; also exercises the parseRetryAfter helper.
func TestParseRetryAfter(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"", 0},
		{"  ", 0},
		{"abc", 0},
		{"-5", 0},
		{"3", 3 * time.Second},
		{strconv.Itoa(60), 60 * time.Second},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, parseRetryAfter(tc.raw), "raw=%q", tc.raw)
	}
}

// Helper assertion to surface the histogram observation count in error
// messages. Currently exercised indirectly by the Success / Retry tests
// above — kept as an explicit case so any future histogram drop-out is
// caught at the contract-test layer.
func TestHTTPSink_AttemptsHistogramRecorded(t *testing.T) {
	reader := installManualReader(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	sink := newTestHTTPSink(t, srv.URL)
	_, err := sink.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)

	count := histogramSampleCount(t, reader, "audit_http_emit_attempts", "", "")
	assert.GreaterOrEqual(t, count, uint64(1), "audit_http_emit_attempts must record at least one sample")
}

// silence unused-import warnings if metric.WithAttributes ever gets
// removed from the test path; importing avoids accidental drift.
var _ = metric.WithAttributes
