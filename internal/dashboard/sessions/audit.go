package sessions

import (
	"context"
	"fmt"
	"strconv"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

const (
	revokeAuditAction      = "session.revoke"
	revokeAuditSource      = "dashboard-api"
	revokeAuditErrorReason = "upstream_unavailable"
)

// RevokeAuditor emits operator-intent audit events for revoke actions (R7).
type RevokeAuditor struct {
	auditor audit.Auditor
	logger  *zap.Logger
}

// NewRevokeAuditor constructs a RevokeAuditor. Nil auditor is a no-op.
func NewRevokeAuditor(auditor audit.Auditor, logger *zap.Logger) *RevokeAuditor {
	return &RevokeAuditor{auditor: auditor, logger: logger}
}

func shouldEmitRevokeAudit(outcome RevokeResult) bool {
	return outcome == RevokeResultSuccess || outcome == RevokeResultUpstreamError
}

// EmitIfRequired applies the R7 emission decision table and writes Event A when required.
func (a *RevokeAuditor) EmitIfRequired(ctx context.Context, sessionID, correlationID string, outcome RevokeOutcome) error {
	if a == nil || a.auditor == nil || !shouldEmitRevokeAudit(outcome.Outcome) {
		return nil
	}

	event := buildRevokeAuditEvent(ctx, sessionID, correlationID, outcome)
	if _, err := a.auditor.Write(ctx, event); err != nil {
		if a.logger != nil {
			a.logger.Error("sessions.audit.emit_failed",
				zap.String("action", revokeAuditAction),
				zap.String("session_id", sessionID),
				zap.String("correlation_id", correlationID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("write revoke audit event: %w", err)
	}
	return nil
}

func buildRevokeAuditEvent(ctx context.Context, sessionID, correlationID string, outcome RevokeOutcome) audit.Event {
	id, _ := operator.FromContext(ctx)
	actorType, actorID, actorName := id.Attribution()

	resultStatus := audit.ResultStatusSuccess
	reason := ""
	if outcome.Outcome == RevokeResultUpstreamError {
		resultStatus = audit.ResultStatusError
		reason = revokeAuditErrorReason
	}

	metadata := map[string]string{
		"downstream_status": strconv.Itoa(outcome.DownstreamStatus),
	}
	if outcome.Idempotent {
		metadata["idempotent"] = "true"
	}

	return audit.Event{
		SchemaVersion: "1.0",
		Action:        revokeAuditAction,
		Actor: audit.Actor{
			ID:   actorID,
			Type: actorType,
			Name: actorName,
		},
		Target: audit.Target{
			Type: audit.TargetTypeSession,
			ID:   sessionID,
		},
		Result: audit.Result{
			Status: resultStatus,
			Reason: reason,
		},
		Source: audit.Source{
			Service: revokeAuditSource,
		},
		CorrelationID: correlationID,
		Metadata:      metadata,
	}
}
