package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type mockAuditor struct {
	mu     sync.Mutex
	events []audit.Event
	err    error
}

func (m *mockAuditor) Write(_ context.Context, event audit.Event) (audit.WriteResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return audit.WriteResult{}, m.err
	}
	m.events = append(m.events, event)
	return audit.WriteResult{ID: "test-id"}, nil
}

func (m *mockAuditor) WriteBatch(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
	return nil, nil
}

func (m *mockAuditor) Close(_ context.Context) error { return nil }

func (m *mockAuditor) Health() audit.HealthStatus {
	return audit.HealthStatus{Healthy: true}
}

func (m *mockAuditor) getEvents() []audit.Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	cpy := make([]audit.Event, len(m.events))
	copy(cpy, m.events)
	return cpy
}

func TestAuditEmitter_SuccessfulEmit(t *testing.T) {
	mock := &mockAuditor{}
	emitter := NewAuditEmitter(mock, zap.NewNop(), metricNoop.Meter{})

	emitter.Emit(context.Background(), domain.BrokerAuditEvent{
		EventType:     "secret.access",
		CorrelationID: "corr-1",
		ClientID:      "client-123",
		SecretPath:    "payments/db-password",
		ProviderType:  "file",
		Result:        "success",
		Metadata:      map[string]string{"transport": "http"},
	})

	emitter.Stop()
	events := mock.getEvents()
	require.Len(t, events, 1)
	e := events[0]
	assert.Equal(t, "secret.access", e.Action)
	assert.Equal(t, "1.0", e.SchemaVersion)
	assert.Equal(t, "client-123", e.Actor.ID)
	assert.Equal(t, audit.ActorTypeClient, e.Actor.Type)
	assert.Equal(t, "payments/db-password", e.Target.ID)
	assert.Equal(t, audit.TargetTypeSecret, e.Target.Type)
	assert.Equal(t, audit.ResultStatusSuccess, e.Result.Status)
	assert.Equal(t, "secret-broker", e.Source.Service)
	assert.Equal(t, "corr-1", e.CorrelationID)
	assert.Equal(t, "http", e.Metadata["transport"])
	assert.Equal(t, "file", e.Metadata["provider_type"])
}

func TestAuditEmitter_FailedEmit_LogsAndDoesNotPanic(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	mock := &mockAuditor{err: errors.New("disk full")}
	emitter := NewAuditEmitter(mock, logger, metricNoop.Meter{})

	require.NotPanics(t, func() {
		emitter.Emit(context.Background(), domain.BrokerAuditEvent{
			EventType:     "secret.access",
			CorrelationID: "corr-2",
			ClientID:      "client-456",
			SecretPath:    "admin/key",
			Result:        "success",
		})
	})

	emitter.Stop()
	assert.Equal(t, 1, logs.Len())
	assert.Equal(t, "broker.audit.emit_failed", logs.All()[0].Message)
}

func TestAuditEmitter_EventTypeMapping(t *testing.T) {
	tests := []struct {
		eventType string
		result    string
		wantStat  string
	}{
		{"secret.access", "success", audit.ResultStatusSuccess},
		{"secret.access.denied", "denied", audit.ResultStatusDenied},
		{"secret.access.unauthenticated", "unauthenticated", audit.ResultStatusDenied},
		{"secret.access.error", "error", audit.ResultStatusError},
	}

	for _, tt := range tests {
		t.Run(tt.eventType, func(t *testing.T) {
			mock := &mockAuditor{}
			emitter := NewAuditEmitter(mock, zap.NewNop(), metricNoop.Meter{})

			emitter.Emit(context.Background(), domain.BrokerAuditEvent{
				EventType: tt.eventType,
				Result:    tt.result,
			})

			emitter.Stop()
			events := mock.getEvents()
			require.Len(t, events, 1)
			assert.Equal(t, tt.eventType, events[0].Action)
			assert.Equal(t, tt.wantStat, events[0].Result.Status)
		})
	}
}

func TestAuditEmitter_CorrelationID(t *testing.T) {
	mock := &mockAuditor{}
	emitter := NewAuditEmitter(mock, zap.NewNop(), metricNoop.Meter{})

	emitter.Emit(context.Background(), domain.BrokerAuditEvent{
		EventType:     "secret.access",
		CorrelationID: "test-corr-id",
		Result:        "success",
	})

	emitter.Stop()
	events := mock.getEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "test-corr-id", events[0].CorrelationID)
}

func TestAuditEmitter_TransportMetadata(t *testing.T) {
	mock := &mockAuditor{}
	emitter := NewAuditEmitter(mock, zap.NewNop(), metricNoop.Meter{})

	emitter.Emit(context.Background(), domain.BrokerAuditEvent{
		EventType: "secret.access",
		Result:    "success",
		Metadata:  map[string]string{"transport": "mcp"},
	})

	emitter.Stop()
	events := mock.getEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "mcp", events[0].Metadata["transport"])
}

func TestNewAuditEmitter_MeterRegistrationError_LogsWarning(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	fm := &failingAuditMeter{failOnName: "broker_audit_emit_total"}
	emitter := NewAuditEmitter(&mockAuditor{}, logger, fm)
	t.Cleanup(emitter.Stop)

	require.NotNil(t, emitter)
	assert.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	assert.Equal(t, "otel.metric.registration_failed", entry.Message)
	assert.Equal(t, "broker_audit_emit_total", entry.ContextMap()["metric"])
}

type failingAuditMeter struct {
	metricNoop.Meter
	failOnName string
}

func (m *failingAuditMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	if name == m.failOnName {
		return nil, errors.New("meter creation failed")
	}
	return m.Meter.Int64Counter(name, opts...)
}
