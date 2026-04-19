package openbao

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
)

const instrumentationName = "github.com/bivas/agentkeeper/pkg/openbao"

type otelInstrumentation struct {
	tracer trace.Tracer

	getTotal      metric.Int64Counter
	getDuration   metric.Float64Histogram
	authTotal     metric.Int64Counter
	healthCheck   metric.Int64Counter
	renewalTotal  metric.Int64Counter
	degradedTotal metric.Int64Counter

	// tokenRenewalErrors counts OpenBao token renewal/re-auth errors,
	// partitioned by the `reason` attribute drawn from the 6-bucket
	// FR-041 taxonomy (renew_self_failed, reauth_login_failed,
	// empty_client_token, lookup_self_failed, context_cancelled,
	// backoff_exhausted). Incremented exclusively from
	// token_lifecycle.go `retryReauth` — NOT from Login, Renew, or
	// HealthWithContext. Successful renewal/re-auth paths MUST NOT
	// touch this counter (zero-spam guarantee).
	tokenRenewalErrors metric.Int64Counter
}

func newOTelInstrumentation(mp metric.MeterProvider, tp trace.TracerProvider) *otelInstrumentation {
	return newOTelInstrumentationWithLogger(mp, tp, zap.NewNop())
}

// newOTelInstrumentationWithLogger is the same as newOTelInstrumentation but
// logs meter/counter construction errors through zap instead of silently
// discarding them (ME1).
func newOTelInstrumentationWithLogger(mp metric.MeterProvider, tp trace.TracerProvider, logger *zap.Logger) *otelInstrumentation {
	if mp == nil {
		mp = noop.NewMeterProvider()
	}
	if tp == nil {
		tp = traceNoop.NewTracerProvider()
	}
	if logger == nil {
		logger = zap.NewNop()
	}

	meter := mp.Meter(instrumentationName)
	tracer := tp.Tracer(instrumentationName)

	getTotal, err := meter.Int64Counter("openbao_get_total",
		metric.WithDescription("Total number of OpenBao secret get operations"))
	logMeterError(logger, "openbao_get_total", err)
	getDuration, err := meter.Float64Histogram("openbao_get_duration_seconds",
		metric.WithDescription("Duration of OpenBao secret get operations in seconds"),
		metric.WithUnit("s"))
	logMeterError(logger, "openbao_get_duration_seconds", err)
	authTotal, err := meter.Int64Counter("openbao_auth_total",
		metric.WithDescription("Total number of OpenBao authentication attempts"))
	logMeterError(logger, "openbao_auth_total", err)
	healthCheck, err := meter.Int64Counter("openbao_health_check_total",
		metric.WithDescription("Total number of OpenBao health check operations"))
	logMeterError(logger, "openbao_health_check_total", err)
	renewalTotal, err := meter.Int64Counter("openbao_token_renewal_total",
		metric.WithDescription("Total token renewal attempts"))
	logMeterError(logger, "openbao_token_renewal_total", err)
	degradedTotal, err := meter.Int64Counter("openbao_degraded_transitions_total",
		metric.WithDescription("Total degraded-state transitions"))
	logMeterError(logger, "openbao_degraded_transitions_total", err)
	tokenRenewalErrors, err := meter.Int64Counter("openbao_token_renewal_errors_total",
		metric.WithDescription("Count of OpenBao token renewal/re-auth errors, partitioned by reason."),
		metric.WithUnit("{error}"))
	logMeterError(logger, "openbao_token_renewal_errors_total", err)

	return &otelInstrumentation{
		tracer:             tracer,
		getTotal:           getTotal,
		getDuration:        getDuration,
		authTotal:          authTotal,
		healthCheck:        healthCheck,
		renewalTotal:       renewalTotal,
		degradedTotal:      degradedTotal,
		tokenRenewalErrors: tokenRenewalErrors,
	}
}

func logMeterError(logger *zap.Logger, instrumentName string, err error) {
	if err != nil {
		logger.Warn("openbao.otel.instrument_creation_failed",
			zap.String("instrument", instrumentName),
			zap.Error(err),
		)
	}
}

func (o *otelInstrumentation) startSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return o.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...))
}

func resultAttr(result string) attribute.KeyValue {
	return attribute.String("result", result)
}
