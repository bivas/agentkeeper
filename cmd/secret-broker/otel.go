package main

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
)

// OTelResult holds the configured OTel providers and a combined shutdown function.
type OTelResult struct {
	Meter          metric.Meter
	Tracer         trace.Tracer
	MeterProvider  metric.MeterProvider
	TracerProvider trace.TracerProvider
	Shutdown       func(ctx context.Context) error
}

func setupOTel(ctx context.Context, cfg OTelConfig) (*OTelResult, error) {
	if !cfg.Enabled {
		return &OTelResult{
			Meter:          noop.Meter{},
			Tracer:         traceNoop.Tracer{},
			MeterProvider:  noop.NewMeterProvider(),
			TracerProvider: traceNoop.NewTracerProvider(),
			Shutdown:       func(context.Context) error { return nil },
		}, nil
	}

	svcName := cfg.ServiceName
	if svcName == "" {
		svcName = "secret-broker"
	}

	mp, err := buildMeterProvider(cfg.MetricExporter)
	if err != nil {
		return nil, fmt.Errorf("metric provider: %w", err)
	}
	otel.SetMeterProvider(mp)

	tp, err := buildTracerProvider(cfg.TraceExporter)
	if err != nil {
		_ = mp.Shutdown(ctx)
		return nil, fmt.Errorf("trace provider: %w", err)
	}
	otel.SetTracerProvider(tp)

	shutdown := func(ctx context.Context) error {
		tpErr := tp.Shutdown(ctx)
		mpErr := mp.Shutdown(ctx)
		if tpErr != nil {
			return tpErr
		}
		return mpErr
	}

	return &OTelResult{
		Meter:          mp.Meter(svcName),
		Tracer:         tp.Tracer(svcName),
		MeterProvider:  mp,
		TracerProvider: tp,
		Shutdown:       shutdown,
	}, nil
}

func buildMeterProvider(exporter string) (*sdkmetric.MeterProvider, error) {
	switch exporter {
	case "stdout", "":
		exp, err := stdoutmetric.New()
		if err != nil {
			return nil, fmt.Errorf("stdout metric exporter: %w", err)
		}
		return sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewPeriodicReader(exp))), nil
	case "none":
		return sdkmetric.NewMeterProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported metric exporter: %q", exporter)
	}
}

func buildTracerProvider(exporter string) (*sdktrace.TracerProvider, error) {
	switch exporter {
	case "stdout", "":
		exp, err := stdouttrace.New()
		if err != nil {
			return nil, fmt.Errorf("stdout trace exporter: %w", err)
		}
		return sdktrace.NewTracerProvider(sdktrace.WithBatcher(exp)), nil
	case "none":
		return sdktrace.NewTracerProvider(), nil
	default:
		return nil, fmt.Errorf("unsupported trace exporter: %q", exporter)
	}
}
