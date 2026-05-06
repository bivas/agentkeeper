package audit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// stubAuditor lets multi_test.go simulate primary / secondary outcomes
// independently. Counts Write / Close calls so the LIFO and propagation
// invariants in audit-http-sink.md §4 can be asserted directly.
type stubAuditor struct {
	name       string
	writeFn    func(ctx context.Context, e Event) (WriteResult, error)
	closeFn    func(ctx context.Context) error
	healthFn   func() HealthStatus
	closeOrder *atomic.Int32
	closeIndex atomic.Int32 // 1-based "I was the Nth Close call"
	writeCalls atomic.Int32
	closeCalls atomic.Int32
}

func (s *stubAuditor) Write(ctx context.Context, e Event) (WriteResult, error) {
	s.writeCalls.Add(1)
	if s.writeFn != nil {
		return s.writeFn(ctx, e)
	}
	return WriteResult{ID: s.name + "-id", Timestamp: time.Now()}, nil
}

func (s *stubAuditor) WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error) {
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

// TestMultiAuditor_HealthIsLogicalAnd — Health.Healthy is the
// logical-AND of constituent sinks (audit-http-sink.md §4 Health).
func TestMultiAuditor_HealthIsLogicalAnd(t *testing.T) {
	primary := newPrimaryFileWriter(t)
	secondary := &stubAuditor{name: "http"}

	m, err := newMultiAuditor(zap.NewNop(), primary, secondary)
	require.NoError(t, err)

	// Both healthy — report healthy.
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: true} }
	assert.True(t, m.Health().Healthy, "both healthy → AND==true")

	// Secondary unhealthy — composite is unhealthy.
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: false} }
	assert.False(t, m.Health().Healthy, "secondary unhealthy → AND==false")

	// Primary unhealthy (close it) — composite is unhealthy regardless.
	require.NoError(t, primary.Close(context.Background()))
	secondary.healthFn = func() HealthStatus { return HealthStatus{Healthy: true} }
	assert.False(t, m.Health().Healthy, "primary unhealthy → AND==false")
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
