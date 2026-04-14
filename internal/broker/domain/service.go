package domain

import "context"

// BrokerService is the core orchestration interface for secret access.
// Both HTTP and MCP transports call the same BrokerService implementation.
type BrokerService interface {
	Access(ctx context.Context, req AccessRequest) (*AccessResponse, error)
	Health(ctx context.Context) HealthReport
}
