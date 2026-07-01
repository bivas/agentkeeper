package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type mockAuditor struct {
	writeFn func(ctx context.Context, event audit.Event) (audit.WriteResult, error)
}

func (m *mockAuditor) Write(ctx context.Context, event audit.Event) (audit.WriteResult, error) {
	if m.writeFn != nil {
		return m.writeFn(ctx, event)
	}
	return audit.WriteResult{}, nil
}

func (m *mockAuditor) WriteBatch(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
	return nil, nil
}

func (m *mockAuditor) Close(_ context.Context) error { return nil }

func (m *mockAuditor) Health() audit.HealthStatus {
	return audit.HealthStatus{Healthy: true}
}

func TestAuditEmitter_SuccessfulEmission(t *testing.T) {
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	evt := domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-abc",
		TargetType: "client",
		Result:     "success",
		Metadata:   map[string]string{"display_name": "test-agent"},
	}

	emitter.Emit(context.Background(), evt)

	assert.Equal(t, "client.create", captured.Action)
	assert.Equal(t, "operator-1", captured.Actor.ID)
	assert.Equal(t, "operator", captured.Actor.Type)
	assert.Equal(t, "client-abc", captured.Target.ID)
	assert.Equal(t, "client", captured.Target.Type)
	assert.Equal(t, "success", captured.Result.Status)
	assert.Equal(t, "client-admin", captured.Source.Service)
	assert.Equal(t, "1.0", captured.SchemaVersion)
	assert.Equal(t, map[string]string{"display_name": "test-agent"}, captured.Metadata)
}

// TestAuditEmitter_StampsCorrelationIDFromContext proves the downstream audit
// event carries the same correlation ID the caller (e.g. dashboard-api)
// propagated via the CorrelationID middleware, so operator-intent and
// downstream events can be joined for one operator action.
func TestAuditEmitter_StampsCorrelationIDFromContext(t *testing.T) {
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	ctx := operator.WithCorrelationID(context.Background(), "corr-123")
	emitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-abc",
		TargetType: "client",
		Result:     "success",
	})

	assert.Equal(t, "corr-123", captured.CorrelationID)
}

func TestAuditEmitter_CorrelationIDEmptyWhenNotPropagated(t *testing.T) {
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-abc",
		TargetType: "client",
		Result:     "success",
	})

	assert.Empty(t, captured.CorrelationID)
}

func TestAuditEmitter_ActorNameMapping(t *testing.T) {
	t.Run("operator_name_set", func(t *testing.T) {
		var captured audit.Event
		auditor := &mockAuditor{
			writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
				captured = event
				return audit.WriteResult{ID: "evt-1"}, nil
			},
		}

		emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
		require.NoError(t, err)

		emitter.Emit(context.Background(), domain.AuditEvent{
			Action:     "client.create",
			ActorID:    "alice",
			ActorType:  audit.ActorTypeOperator,
			ActorName:  "alice",
			TargetID:   "client-abc",
			TargetType: "client",
			Result:     "success",
		})

		assert.Equal(t, "alice", captured.Actor.Name)
	})

	t.Run("system_name_empty", func(t *testing.T) {
		var captured audit.Event
		auditor := &mockAuditor{
			writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
				captured = event
				return audit.WriteResult{ID: "evt-2"}, nil
			},
		}

		emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
		require.NoError(t, err)

		emitter.Emit(context.Background(), domain.AuditEvent{
			Action:     "client.delete",
			ActorID:    audit.ActorTypeSystem,
			ActorType:  audit.ActorTypeSystem,
			ActorName:  "",
			TargetID:   "client-xyz",
			TargetType: "client",
			Result:     "success",
		})

		assert.Empty(t, captured.Actor.Name)
	})
}

func TestAuditEmitter_FailureWithBestEffort(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	logger := zap.New(core)

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("connection refused")
		},
	}

	emitter, err := NewAuditEmitter(auditor, "client-admin", logger, noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	evt := domain.AuditEvent{
		Action:     "client.delete",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-xyz",
		TargetType: "client",
		Result:     "success",
	}

	emitter.Emit(context.Background(), evt)

	require.Equal(t, 1, logs.Len())
	logEntry := logs.All()[0]
	assert.Equal(t, "admin.audit.emit_failed", logEntry.Message)
	assert.Equal(t, zap.ErrorLevel, logEntry.Level)
}

func TestAuditEmitter_NilMetadata(t *testing.T) {
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			assert.Nil(t, event.Metadata)
			return audit.WriteResult{ID: "evt-2"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	evt := domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "op-1",
		ActorType:  "operator",
		TargetID:   "c-1",
		TargetType: "client",
		Result:     "success",
	}

	emitter.Emit(context.Background(), evt)
}

// --- T073: OTel Counter & Trace Span Tests ---

func TestAuditEmitter_OTel_CounterIncrementOnSuccess(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	auditor := &mockAuditor{}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), meter, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.create", ActorID: "op", ActorType: "operator",
		TargetID: "c-1", TargetType: "client", Result: "success",
	})

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := findCounterDataPoint(t, rm, "admin_audit_emit_total", "status", "success")
	assert.Equal(t, int64(1), found)
}

func TestAuditEmitter_OTel_CounterIncrementOnFailure(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("write error")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), meter, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.delete", ActorID: "op", ActorType: "operator",
		TargetID: "c-2", TargetType: "client", Result: "success",
	})

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := findCounterDataPoint(t, rm, "admin_audit_emit_total", "status", "failure")
	assert.Equal(t, int64(1), found)
}

func TestAuditEmitter_OTel_TraceSpanCreated(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	auditor := &mockAuditor{}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.create", ActorID: "op", ActorType: "operator",
		TargetID: "c-1", TargetType: "client", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "audit.emit", spans[0].Name)
}

func TestAuditEmitter_OTel_TraceSpanOnFailure(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("write error")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.delete", ActorID: "op", ActorType: "operator",
		TargetID: "c-2", TargetType: "client", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "audit.emit", spans[0].Name)
}

// --- T152: Span records error and sets error status on write failure ---

func TestAuditEmitter_OTel_SpanRecordsErrorOnWriteFailure(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("disk full")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.create", ActorID: "op", ActorType: "operator",
		TargetID: "c-1", TargetType: "client", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "audit.emit", spans[0].Name)
	assert.Equal(t, codes.Error, spans[0].Status.Code)
	assert.Equal(t, "audit write failed", spans[0].Status.Description)

	foundErr := false
	for _, evt := range spans[0].Events {
		if evt.Name == "exception" {
			foundErr = true
		}
	}
	assert.True(t, foundErr, "span should have recorded an error event")
}

func TestAuditEmitter_OTel_SpanNoErrorOnSuccess(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	emitter, err := NewAuditEmitter(&mockAuditor{}, "client-admin", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "client.create", ActorID: "op", ActorType: "operator",
		TargetID: "c-1", TargetType: "client", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, codes.Unset, spans[0].Status.Code)
}

// findCounterDataPoint searches for a counter metric with the given name and attribute,
// returning the data point value or -1 if not found.
func findCounterDataPoint(t *testing.T, rm metricdata.ResourceMetrics, metricName, attrKey, attrVal string) int64 {
	t.Helper()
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
	t.Errorf("metric %q with %s=%s not found", metricName, attrKey, attrVal)
	return -1
}
