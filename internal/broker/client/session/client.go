// Package session provides an HTTP client for the session-manager service.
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
	"github.com/bivas/agentkeeper/internal/broker/identity"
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

type createSessionRequest struct {
	ClientID             string `json:"clientId"`
	Secret               string `json:"secret"`
	TTLSeconds           *int   `json:"ttlSeconds,omitempty"`
	RotatesFromSessionID string `json:"rotatesFromSessionId,omitempty"`
}

type createSessionResponse struct {
	SessionID string `json:"sessionId"`
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
	ClientID  string `json:"clientId"`
}

// CreateSession calls POST /v1/sessions to create a new session for the given client.
// A zero ttl means "use server default".
// An empty rotatesFromSessionID means this is an initial create, not a rotation successor.
func (c *Client) CreateSession(ctx context.Context, clientID, secret string, ttl time.Duration, rotatesFromSessionID string) (*identity.SessionResult, error) {
	ctx, span := c.tracer.Start(ctx, "broker.session.create")
	defer span.End()

	csReq := createSessionRequest{ClientID: clientID, Secret: secret}
	if ttl > 0 {
		secs := int(ttl.Seconds())
		csReq.TTLSeconds = &secs
	}
	if rotatesFromSessionID != "" {
		csReq.RotatesFromSessionID = rotatesFromSessionID
	}
	body, err := json.Marshal(csReq)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}

	url := fmt.Sprintf("%s/v1/sessions", c.baseURL)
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
		c.logger.Error("broker.session.create.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		span.SetStatus(codes.Error, "session-manager returned non-201")
		c.logger.Error("broker.session.create.failed", zap.Int("status_code", resp.StatusCode))
		return nil, fmt.Errorf("%w: session-manager returned %d", domain.ErrSessionManagerUnavailable, resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var cr createSessionResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&cr); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", domain.ErrSessionManagerUnavailable, err)
	}

	expiresAt, err := time.Parse(time.RFC3339, cr.ExpiresAt)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "parse expiry failed")
		return nil, fmt.Errorf("%w: parse expiresAt: %w", domain.ErrSessionManagerUnavailable, err)
	}

	span.SetAttributes(attribute.String("session.id", cr.SessionID))

	return &identity.SessionResult{
		SessionID: cr.SessionID,
		Token:     cr.Token,
		ExpiresAt: expiresAt,
		ClientID:  cr.ClientID,
	}, nil
}

type resolveKeyRequest struct {
	Key string `json:"key"`
}

type resolveKeyResponse struct {
	ClientID     string `json:"client_id"`
	ClientStatus string `json:"client_status"`
	KeyID        string `json:"key_id"`
	KeyPrefix    string `json:"key_prefix"`
}

// ResolveKey calls POST /v1/api-keys/resolve to resolve an API key to a client identity.
func (c *Client) ResolveKey(ctx context.Context, rawKey string) (*identity.ResolvedKeyResult, error) {
	ctx, span := c.tracer.Start(ctx, "broker.apikey.resolve")
	defer span.End()

	body, err := json.Marshal(resolveKeyRequest{Key: rawKey})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}

	url := fmt.Sprintf("%s/v1/api-keys/resolve", c.baseURL)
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
		c.logger.Error("broker.apikey.resolve.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", domain.ErrSessionManagerUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "resolve returned non-200")
		c.logger.Warn("broker.apikey.resolve.failed", zap.Int("status_code", resp.StatusCode))
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden,
			http.StatusNotFound, http.StatusGone,
			http.StatusUnprocessableEntity:
			return nil, fmt.Errorf("%w: status %d", domain.ErrKeyRejected, resp.StatusCode)
		default:
			return nil, fmt.Errorf("%w: resolve returned %d", domain.ErrSessionManagerUnavailable, resp.StatusCode)
		}
	}

	const maxResponseBytes = 1 << 20
	var rr resolveKeyResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&rr); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", domain.ErrSessionManagerUnavailable, err)
	}

	span.SetAttributes(
		attribute.String("key.prefix", rr.KeyPrefix),
		attribute.String("client.id", rr.ClientID),
	)

	return &identity.ResolvedKeyResult{
		ClientID:     rr.ClientID,
		ClientStatus: rr.ClientStatus,
		KeyID:        rr.KeyID,
		KeyPrefix:    rr.KeyPrefix,
	}, nil
}
