// Package admin provides an HTTP client for client-admin read-through calls.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
)

// ErrClientAdminUnavailable indicates client-admin could not satisfy the request.
var ErrClientAdminUnavailable = errors.New("client-admin unavailable")

// RoleCatalog provides the assignable role catalog from client-admin.
type RoleCatalog interface {
	ListRoles(ctx context.Context) ([]Role, error)
}

// Role is an assignable role mirrored from client-admin.
type Role struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type listRolesResponse struct {
	Roles []Role `json:"roles"`
}

// Client implements RoleCatalog via HTTP calls to client-admin.
type Client struct {
	baseURL           string
	httpClient        *http.Client
	logger            *zap.Logger
	tracer            trace.Tracer
	callDuration      metric.Float64Histogram
	downstreamHeaders identity.DownstreamHeaders
	propagator        propagation.TextMapPropagator
}

// NewClient creates a RoleCatalog backed by HTTP.
func NewClient(
	baseURL string,
	timeout time.Duration,
	downstream identity.DownstreamHeaders,
	logger *zap.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
) *Client {
	c := &Client{
		baseURL:           baseURL,
		httpClient:        &http.Client{Timeout: timeout},
		logger:            logger,
		tracer:            tracer,
		downstreamHeaders: downstream,
		propagator:        otel.GetTextMapPropagator(),
	}
	if err := downstream.Validate(); err != nil {
		logger.Warn("downstream headers misconfigured", zap.Error(err))
	}
	if meter != nil {
		hist, err := meter.Float64Histogram("dashboard_client_admin_call_duration_seconds",
			metric.WithDescription("Duration of dashboard-api client-admin calls in seconds"),
			metric.WithUnit("s"),
		)
		if err == nil {
			c.callDuration = hist
		} else {
			c.logger.Warn("failed to create call duration histogram", zap.Error(err))
		}
	}
	return c
}

// ListRoles fetches the role catalog from client-admin GET /v1/roles.
func (c *Client) ListRoles(ctx context.Context) ([]Role, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "list_roles")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.client_admin.list_roles")
	defer span.End()

	url := fmt.Sprintf("%s/v1/roles", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return nil, fmt.Errorf("%w: %w", ErrClientAdminUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("dashboard.client_admin.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", ErrClientAdminUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "client-admin returned non-200")
		c.logger.Error("dashboard.client_admin.unavailable",
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, fmt.Errorf("%w: client-admin returned %d", ErrClientAdminUnavailable, resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var lr listRolesResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&lr); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", ErrClientAdminUnavailable, err)
	}

	return lr.Roles, nil
}

// HealthCheck probes client-admin GET /healthz for readiness.
func (c *Client) HealthCheck(ctx context.Context) error {
	url := fmt.Sprintf("%s/healthz", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("client-admin unreachable: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("client-admin unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("client-admin unreachable: returned %d", resp.StatusCode)
	}
	return nil
}

// Check implements transport/http.ReadinessChecker.
func (c *Client) Check(ctx context.Context) error {
	return c.HealthCheck(ctx)
}
