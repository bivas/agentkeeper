package openbao

import (
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Option configures an OpenBaoProvider.
type Option func(*providerOptions)

type providerOptions struct {
	logger         *zap.Logger
	meterProvider  metric.MeterProvider
	tracerProvider trace.TracerProvider
}

// WithLogger injects a structured logger. If omitted, a no-op logger is used.
func WithLogger(logger *zap.Logger) Option {
	return func(o *providerOptions) {
		o.logger = logger
	}
}

// WithMeterProvider injects an OTel meter provider. If omitted, no-op.
func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(o *providerOptions) {
		o.meterProvider = mp
	}
}

// WithTracerProvider injects an OTel tracer provider. If omitted, no-op.
func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(o *providerOptions) {
		o.tracerProvider = tp
	}
}
