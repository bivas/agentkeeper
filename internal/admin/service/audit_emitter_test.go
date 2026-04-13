package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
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

	emitter := NewAuditEmitter(auditor, "client-admin", zap.NewNop())

	evt := domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-abc",
		TargetType: "client",
		Result:     "success",
		Metadata:   map[string]string{"display_name": "test-agent"},
	}

	err := emitter.Emit(context.Background(), evt)
	require.NoError(t, err)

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

func TestAuditEmitter_FailureWithBestEffort(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	logger := zap.New(core)

	auditor := &mockAuditor{
		writeFn: func(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
			return audit.WriteResult{}, errors.New("connection refused")
		},
	}

	emitter := NewAuditEmitter(auditor, "client-admin", logger)

	evt := domain.AuditEvent{
		Action:     "client.delete",
		ActorID:    "operator-1",
		ActorType:  "operator",
		TargetID:   "client-xyz",
		TargetType: "client",
		Result:     "success",
	}

	err := emitter.Emit(context.Background(), evt)
	assert.NoError(t, err, "best-effort: error should not propagate")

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

	emitter := NewAuditEmitter(auditor, "client-admin", zap.NewNop())

	evt := domain.AuditEvent{
		Action:     "client.create",
		ActorID:    "op-1",
		ActorType:  "operator",
		TargetID:   "c-1",
		TargetType: "client",
		Result:     "success",
	}

	err := emitter.Emit(context.Background(), evt)
	require.NoError(t, err)
}
