// Package admin provides an HTTP client for the client-admin's authorization endpoint.
package admin

import (
	"bytes"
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

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type authorizeRequest struct {
	ClientID string `json:"clientId"`
	Path     string `json:"path"`
}

type authorizeResponse struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

// Client implements domain.AuthorizationChecker via HTTP calls to client-admin.
type Client struct {
	baseURL      string
	httpClient   *http.Client
	logger       *zap.Logger
	tracer       trace.Tracer
	callDuration metric.Float64Histogram
}

// NewClient creates an AuthorizationChecker backed by HTTP.
func NewClient(baseURL string, timeout time.Duration, logger *zap.Logger, tracer trace.Tracer, meter metric.Meter) *Client {
	c := &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
		logger:     logger,
		tracer:     tracer,
	}
	if meter != nil {
		hist, err := meter.Float64Histogram("broker_authz_check_duration_seconds",
			metric.WithDescription("Duration of client-admin authorization calls in seconds"),
			metric.WithUnit("s"),
		)
		if err == nil {
			c.callDuration = hist
		}
	}
	return c
}

// HealthCheck probes the client-admin's /healthz endpoint.
func (c *Client) HealthCheck(ctx context.Context) domain.HealthDetail {
	url := fmt.Sprintf("%s/healthz", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("build request: %v", err)}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("client-admin unreachable: %v", err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("client-admin returned %d", resp.StatusCode)}
	}
	return domain.HealthDetail{Healthy: true}
}

// CheckAuthorization calls client-admin to verify if a client is authorized for a path.
func (c *Client) CheckAuthorization(ctx context.Context, clientID string, path string) (*domain.AuthorizationResult, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds())
		}
	}()

	ctx, span := c.tracer.Start(ctx, "broker.authz.check",
		trace.WithAttributes(
			attribute.String("client_id", clientID),
			attribute.String("path", path),
		),
	)
	defer span.End()

	body, err := json.Marshal(authorizeRequest{ClientID: clientID, Path: path})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrClientAdminUnavailable, err)
	}

	url := fmt.Sprintf("%s/v1/authorize", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrClientAdminUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("broker.authz.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", domain.ErrClientAdminUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "client-admin returned non-200")
		c.logger.Error("broker.authz.unavailable",
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, fmt.Errorf("%w: client-admin returned %d", domain.ErrClientAdminUnavailable, resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var ar authorizeResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&ar); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", domain.ErrClientAdminUnavailable, err)
	}

	span.SetAttributes(attribute.Bool("authz.allowed", ar.Allowed))

	return &domain.AuthorizationResult{
		Allowed: ar.Allowed,
		Reason:  ar.Reason,
	}, nil
}
