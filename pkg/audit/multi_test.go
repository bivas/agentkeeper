package audit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// stubAuditor lets multi_test.go simulate primary / secondary outcomes
// independently. Counts Write / Close calls so the LIFO and propagation
// invariants in audit-http-sink.md §4 can be asserted directly.
type stubAuditor struct {
	name         string
	writeFn      func(ctx context.Context, e Event) (WriteResult, error)
	writeBatchFn func(ctx context.Context, events []Event) ([]BatchResult, error)
	closeFn      func(ctx context.Context) error
	healthFn     func() HealthStatus
	closeOrder   *atomic.Int32
	closeIndex   atomic.Int32 // 1-based "I was the Nth Close call"
	writeCalls   atomic.Int32
	closeCalls   atomic.Int32
}

func (s *stubAuditor) Write(ctx context.Context, e Event) (WriteResult, error) {
	s.writeCalls.Add(1)
	if s.writeFn != nil {
		return s.writeFn(ctx, e)
	}
	return WriteResult{ID: s.name + "-id", Timestamp: time.Now()}, nil
}

func (s *stubAuditor) WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error) {
	if s.writeBatchFn != nil {
		return s.writeBatchFn(ctx, events)
	}
	results := make([]BatchResult, len(events))
	for i := range events {
		results[i].Index = i
		_, err := s.Write(ctx, events[i])
		if err != nil {
			results[i].Error = err
			results[i].Accepted = false
		} else {
			results[i].Accepted = true
		}
	}
	return results, nil
}

func (s *stubAuditor) Close(ctx context.Context) error {
	s.closeCalls.Add(1)
	if s.closeOrder != nil {
		s.closeIndex.Store(s.closeOrder.Add(1))
	}
	if s.closeFn != nil {
		return s.closeFn(ctx)
	}
	return nil
}

func (s *stubAuditor) Health() HealthStatus {
	if s.healthFn != nil {
		return s.healthFn()
	}
	return HealthStatus{Healthy: true, WriterReady: true}
}

func newPrimaryFileWriter(t *testing.T) *FileWriter {
	t.Helper()
	dir := t.TempDir()
	fw, err := newFileWriter(Config{
		OutputDir:         dir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { _ = fw.Close(context.Background()) })
	return fw
}

// TestMultiAuditor_PrimaryFailurePropagates — when the file (primary)
// sink fails, the caller MUST see the error and secondaries MUST NOT be
// invoked (audit-http-sink.md §4 Write).
func TestMultiAuditor_PrimaryFailurePropagates(t *testing.T) {
	primary := newPrimaryFileWriter(t)
	// Force the primary into the unhealthy/unavailable surface by
	// closing it. Subsequent Write calls return ErrWriterUnavailable per
	// FileWriter.Write contract.
	require.NoError(t, primary.Close(context.Background()))

	secondary := &stubAuditor{name: "http"}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	_, err = m.Write(context.Background(), validHTTPSinkEvent())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrWriterUnavailable, "primary failure must propagate")

	assert.Equal(t, int32(0), secondary.writeCalls.Load(),
		"secondary MUST NOT be called when the primary fails (Decision 5 / §4)")
}

// TestMultiAuditor_SecondaryFailureSwallowed — primary OK + secondary err
// returns nil; the failure is logged (zap observer) and counted via the
// audit_multi_sink_failures_total counter.
func TestMultiAuditor_SecondaryFailureSwallowed(t *testing.T) {
	reader := installManualReader(t)

	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{
		name: "http",
		writeFn: func(_ context.Context, _ Event) (WriteResult, error) {
			return WriteResult{}, errors.New("simulated http failure")
		},
	}

	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	m, err := newMultiAuditor(logger, primary, secondary)
	require.NoError(t, err)

	_, err = m.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err, "secondary failure MUST be swallowed by §4 fan-out")

	assert.Equal(t, int32(1), secondary.writeCalls.Load(),
		"secondary MUST be invoked even though it errors")

	// Logged via audit.multi.sink_failure Warn.
	require.Equal(t, 1, logs.Len(), "secondary failure MUST be logged once")
	entry := logs.All()[0]
	assert.Equal(t, "audit.multi.sink_failure", entry.Message)

	// Counter incremented once with sink_index=1.
	val := counterValueInt(t, reader, "audit_multi_sink_failures_total", "sink_index", 1)
	assert.Equal(t, int64(1), val, "audit_multi_sink_failures_total{sink_index=1} MUST increment")
}

// TestMultiAuditor_FirstSinkMustBeFile_Init — Cross-Entity Invariant 3:
// the constructor refuses to accept an [http, file] ordering so the
// restart-safety contract cannot be subverted.
func TestMultiAuditor_FirstSinkMustBeFile_Init(t *testing.T) {
	httpStub := &stubAuditor{name: "http"}
	fileSink := newPrimaryFileWriter(t)

	// HTTP at index 0 — MUST fail.
	_, err := newMultiAuditor(zap.NewNop(), httpStub, fileSink)
	require.Error(t, err, "non-FileWriter primary MUST be rejected (Cross-Entity Invariant 3)")

	// Empty — MUST fail.
	_, err = newMultiAuditor(zap.NewNop())
	require.Error(t, err, "empty sink list MUST be rejected")

	// Nil logger — MUST fail.
	_, err = newMultiAuditor(nil, fileSink)
	require.Error(t, err)

	// Primary-only file sink — MUST succeed (degenerate but legal).
	_, err = newMultiAuditor(zap.NewNop(), fileSink)
	require.NoError(t, err)

	// File at index 0 + HTTP secondary — MUST succeed.
	_, err = newMultiAuditor(zap.NewNop(), fileSink, httpStub)
	require.NoError(t, err)
}

// TestMultiAuditor_CloseLIFO — Close iterates in reverse declaration
// order so an in-flight HTTP retry sees the file sink still open.
func TestMultiAuditor_CloseLIFO(t *testing.T) {
	primary := newPrimaryFileWriter(t)

	order := atomic.Int32{}
	secondary := &stubAuditor{name: "http", closeOrder: &order}
	tertiary := &stubAuditor{name: "metrics", closeOrder: &order}

	// Wrap the primary so we can also observe its Close index without
	// reaching into FileWriter internals. The MultiAuditor invokes the
	// constituent's Close directly, so we put the primary as a
	// FileWriter (required by §4 invariant) and use a stub secondary +
	// tertiary to assert the LIFO ordering.
	m, err := newMultiAuditor(zap.NewNop(), primary, secondary, tertiary)
	require.NoError(t, err)

	require.NoError(t, m.Close(context.Background()))

	// Tertiary closed first, then secondary. Both secondaries record their
	// 1-based Close index via order.Add. Primary doesn't share the
	// counter (it's a *FileWriter), but its Close() is invoked last —
	// asserted indirectly by checking that secondary.closeIndex == 2 and
	// tertiary.closeIndex == 1 (i.e. tertiary first, secondary next,
	// primary implicit last).
	assert.Equal(t, int32(1), tertiary.closeIndex.Load(),
		"tertiary (last declared) MUST be closed first (LIFO)")
	assert.Equal(t, int32(2), secondary.closeIndex.Load(),
		"secondary MUST be closed after tertiary (LIFO)")
	assert.Equal(t, int32(1), tertiary.closeCalls.Load())
	assert.Equal(t, int32(1), secondary.closeCalls.Load())
}

// TestMultiAuditor_HealthIsPrimaryGated — Health.Healthy mirrors the
// primary sink (audit-http-sink.md §4 Health, post-T122 per
// FR-061 / Finding 4 / QR-L1). Secondary degradation is observable
// via the audit_multi_sink_failures_total counter and the
// `audit.multi.secondary_unhealthy` Warn log only — it MUST NOT flip
// the composite Healthy flag, otherwise a degraded best-effort tier
// would mis-signal a primary failure to /healthz consumers.
func TestMultiAuditor_HealthIsPrimaryGated(t *testing.T) {
	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{name: "http"}

	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	m, err := newMultiAuditor(logger, primary, secondary)
	require.NoError(t, err)

	// Both healthy — report healthy, no warn log.
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: true} }
	assert.True(t, m.Health().Healthy, "both healthy → composite healthy")
	assert.Equal(t, 0, logs.FilterMessage("audit.multi.secondary_unhealthy").Len(),
		"no secondary_unhealthy log when both healthy")

	// Primary healthy + secondary unhealthy — composite STILL
	// healthy; secondary degradation logged as Warn.
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: false} }
	assert.True(t, m.Health().Healthy,
		"primary healthy + secondary unhealthy → composite MUST stay healthy (primary-gated)")
	assert.GreaterOrEqual(t, logs.FilterMessage("audit.multi.secondary_unhealthy").Len(), 1,
		"secondary degradation MUST emit audit.multi.secondary_unhealthy Warn log")

	// Primary unhealthy (close it) + secondary healthy — composite
	// unhealthy regardless of secondary state.
	require.NoError(t, primary.Close(context.Background()))
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: true} }
	assert.False(t, m.Health().Healthy,
		"primary unhealthy → composite unhealthy regardless of secondary")
}

// TestMultiAuditor_CloseFirstErrorWins — if multiple constituent Close
// calls fail the MultiAuditor returns the FIRST one (which, given the
// LIFO order, is the highest-index secondary).
func TestMultiAuditor_CloseFirstErrorWins(t *testing.T) {
	primary := newPrimaryFileWriter(t)

	errSecondary := errors.New("secondary close failed")
	errTertiary := errors.New("tertiary close failed")

	secondary := &stubAuditor{name: "http", closeFn: func(_ context.Context) error { return errSecondary }}
	tertiary := &stubAuditor{name: "metrics", closeFn: func(_ context.Context) error { return errTertiary }}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary, tertiary)
	require.NoError(t, err)

	closeErr := m.Close(context.Background())
	require.Error(t, closeErr)
	assert.ErrorIs(t, closeErr, errTertiary, "first Close (tertiary, LIFO) error MUST win")
}

// TestMultiAuditor_PrimaryWriteResultPropagated — the primary's
// WriteResult.ID is the source of truth surfaced to the caller.
func TestMultiAuditor_PrimaryWriteResultPropagated(t *testing.T) {
	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{name: "http"}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	wr, err := m.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)
	assert.NotEmpty(t, wr.ID, "primary's WriteResult.ID MUST be surfaced")
	assert.False(t, wr.Timestamp.IsZero(), "primary's Timestamp MUST be surfaced")
}

// TestMultiAuditor_PrimaryIDPropagatesToSecondaries — T135 catching
// test for FR-061 / Finding 1b. After the FileWriter primary assigns
// `primary.ID`, every secondary sink's Write MUST receive an `e.ID`
// equal to `primary.ID` so the HTTP secondary can emit the
// `X-Agentkeeper-Request-Id` header per audit-http-sink.md §1 Headers.
//
// Pre-T121 the loop in MultiAuditor.Write delegated the original
// `Event{ID: ""}` to secondaries (FileWriter mutates a copy, the
// caller's value is untouched) — so the secondary saw an empty ID and
// the wire header was missing. This test fails red against that shape
// and turns green once T121's `e.ID = primary.ID` backfill lands.
func TestMultiAuditor_PrimaryIDPropagatesToSecondaries(t *testing.T) {
	primary := newPrimaryFileWriter(t)

	var capturedID atomic.Value // string
	secondary := &stubAuditor{
		name: "http",
		writeFn: func(_ context.Context, e Event) (WriteResult, error) {
			capturedID.Store(e.ID)
			return WriteResult{ID: "http-secondary-id"}, nil
		},
	}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	wr, err := m.Write(context.Background(), validHTTPSinkEvent())
	require.NoError(t, err)
	require.NotEmpty(t, wr.ID, "primary FileWriter MUST return a non-empty ID")

	gotRaw := capturedID.Load()
	require.NotNil(t, gotRaw, "secondary MUST be invoked once after primary success")
	got, _ := gotRaw.(string)

	assert.Equal(t, wr.ID, got,
		"secondary MUST receive Event.ID == primary.WriteResult.ID (FR-061 / X-Agentkeeper-Request-Id round-trip)")
}

// TestMultiAuditor_WriteBatch_BackfillsPrimaryIDsToSecondaries guards the
// batched symmetry of FR-061 / Finding 1b: the primary FileWriter assigns
// IDs while handling copies of each Event, and secondaries need those IDs
// to emit X-Agentkeeper-Request-Id for batched audit emissions.
func TestMultiAuditor_WriteBatch_BackfillsPrimaryIDsToSecondaries(t *testing.T) {
	primary := newPrimaryFileWriter(t)

	var observed []Event
	secondary := &stubAuditor{
		name: "http",
		writeBatchFn: func(_ context.Context, events []Event) ([]BatchResult, error) {
			observed = append([]Event(nil), events...)

			results := make([]BatchResult, len(events))
			for i := range events {
				results[i] = BatchResult{Index: i, Accepted: true}
			}
			return results, nil
		},
	}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	events := []Event{validHTTPSinkEvent(), validHTTPSinkEvent()}
	results, err := m.WriteBatch(context.Background(), events)
	require.NoError(t, err)
	require.Len(t, results, len(events))
	require.Len(t, observed, len(events), "secondary MUST receive the full accepted batch")

	for i := range results {
		require.True(t, results[i].Accepted, "primary entry %d MUST be accepted", i)
		require.NotEmpty(t, results[i].ID, "primary entry %d MUST receive a FileWriter ID", i)
		assert.Equal(t, results[i].ID, observed[i].ID,
			"secondary entry %d MUST receive Event.ID == primary BatchResult.ID", i)
		assert.Empty(t, events[i].ID,
			"caller-supplied events slice MUST NOT be mutated in place")
	}
}

// TestMultiAuditor_HealthGatesOnPrimary — T137 catching test for
// FR-061 / Finding 4 / QR-L1. Per audit-http-sink.md §4 Health the
// MultiAuditor MUST gate `Healthy` and `WriterReady` on the primary's
// Health() — secondary degradation is observable via metrics + logs
// only and MUST NOT flip the composite Healthy flag. Pre-T122 the
// composite was a logical-AND across every sink; this test fails red
// against that shape and turns green once T122 lands.
func TestMultiAuditor_HealthGatesOnPrimary(t *testing.T) {
	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{
		name: "http",
		healthFn: func() HealthStatus {
			return HealthStatus{Healthy: false, WriterReady: false}
		},
	}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	status := m.Health()
	assert.True(t, status.Healthy,
		"primary healthy + secondary degraded → composite MUST report Healthy=true (Finding 4 / §4 Health)")
	assert.True(t, status.WriterReady,
		"primary healthy + secondary degraded → composite MUST report WriterReady=true (Finding 4 / §4 Health)")
}

// TestMultiAuditor_WriteBatchEmitsSpan — T138 catching test for
// Non-FR Finding 13 / QR-L2. WriteBatch MUST emit an
// `audit.MultiAuditor.WriteBatch` span symmetric with the Write span
// emitted at line 75 of multi.go, carrying `sinks_count` +
// `batch_size` attributes. Observability parity: today only Write
// emits a span and operators chasing a batched-emission anomaly have
// no trace surface. This test fails red against pre-T123 code and
// turns green once T123 adds the span.
func TestMultiAuditor_WriteBatchEmitsSpan(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{name: "http"}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	events := []Event{validHTTPSinkEvent(), validHTTPSinkEvent()}
	results, err := m.WriteBatch(context.Background(), events)
	require.NoError(t, err)
	require.Len(t, results, 2)

	require.NoError(t, tp.ForceFlush(context.Background()))

	spans := exporter.GetSpans()
	var batchSpans int
	var seenSinks, seenBatch bool
	for _, s := range spans {
		if s.Name != "audit.MultiAuditor.WriteBatch" {
			continue
		}
		batchSpans++
		for _, kv := range s.Attributes {
			switch string(kv.Key) {
			case "sinks_count":
				seenSinks = true
			case "batch_size":
				seenBatch = true
			}
		}
	}
	require.Equal(t, 1, batchSpans,
		"exactly one audit.MultiAuditor.WriteBatch span MUST be emitted (Finding 13 / QR-L2)")
	assert.True(t, seenSinks, "WriteBatch span MUST carry sinks_count attribute")
	assert.True(t, seenBatch, "WriteBatch span MUST carry batch_size attribute")
}

// counterValueInt scans the manual reader for a counter named
// metricName whose data point has an int-typed attribute attrKey ==
// attrVal and returns its int64 value. Mirrors counterValue in
// http_sink_test.go but the §6 audit_multi_sink_failures_total counter
// labels sink_index as an int (not string), so we need a parallel
// helper. Returns 0 when not present.
func counterValueInt(t *testing.T, reader sdkmetric.Reader, metricName, attrKey string, attrVal int64) int64 {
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
					if string(kv.Key) == attrKey && kv.Value == attribute.IntValue(int(attrVal)) {
						return dp.Value
					}
				}
			}
		}
	}
	return 0
}
