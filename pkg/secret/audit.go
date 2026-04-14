// Package secret provides a file-based secret management library with optional
// AES-256-GCM encryption, logical name mapping, audit event emission, and
// OpenTelemetry instrumentation.
package secret

import (
	"context"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

// AuditEmitter sends audit events with best-effort delivery.
// Failures are logged and metriced but do not block the caller.
type AuditEmitter interface {
	Emit(ctx context.Context, event AuditEvent)
}

// AuditEvent represents a single auditable action on a secret.
type AuditEvent struct {
	Action     string
	ActorID    string
	ActorType  string
	TargetID   string
	TargetType string
	Result     string
	Metadata   map[string]string
}

type auditAdapter struct {
	auditor      audit.Auditor
	logger       *zap.Logger
	providerName string
	auditEmit    metric.Int64Counter
}

func newAuditAdapter(auditor audit.Auditor, logger *zap.Logger, providerName string, auditEmit metric.Int64Counter) *auditAdapter {
	return &auditAdapter{
		auditor:      auditor,
		logger:       logger,
		providerName: providerName,
		auditEmit:    auditEmit,
	}
}

func (a *auditAdapter) Emit(ctx context.Context, event AuditEvent) {
	e := audit.Event{
		SchemaVersion: "1.0",
		Action:        event.Action,
		Actor: audit.Actor{
			ID:   event.ActorID,
			Type: event.ActorType,
		},
		Target: audit.Target{
			ID:   event.TargetID,
			Type: event.TargetType,
		},
		Result: audit.Result{
			Status: event.Result,
		},
		Source: audit.Source{
			Service: a.providerName,
		},
		Metadata: event.Metadata,
	}

	if _, err := a.auditor.Write(ctx, e); err != nil {
		a.logger.Warn("secret audit emit failed",
			zap.String("action", event.Action),
			zap.String("target", event.TargetID),
			zap.Error(err),
		)
		a.auditEmit.Add(ctx, 1, metric.WithAttributes(resultAttr("failure")))
	} else {
		a.auditEmit.Add(ctx, 1, metric.WithAttributes(resultAttr("success")))
	}
}

type nopAuditEmitter struct{}

func newNopAuditAdapter() *nopAuditEmitter {
	return &nopAuditEmitter{}
}

func (n *nopAuditEmitter) Emit(_ context.Context, _ AuditEvent) {}
