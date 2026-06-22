package main

import (
	"context"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type auditorEmitter struct {
	auditor audit.Auditor
	logger  *zap.Logger
}

func newAuditorEmitter(auditor audit.Auditor, logger *zap.Logger) domain.AuditEmitter {
	return &auditorEmitter{auditor: auditor, logger: logger}
}

func (e *auditorEmitter) Emit(ctx context.Context, event audit.Event) {
	if _, err := e.auditor.Write(ctx, event); err != nil {
		e.logger.Warn("dashboard.audit.emit_failed", zap.Error(err))
	}
}
