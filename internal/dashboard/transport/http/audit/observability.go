package audit

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

const (
	// OutcomeOK is a successful fan-out relay.
	OutcomeOK = "ok"
	// OutcomeClientError is a downstream 4xx relay.
	OutcomeClientError = "client_error"
	// OutcomeUpstreamError is a downstream 5xx relay.
	OutcomeUpstreamError = "upstream_error"
	// OutcomeError is an export mid-stream abort.
	OutcomeError = "error"
)

// Observability holds audit fan-out metrics and structured-log helpers.
type Observability struct {
	queryTotal  metric.Int64Counter
	exportTotal metric.Int64Counter
	logger      *zap.Logger
}

// NewObservability registers audit fan-out counters on the service meter.
func NewObservability(meter metric.Meter, logger *zap.Logger) (*Observability, error) {
	queryTotal, err := meter.Int64Counter("bff_audit_query_total",
		metric.WithDescription("Audit query fan-outs by outcome"),
	)
	if err != nil {
		return nil, fmt.Errorf("create bff_audit_query_total counter: %w", err)
	}

	exportTotal, err := meter.Int64Counter("bff_audit_export_total",
		metric.WithDescription("Audit export fan-outs by outcome"),
	)
	if err != nil {
		return nil, fmt.Errorf("create bff_audit_export_total counter: %w", err)
	}

	return &Observability{
		queryTotal:  queryTotal,
		exportTotal: exportTotal,
		logger:      logger,
	}, nil
}

// RecordQuery increments bff_audit_query_total{outcome}.
func (o *Observability) RecordQuery(ctx context.Context, outcome string) {
	if o == nil || o.queryTotal == nil {
		return
	}
	o.queryTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// RecordExport increments bff_audit_export_total{outcome}.
func (o *Observability) RecordExport(ctx context.Context, outcome string) {
	if o == nil || o.exportTotal == nil {
		return
	}
	o.exportTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
}

// LogQueryProxied emits audit.query.proxied.
func (o *Observability) LogQueryProxied(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Info("audit.query.proxied", fields...)
}

// LogExportStarted emits audit.export.started.
func (o *Observability) LogExportStarted(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Info("audit.export.started", fields...)
}

// LogExportCompleted emits audit.export.completed.
func (o *Observability) LogExportCompleted(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Info("audit.export.completed", fields...)
}

// LogExportProxyReadError emits audit.export.proxy_read_error.
func (o *Observability) LogExportProxyReadError(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Error("audit.export.proxy_read_error", fields...)
}

// LogQueryRelayWriteError emits audit.query.relay_write_error at WARN level
// (client disconnect is expected on the query path, not a server-side error).
func (o *Observability) LogQueryRelayWriteError(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Warn("audit.query.relay_write_error", fields...)
}

// LogExportRelayWriteError emits audit.export.relay_write_error at WARN level
// (client disconnect on a non-200 relay path; not a server-side error).
func (o *Observability) LogExportRelayWriteError(fields ...zap.Field) {
	if o == nil || o.logger == nil {
		return
	}
	o.logger.Warn("audit.export.relay_write_error", fields...)
}
