package secret

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
)

const instrumentationName = "github.com/bivas/agentkeeper/pkg/secret"

type otelInstrumentation struct {
	tracer trace.Tracer

	readTotal     metric.Int64Counter
	writeTotal    metric.Int64Counter
	deleteTotal   metric.Int64Counter
	readDuration  metric.Float64Histogram
	writeDuration metric.Float64Histogram
	auditEmit     metric.Int64Counter
	healthCheck   metric.Int64Counter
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

	readTotal, _ := meter.Int64Counter("secret_read_total",
		metric.WithDescription("Total number of secret read operations"))
	writeTotal, _ := meter.Int64Counter("secret_write_total",
		metric.WithDescription("Total number of secret write operations"))
	deleteTotal, _ := meter.Int64Counter("secret_delete_total",
		metric.WithDescription("Total number of secret delete operations"))
	readDuration, _ := meter.Float64Histogram("secret_read_duration_seconds",
		metric.WithDescription("Duration of secret read operations in seconds"))
	writeDuration, _ := meter.Float64Histogram("secret_write_duration_seconds",
		metric.WithDescription("Duration of secret write operations in seconds"))
	auditEmit, _ := meter.Int64Counter("secret_audit_emit_total",
		metric.WithDescription("Total number of audit emit attempts"))
	healthCheck, _ := meter.Int64Counter("secret_health_check_total",
		metric.WithDescription("Total number of health check operations"))

	return &otelInstrumentation{
		tracer:        tracer,
		readTotal:     readTotal,
		writeTotal:    writeTotal,
		deleteTotal:   deleteTotal,
		readDuration:  readDuration,
		writeDuration: writeDuration,
		auditEmit:     auditEmit,
		healthCheck:   healthCheck,
	}
}

func (o *otelInstrumentation) startSpan(ctx context.Context, spanName string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	return o.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...))
}

func resultAttr(result string) attribute.KeyValue {
	return attribute.String("result", result)
}

func logicalNameAttr(name string) attribute.KeyValue {
	return attribute.String("logical_name", name)
}

func providerAttr(name string) attribute.KeyValue {
	return attribute.String("provider", name)
}
