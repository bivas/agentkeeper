// Package registry provides an HTTP client for the client-admin service.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
	"github.com/google/uuid"
)

type clientResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Roles  []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"roles"`
}

// Client implements domain.ClientRegistryClient via HTTP calls to client-admin.
type Client struct {
	baseURL      string
	httpClient   *http.Client
	logger       *zap.Logger
	tracer       trace.Tracer
	callDuration metric.Float64Histogram
}

// NewClient creates a ClientRegistryClient backed by HTTP. Metrics are optional:
// a nil meter or failed instrument creation leaves callDuration nil.
func NewClient(baseURL string, timeout time.Duration, logger *zap.Logger, tracer trace.Tracer, meter metric.Meter) *Client {
	c := &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
		logger:     logger,
		tracer:     tracer,
	}
	if meter != nil {
		hist, err := meter.Float64Histogram("session_registry_call_duration_seconds",
			metric.WithDescription("Duration of client-registry HTTP calls in seconds"),
			metric.WithUnit("s"),
		)
		if err == nil {
			c.callDuration = hist
		}
	}
	return c
}

// GetClient resolves a client's status and roles from the client-admin service.
func (c *Client) GetClient(ctx context.Context, clientID uuid.UUID) (*domain.RegistryClient, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "get_client")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "registry.get_client",
		trace.WithAttributes(attribute.String("client_id", clientID.String())),
	)
	defer span.End()

	url := fmt.Sprintf("%s/v1/clients/%s", c.baseURL, clientID.String())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "failed to build request")
		return nil, fmt.Errorf("%w: %w", domain.ErrInfrastructure, err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "registry call failed")
		c.logger.Error("session.registry.call_failed",
			zap.String("client_id", clientID.String()),
			zap.Error(err),
		)
		return nil, fmt.Errorf("%w: %w", domain.ErrInfrastructure, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("client %s: %w", clientID, domain.ErrNotFound)
	}

	if resp.StatusCode >= 500 {
		span.SetStatus(codes.Error, "registry returned 5xx")
		c.logger.Error("session.registry.call_failed",
			zap.String("client_id", clientID.String()),
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, fmt.Errorf("%w: registry returned %d", domain.ErrInfrastructure, resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: registry returned %d", domain.ErrInfrastructure, resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20 // 1 MB
	var cr clientResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&cr); err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("%w: decode response: %w", domain.ErrInfrastructure, err)
	}

	if cr.Status != "active" {
		return nil, fmt.Errorf("client %s status %q: %w", clientID, cr.Status, domain.ErrClientNotActive)
	}

	parsedID, err := uuid.Parse(cr.ID)
	if err != nil {
		return nil, fmt.Errorf("%w: parse client ID: %w", domain.ErrInfrastructure, err)
	}

	roles := make([]string, len(cr.Roles))
	for i, r := range cr.Roles {
		roles[i] = r.Name
	}

	return &domain.RegistryClient{
		ID:     parsedID,
		Status: cr.Status,
		Roles:  roles,
	}, nil
}
