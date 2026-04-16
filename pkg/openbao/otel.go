package openbao

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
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
}

func newOTelInstrumentation(mp metric.MeterProvider, tp trace.TracerProvider) *otelInstrumentation {
	if mp == nil {
		mp = noop.NewMeterProvider()
	}
	if tp == nil {
		tp = traceNoop.NewTracerProvider()
	}

	meter := mp.Meter(instrumentationName)
	tracer := tp.Tracer(instrumentationName)

	getTotal, _ := meter.Int64Counter("openbao_get_total",
		metric.WithDescription("Total number of OpenBao secret get operations"))
	getDuration, _ := meter.Float64Histogram("openbao_get_duration_seconds",
		metric.WithDescription("Duration of OpenBao secret get operations in seconds"),
		metric.WithUnit("s"))
	authTotal, _ := meter.Int64Counter("openbao_auth_total",
		metric.WithDescription("Total number of OpenBao authentication attempts"))
	healthCheck, _ := meter.Int64Counter("openbao_health_check_total",
		metric.WithDescription("Total number of OpenBao health check operations"))
	renewalTotal, _ := meter.Int64Counter("openbao_token_renewal_total",
		metric.WithDescription("Total token renewal attempts"))
	degradedTotal, _ := meter.Int64Counter("openbao_degraded_transitions_total",
		metric.WithDescription("Total degraded-state transitions"))

	return &otelInstrumentation{
		tracer:        tracer,
		getTotal:      getTotal,
		getDuration:   getDuration,
		authTotal:     authTotal,
		healthCheck:   healthCheck,
		renewalTotal:  renewalTotal,
		degradedTotal: degradedTotal,
	}
}

func (o *otelInstrumentation) startSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return o.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...))
}

func resultAttr(result string) attribute.KeyValue {
	return attribute.String("result", result)
}
