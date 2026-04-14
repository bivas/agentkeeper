package secret

import (
	"context"
	"errors"
	"testing"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func nopCounter() noop.Int64Counter {
	return noop.Int64Counter{}
}

type mockAuditor struct {
	events []audit.Event
	err    error
}

func (m *mockAuditor) Write(_ context.Context, event audit.Event) (audit.WriteResult, error) {
	if m.err != nil {
		return audit.WriteResult{}, m.err
	}
	m.events = append(m.events, event)
	return audit.WriteResult{}, nil
}

func (m *mockAuditor) WriteBatch(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
	return nil, nil
}

func (m *mockAuditor) Close(_ context.Context) error { return nil }

func (m *mockAuditor) Health() audit.HealthStatus {
	return audit.HealthStatus{Healthy: true}
}

func TestAuditAdapter_SuccessfulEmit(t *testing.T) {
	mock := &mockAuditor{}
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	adapter := newAuditAdapter(mock, logger, "test-provider", nopCounter())
	event := AuditEvent{
		Action:     "secret.read",
		ActorID:    "test-provider",
		ActorType:  "system",
		TargetID:   "my-secret",
		TargetType: "secret",
		Result:     "success",
	}

	adapter.Emit(context.Background(), event)

	require.Len(t, mock.events, 1)
	assert.Equal(t, "secret.read", mock.events[0].Action)
	assert.Equal(t, "test-provider", mock.events[0].Actor.ID)
	assert.Equal(t, "system", mock.events[0].Actor.Type)
	assert.Equal(t, "my-secret", mock.events[0].Target.ID)
	assert.Equal(t, "secret", mock.events[0].Target.Type)
	assert.Equal(t, "success", mock.events[0].Result.Status)
	assert.Equal(t, 0, logs.Len(), "no warnings expected on success")
}

func TestAuditAdapter_FailedEmit(t *testing.T) {
	mock := &mockAuditor{err: errors.New("audit write failed")}
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	adapter := newAuditAdapter(mock, logger, "test-provider", nopCounter())
	event := AuditEvent{
		Action:     "secret.read",
		ActorID:    "test-provider",
		ActorType:  "system",
		TargetID:   "my-secret",
		TargetType: "secret",
		Result:     "success",
	}

	adapter.Emit(context.Background(), event)

	assert.Empty(t, mock.events)
	require.Equal(t, 1, logs.Len(), "expected a warning log on failure")
	assert.Contains(t, logs.All()[0].Message, "audit")
}

func TestAuditAdapter_NilEmitter(t *testing.T) {
	adapter := newNopAuditAdapter()
	event := AuditEvent{
		Action:     "secret.read",
		ActorID:    "test-provider",
		ActorType:  "system",
		TargetID:   "my-secret",
		TargetType: "secret",
		Result:     "success",
	}

	require.NotPanics(t, func() {
		adapter.Emit(context.Background(), event)
	})
}

func TestNopAuditEmitter_Emit(t *testing.T) {
	emitter := &nopAuditEmitter{}

	require.NotPanics(t, func() {
		emitter.Emit(context.Background(), AuditEvent{
			Action:     "secret.write",
			ActorID:    "actor",
			ActorType:  "system",
			TargetID:   "target",
			TargetType: "secret",
			Result:     "success",
			Metadata:   map[string]string{"key": "value"},
		})
	})

	require.NotPanics(t, func() {
		emitter.Emit(context.Background(), AuditEvent{})
	})
}
