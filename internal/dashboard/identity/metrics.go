package identity

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/metric"
)

// Metrics holds OpenTelemetry instruments for the identity middleware.
type Metrics struct {
	rejections metric.Int64Counter
}

// NewMetrics constructs identity middleware metrics from the service meter.
func NewMetrics(meter metric.Meter) (*Metrics, error) {
	rejections, err := meter.Int64Counter("operator_identity_rejections_total",
		metric.WithDescription("Operator identity middleware rejections in production mode"),
	)
	if err != nil {
		return nil, fmt.Errorf("create operator identity rejections counter: %w", err)
	}
	return &Metrics{rejections: rejections}, nil
}

// RecordRejection increments the production-mode identity rejection counter.
func (m *Metrics) RecordRejection(ctx context.Context) {
	if m == nil || m.rejections == nil {
		return
	}
	m.rejections.Add(ctx, 1)
}
