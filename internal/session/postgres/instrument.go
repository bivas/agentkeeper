// Package postgres implements PostgreSQL-backed repository interfaces for the
// session-manager service.
package postgres

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

// dbInstrument wraps DB operations with OTel duration histogram and trace spans.
type dbInstrument struct {
	duration metric.Float64Histogram
	tracer   trace.Tracer
}

func newDBInstrument(meter metric.Meter, tracer trace.Tracer) (*dbInstrument, error) {
	duration, err := meter.Float64Histogram("session_db_query_duration_seconds",
		metric.WithDescription("Duration of database queries in seconds"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("create db query duration histogram: %w", err)
	}
	return &dbInstrument{
		duration: duration,
		tracer:   tracer,
	}, nil
}

func (d *dbInstrument) observe(ctx context.Context, operation, table string, fn func(ctx context.Context) error) error {
	ctx, span := d.tracer.Start(ctx, "db.query",
		trace.WithAttributes(
			attribute.String("db.operation", operation),
			attribute.String("db.table", table),
		),
	)
	defer span.End()

	start := time.Now()
	err := fn(ctx)

	d.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(
		attribute.String("operation", operation),
		attribute.String("table", table),
	))

	if err != nil {
		err = wrapInfraError(err)
		span.RecordError(err)
	}
	return err
}
