// Package service implements the secret-broker service layer.
package service

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// AuditEmitter wraps pkg/audit.Auditor to emit broker audit events on a
// best-effort basis. Failures are logged and counted but never block or panic.
type AuditEmitter struct {
	auditor   audit.Auditor
	logger    *zap.Logger
	emitCount metric.Int64Counter
}

// NewAuditEmitter creates an AuditEmitter wrapping the given Auditor.
func NewAuditEmitter(auditor audit.Auditor, logger *zap.Logger, meter metric.Meter) *AuditEmitter {
	e := &AuditEmitter{
		auditor: auditor,
		logger:  logger,
	}
	if meter != nil {
		cnt, err := meter.Int64Counter("broker_audit_emit_total",
			metric.WithDescription("Total broker audit emit attempts"),
		)
		if err != nil {
			logger.Warn("otel.metric.registration_failed", zap.String("metric", "broker_audit_emit_total"), zap.Error(err))
		} else {
			e.emitCount = cnt
		}
	}
	return e
}

var brokerResultToAuditStatus = map[string]string{
	"success":         audit.ResultStatusSuccess,
	"denied":          audit.ResultStatusDenied,
	"unauthenticated": audit.ResultStatusDenied,
	"error":           audit.ResultStatusError,
}

// HealthCheck reports audit subsystem health via the underlying Auditor.
func (e *AuditEmitter) HealthCheck(_ context.Context) domain.HealthDetail {
	hs := e.auditor.Health()
	if !hs.Healthy {
		return domain.HealthDetail{Healthy: false, Reason: "audit writer unhealthy"}
	}
	return domain.HealthDetail{Healthy: true}
}

// Emit constructs an audit.Event from the broker event and writes it.
func (e *AuditEmitter) Emit(ctx context.Context, event domain.BrokerAuditEvent) {
	auditStatus := brokerResultToAuditStatus[event.Result]
	if auditStatus == "" {
		auditStatus = audit.ResultStatusError
	}

	meta := make(map[string]string)
	for k, v := range event.Metadata {
		meta[k] = v
	}
	if event.ProviderType != "" {
		meta["provider_type"] = event.ProviderType
	}

	ae := audit.Event{
		SchemaVersion: "1.0",
		Action:        event.EventType,
		Actor: audit.Actor{
			ID:   event.ClientID,
			Type: audit.ActorTypeClient,
		},
		Target: audit.Target{
			ID:   event.SecretPath,
			Type: audit.TargetTypeSecret,
		},
		Result: audit.Result{
			Status: auditStatus,
			Reason: event.Reason,
		},
		Source: audit.Source{
			Service: "secret-broker",
		},
		CorrelationID: event.CorrelationID,
		Metadata:      meta,
	}

	if _, err := e.auditor.Write(ctx, ae); err != nil {
		e.logger.Warn("broker.audit.emit_failed",
			zap.String("event_type", event.EventType),
			zap.String("correlation_id", event.CorrelationID),
			zap.Error(err),
		)
		if e.emitCount != nil {
			e.emitCount.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "failure")))
		}
	} else if e.emitCount != nil {
		e.emitCount.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "success")))
	}
}
