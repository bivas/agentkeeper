// Package service implements business logic for the client-admin domain.
package service

import (
	"context"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// auditEmitter wraps pkg/audit.Auditor with best-effort semantics.
// On write failure it logs the error and returns nil so the caller's
// operation is never blocked.
type auditEmitter struct {
	auditor     audit.Auditor
	serviceName string
	logger      *zap.Logger
}

// NewAuditEmitter creates an AuditEmitter backed by the given Auditor.
func NewAuditEmitter(auditor audit.Auditor, serviceName string, logger *zap.Logger) domain.AuditEmitter {
	return &auditEmitter{
		auditor:     auditor,
		serviceName: serviceName,
		logger:      logger,
	}
}

func (e *auditEmitter) Emit(ctx context.Context, evt domain.AuditEvent) error {
	event := audit.Event{
		SchemaVersion: "1.0",
		Action:        evt.Action,
		Actor: audit.Actor{
			ID:   evt.ActorID,
			Type: evt.ActorType,
		},
		Target: audit.Target{
			ID:   evt.TargetID,
			Type: evt.TargetType,
		},
		Result: audit.Result{
			Status: evt.Result,
		},
		Source: audit.Source{
			Service: e.serviceName,
		},
		Metadata: evt.Metadata,
	}

	if _, err := e.auditor.Write(ctx, event); err != nil {
		e.logger.Error("admin.audit.emit_failed",
			zap.String("action", evt.Action),
			zap.String("target_id", evt.TargetID),
			zap.Error(err),
		)
	}

	return nil
}
