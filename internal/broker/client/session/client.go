// Package session provides an HTTP client for the session-manager's validate endpoint.
package session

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

type validateRequest struct {
	Token string `json:"token"`
}

type validateResponse struct {
	Valid    bool   `json:"valid"`
	ClientID string `json:"clientId"`
	Reason   string `json:"reason"`
}

// Client implements domain.SessionValidator via HTTP calls to session-manager.
type Client struct {
	baseURL      string
	httpClient   *http.Client
	logger       *zap.Logger
	tracer       trace.Tracer
	callDuration metric.Float64Histogram
}

// NewClient creates a SessionValidator backed by HTTP.
func NewClient(baseURL string, timeout time.Duration, logger *zap.Logger, tracer trace.Tracer, meter metric.Meter) *Client {
	c := &Client{
		baseURL:    baseURL,
		httpClient: &http.Client{Timeout: timeout},
		logger:     logger,
		tracer:     tracer,
	}
	if meter != nil {
		hist, err := meter.Float64Histogram("broker_session_validate_duration_seconds",
			metric.WithDescription("Duration of session-manager validate calls in seconds"),
			metric.WithUnit("s"),
		)
		if err == nil {
			c.callDuration = hist
		}
	}
	return c
}

// HealthCheck probes the session-manager's /healthz endpoint.
func (c *Client) HealthCheck(ctx context.Context) domain.HealthDetail {
	url := fmt.Sprintf("%s/healthz", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("build request: %v", err)}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("session-manager unreachable: %v", err)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return domain.HealthDetail{Healthy: false, Reason: fmt.Sprintf("session-manager returned %d", resp.StatusCode)}
	}
	return domain.HealthDetail{Healthy: true}
}

// Validate calls the session-manager to validate a session token.
func (c *Client) Validate(ctx context.Context, token string) (*domain.SessionInfo, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds())
		}
	}()

	ctx, span := c.tracer.Start(ctx, "broker.session.validate")
	defer span.End()

	body, err := json.Marshal(validateRequest{Token: token})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}

	url := fmt.Sprintf("%s/v1/sessions/validate", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("broker.session.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "session-manager returned non-200")
		c.logger.Error("broker.session.unavailable",
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, fmt.Errorf("%w: session-manager returned %d", domain.ErrSessionManagerUnavailable, resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var vr validateResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&vr); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", domain.ErrSessionManagerUnavailable, err)
	}

	span.SetAttributes(attribute.Bool("session.valid", vr.Valid))

	return &domain.SessionInfo{
		Valid:    vr.Valid,
		ClientID: vr.ClientID,
		Reason:   vr.Reason,
	}, nil
}
