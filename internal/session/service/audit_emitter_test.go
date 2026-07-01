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

	"github.com/bivas/agentkeeper/internal/session/domain"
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
func (m *mockAuditor) Health() audit.HealthStatus    { return audit.HealthStatus{Healthy: true} }

func TestAuditEmitter_SuccessfulEmission(t *testing.T) {
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	evt := domain.AuditEvent{
		Action:     "session.create",
		ActorID:    "client-abc",
		ActorType:  "client",
		TargetID:   "session-123",
		TargetType: "session",
		Result:     "success",
		Metadata:   map[string]string{"client_id": "abc"},
	}

	emitter.Emit(context.Background(), evt)

	assert.Equal(t, "session.create", captured.Action)
	assert.Equal(t, "client-abc", captured.Actor.ID)
	assert.Equal(t, "client", captured.Actor.Type)
	assert.Equal(t, "session-123", captured.Target.ID)
	assert.Equal(t, "session", captured.Target.Type)
	assert.Equal(t, "success", captured.Result.Status)
	assert.Equal(t, "session-manager", captured.Source.Service)
	assert.Equal(t, "1.0", captured.SchemaVersion)
	assert.Equal(t, map[string]string{"client_id": "abc"}, captured.Metadata)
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

	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	ctx := operator.WithCorrelationID(context.Background(), "corr-456")
	emitter.Emit(ctx, domain.AuditEvent{
		Action:     "apikey.created",
		ActorID:    "client-abc",
		ActorType:  "client",
		TargetID:   "key-123",
		TargetType: "api_key",
		Result:     "success",
	})

	assert.Equal(t, "corr-456", captured.CorrelationID)
}

func TestAuditEmitter_CorrelationIDEmptyWhenNotPropagated(t *testing.T) {
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action:     "apikey.created",
		ActorID:    "client-abc",
		ActorType:  "client",
		TargetID:   "key-123",
		TargetType: "api_key",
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

		emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
		require.NoError(t, err)

		emitter.Emit(context.Background(), domain.AuditEvent{
			Action:     "session.revoke",
			ActorID:    "alice",
			ActorType:  audit.ActorTypeOperator,
			ActorName:  "alice",
			TargetID:   "session-123",
			TargetType: "session",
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

		emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
		require.NoError(t, err)

		emitter.Emit(context.Background(), domain.AuditEvent{
			Action:     "session.revoke",
			ActorID:    audit.ActorTypeSystem,
			ActorType:  audit.ActorTypeSystem,
			ActorName:  "",
			TargetID:   "session-456",
			TargetType: "session",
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

	emitter, err := NewAuditEmitter(auditor, "session-manager", logger, noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})

	require.Equal(t, 1, logs.Len())
	logEntry := logs.All()[0]
	assert.Equal(t, "session.audit.emit_failed", logEntry.Message)
	assert.Equal(t, zap.ErrorLevel, logEntry.Level)
}

func TestAuditEmitter_NilMetadata(t *testing.T) {
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			assert.Nil(t, event.Metadata)
			return audit.WriteResult{ID: "evt-2"}, nil
		},
	}

	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})
}

func TestAuditEmitter_OTel_CounterOnSuccess(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	emitter, err := NewAuditEmitter(&mockAuditor{}, "session-manager", zap.NewNop(), meter, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := findCounterDataPoint(t, rm, "session_audit_emit_total", "status", "success")
	assert.Equal(t, int64(1), found)
}

func TestAuditEmitter_OTel_CounterOnFailure(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("write error")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), meter, traceNoop.Tracer{})
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := findCounterDataPoint(t, rm, "session_audit_emit_total", "status", "failure")
	assert.Equal(t, int64(1), found)
}

func TestAuditEmitter_OTel_TraceSpanCreated(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	emitter, err := NewAuditEmitter(&mockAuditor{}, "session-manager", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "audit.emit", spans[0].Name)
}

func TestAuditEmitter_OTel_SpanRecordsErrorOnFailure(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("disk full")
		},
	}
	emitter, err := NewAuditEmitter(auditor, "session-manager", zap.NewNop(), noop.Meter{}, tracer)
	require.NoError(t, err)

	emitter.Emit(context.Background(), domain.AuditEvent{
		Action: "session.create", ActorID: "c-1", ActorType: "client",
		TargetID: "s-1", TargetType: "session", Result: "success",
	})

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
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
