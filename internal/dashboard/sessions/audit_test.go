package sessions

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestEmitRevokeAudit_DecisionTable(t *testing.T) {
	sessionID := uuid.New().String()
	correlationID := "req-abc-123"

	tests := []struct {
		name       string
		ctx        context.Context
		outcome    RevokeOutcome
		wantEmit   bool
		wantResult string
		wantReason string
		wantMeta   map[string]string
	}{
		{
			name: "downstream_200_success",
			ctx:  operatorCtx("Alice", "alice@example.com"),
			outcome: RevokeOutcome{
				SessionID:        sessionID,
				Status:           "revoked",
				DownstreamStatus: http.StatusOK,
				Outcome:          RevokeResultSuccess,
			},
			wantEmit:   true,
			wantResult: audit.ResultStatusSuccess,
			wantMeta:   map[string]string{"downstream_status": "200"},
		},
		{
			name: "downstream_200_idempotent",
			ctx:  operatorCtx("Alice", "alice@example.com"),
			outcome: RevokeOutcome{
				SessionID:        sessionID,
				Status:           "revoked",
				DownstreamStatus: http.StatusOK,
				Outcome:          RevokeResultSuccess,
				Idempotent:       true,
			},
			wantEmit:   true,
			wantResult: audit.ResultStatusSuccess,
			wantMeta: map[string]string{
				"downstream_status": "200",
				"idempotent":        "true",
			},
		},
		{
			name: "downstream_503_error",
			ctx:  operatorCtx("Alice", "alice@example.com"),
			outcome: RevokeOutcome{
				SessionID:        sessionID,
				DownstreamStatus: http.StatusServiceUnavailable,
				Outcome:          RevokeResultUpstreamError,
			},
			wantEmit:   true,
			wantResult: audit.ResultStatusError,
			wantReason: revokeAuditErrorReason,
			wantMeta:   map[string]string{"downstream_status": "503"},
		},
		{
			name: "downstream_404_no_emit",
			ctx:  operatorCtx("Alice", "alice@example.com"),
			outcome: RevokeOutcome{
				SessionID:        sessionID,
				DownstreamStatus: http.StatusNotFound,
				Outcome:          RevokeResultNotFound,
			},
			wantEmit: false,
		},
		{
			name: "invalid_outcome_no_emit",
			ctx:  operatorCtx("Alice", "alice@example.com"),
			outcome: RevokeOutcome{
				SessionID: sessionID,
				Outcome:   RevokeResultInvalid,
			},
			wantEmit: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &recordingAuditor{}
			emitter := NewRevokeAuditor(rec, nil)

			err := emitter.EmitIfRequired(tt.ctx, sessionID, correlationID, tt.outcome)
			require.NoError(t, err)

			if !tt.wantEmit {
				assert.Empty(t, rec.events)
				return
			}

			require.Len(t, rec.events, 1)
			evt := rec.events[0]
			assert.Equal(t, revokeAuditAction, evt.Action)
			assert.Equal(t, revokeAuditSource, evt.Source.Service)
			assert.Equal(t, audit.TargetTypeSession, evt.Target.Type)
			assert.Equal(t, sessionID, evt.Target.ID)
			assert.Equal(t, correlationID, evt.CorrelationID)
			assert.Equal(t, tt.wantResult, evt.Result.Status)
			if tt.wantReason != "" {
				assert.Equal(t, tt.wantReason, evt.Result.Reason)
			}
			for k, v := range tt.wantMeta {
				assert.Equal(t, v, evt.Metadata[k])
			}
		})
	}
}

func TestEmitRevokeAudit_ActorFromOperatorAttribution(t *testing.T) {
	sessionID := uuid.New().String()
	rec := &recordingAuditor{}
	emitter := NewRevokeAuditor(rec, nil)

	err := emitter.EmitIfRequired(
		operatorCtx("Bob Operator", "bob@example.com"),
		sessionID,
		"corr-1",
		RevokeOutcome{
			SessionID:        sessionID,
			Status:           "revoked",
			DownstreamStatus: http.StatusOK,
			Outcome:          RevokeResultSuccess,
		},
	)
	require.NoError(t, err)
	require.Len(t, rec.events, 1)
	assert.Equal(t, audit.ActorTypeOperator, rec.events[0].Actor.Type)
	assert.Equal(t, "Bob Operator", rec.events[0].Actor.ID)
	assert.NotEmpty(t, rec.events[0].Actor.ID)

	err = emitter.EmitIfRequired(context.Background(), sessionID, "corr-2", RevokeOutcome{
		SessionID:        sessionID,
		Status:           "revoked",
		DownstreamStatus: http.StatusOK,
		Outcome:          RevokeResultSuccess,
	})
	require.NoError(t, err)
	require.Len(t, rec.events, 2)
	assert.Equal(t, audit.ActorTypeSystem, rec.events[1].Actor.Type)
	assert.Equal(t, audit.ActorTypeSystem, rec.events[1].Actor.ID)
	assert.NotEmpty(t, rec.events[1].Actor.ID)
}

func TestEmitRevokeAudit_BFF400NoEmit(t *testing.T) {
	rec := &recordingAuditor{}
	emitter := NewRevokeAuditor(rec, nil)

	err := emitter.EmitIfRequired(context.Background(), uuid.New().String(), "corr-3", RevokeOutcome{
		Outcome: RevokeResultInvalid,
	})
	require.NoError(t, err)
	assert.Empty(t, rec.events)
}

func TestShouldEmitRevokeAudit(t *testing.T) {
	assert.True(t, shouldEmitRevokeAudit(RevokeResultSuccess))
	assert.True(t, shouldEmitRevokeAudit(RevokeResultUpstreamError))
	assert.False(t, shouldEmitRevokeAudit(RevokeResultNotFound))
	assert.False(t, shouldEmitRevokeAudit(RevokeResultInvalid))
}
