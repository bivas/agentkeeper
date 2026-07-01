// Package service implements business logic for the client-admin domain.
package service

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

// auditEmitter wraps pkg/audit.Auditor with best-effort semantics.
// Emit is void — on write failure it logs the error and increments the
// failure metric so the caller's operation is never blocked.
type auditEmitter struct {
	auditor     audit.Auditor
	serviceName string
	logger      *zap.Logger
	emitCounter metric.Int64Counter
	tracer      trace.Tracer
}

// NewAuditEmitter creates an AuditEmitter backed by the given Auditor.
func NewAuditEmitter(auditor audit.Auditor, serviceName string, logger *zap.Logger, meter metric.Meter, tracer trace.Tracer) (domain.AuditEmitter, error) {
	counter, err := meter.Int64Counter("admin_audit_emit_total",
		metric.WithDescription("Total audit events emitted"),
	)
	if err != nil {
		return nil, fmt.Errorf("create audit_emit counter: %w", err)
	}
	return &auditEmitter{
		auditor:     auditor,
		serviceName: serviceName,
		logger:      logger,
		emitCounter: counter,
		tracer:      tracer,
	}, nil
}

func (e *auditEmitter) Emit(ctx context.Context, evt domain.AuditEvent) {
	ctx, span := e.tracer.Start(ctx, "audit.emit")
	defer span.End()

	event := audit.Event{
		SchemaVersion: "1.0",
		Action:        evt.Action,
		Actor: audit.Actor{
			ID:   evt.ActorID,
			Type: evt.ActorType,
			Name: evt.ActorName,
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
		CorrelationID: operator.CorrelationIDFromContext(ctx),
		Metadata:      evt.Metadata,
	}

	if _, err := e.auditor.Write(ctx, event); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "audit write failed")
		e.emitCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "failure")))
		e.logger.Error("admin.audit.emit_failed",
			zap.String("action", evt.Action),
			zap.String("target_id", evt.TargetID),
			zap.Error(err),
		)
	} else {
		e.emitCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "success")))
	}
}
