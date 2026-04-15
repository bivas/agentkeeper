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

const auditBufferSize = 256

type auditWork struct {
	ctx   context.Context
	event audit.Event
}

// AuditEmitter wraps pkg/audit.Auditor to emit broker audit events on a
// best-effort basis. Writes are buffered through an internal channel so
// file I/O never blocks the request path.
type AuditEmitter struct {
	auditor   audit.Auditor
	logger    *zap.Logger
	emitCount metric.Int64Counter
	ch        chan auditWork
	done      chan struct{}
}

// NewAuditEmitter creates an AuditEmitter wrapping the given Auditor.
// A background goroutine drains the audit buffer; call Stop to shut it down.
func NewAuditEmitter(auditor audit.Auditor, logger *zap.Logger, meter metric.Meter) *AuditEmitter {
	e := &AuditEmitter{
		auditor: auditor,
		logger:  logger,
		ch:      make(chan auditWork, auditBufferSize),
		done:    make(chan struct{}),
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
	go e.drain()
	return e
}

func (e *AuditEmitter) drain() {
	defer close(e.done)
	for w := range e.ch {
		if _, err := e.auditor.Write(w.ctx, w.event); err != nil {
			e.logger.Warn("broker.audit.emit_failed",
				zap.String("event_type", w.event.Action),
				zap.String("correlation_id", w.event.CorrelationID),
				zap.Error(err),
			)
			if e.emitCount != nil {
				e.emitCount.Add(w.ctx, 1, metric.WithAttributes(attribute.String("status", "failure")))
			}
		} else if e.emitCount != nil {
			e.emitCount.Add(w.ctx, 1, metric.WithAttributes(attribute.String("status", "success")))
		}
	}
}

// Stop signals the background drain goroutine to finish and blocks until
// all buffered events have been written.
func (e *AuditEmitter) Stop() {
	close(e.ch)
	<-e.done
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

// Emit constructs an audit.Event from the broker event and enqueues it
// for asynchronous writing. If the buffer is full the event is dropped and
// a warning is logged; request latency is never affected.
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

	actorType := event.ActorType
	if actorType == "" {
		actorType = audit.ActorTypeClient
	}

	actorID := event.ClientID
	if actorID == "" {
		actorID = "unknown"
	}

	target := audit.Target{
		ID:   event.SecretPath,
		Type: audit.TargetTypeSecret,
	}
	if event.SecretPath == "" {
		if keyID, ok := event.Metadata["key_id"]; ok {
			target = audit.Target{ID: keyID, Type: audit.TargetTypeAPIKey}
		} else if event.ClientID != "" {
			target = audit.Target{ID: event.ClientID, Type: audit.TargetTypeClient}
		} else if keyPrefix, ok := event.Metadata["key_prefix"]; ok {
			target = audit.Target{ID: keyPrefix, Type: audit.TargetTypeAPIKey}
		}
	}

	ae := audit.Event{
		SchemaVersion: "1.0",
		Action:        event.EventType,
		Actor: audit.Actor{
			ID:   actorID,
			Type: actorType,
		},
		Target: target,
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

	select {
	case e.ch <- auditWork{ctx: context.WithoutCancel(ctx), event: ae}:
	default:
		e.logger.Warn("broker.audit.buffer_full",
			zap.String("event_type", event.EventType),
			zap.String("correlation_id", event.CorrelationID),
		)
		if e.emitCount != nil {
			e.emitCount.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "dropped")))
		}
	}
}
