package identity

import "go.opentelemetry.io/otel/metric"

// Metrics holds OpenTelemetry instruments for the identity middleware.
// The rejection counter is added in US2.
type Metrics struct{}

// NewMetrics constructs identity middleware metrics from the service meter.
func NewMetrics(_ metric.Meter) (*Metrics, error) {
	return &Metrics{}, nil
}
