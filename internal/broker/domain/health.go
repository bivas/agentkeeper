package domain

import "context"

// HealthDetail reports the health of a single dependency.
type HealthDetail struct {
	Healthy bool
	Reason  string
}

// HealthReport aggregates health status for all broker dependencies.
type HealthReport struct {
	Healthy        bool
	SessionManager HealthDetail
	ClientAdmin    HealthDetail
	Provider       HealthDetail
	Audit          HealthDetail
}

// HealthChecker abstracts a dependency health probe.
type HealthChecker interface {
	HealthCheck(ctx context.Context) HealthDetail
}
