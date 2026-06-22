// Package session provides an HTTP client for session-manager read-through calls.
package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
)

const sessionListPageSize = 50

// ErrSessionManagerUnavailable indicates session-manager could not satisfy the request.
var ErrSessionManagerUnavailable = errors.New("session-manager unavailable")

// CountConfig holds active-session count windowing parameters (research R8).
type CountConfig struct {
	Lookback time.Duration
	Window   time.Duration
	MaxPages int
}

// Client implements SessionManagerPort via HTTP calls to session-manager.
type Client struct {
	baseURL           string
	httpClient        *http.Client
	logger            *zap.Logger
	tracer            trace.Tracer
	callDuration      metric.Float64Histogram
	downstreamHeaders identity.DownstreamHeaders
	propagator        propagation.TextMapPropagator
	countCfg          CountConfig
	now               func() time.Time
}

// NewClient creates a SessionManagerPort backed by HTTP.
func NewClient(
	baseURL string,
	timeout time.Duration,
	countCfg CountConfig,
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
		countCfg:          countCfg,
		now:               time.Now,
	}
	if meter != nil {
		hist, err := meter.Float64Histogram("dashboard_session_manager_call_duration_seconds",
			metric.WithDescription("Duration of dashboard-api session-manager calls in seconds"),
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

type apiKeyWire struct {
	ID              string  `json:"id"`
	ClientID        string  `json:"client_id"`
	KeyPrefix       string  `json:"key_prefix"`
	Status          string  `json:"status"`
	CreatedAt       string  `json:"created_at"`
	ExpiresAt       *string `json:"expires_at,omitempty"`
	LastValidatedAt *string `json:"last_validated_at,omitempty"`
}

type listAPIKeysWireResponse struct {
	Keys []apiKeyWire `json:"keys"`
}

type listSessionsWireResponse struct {
	Sessions   []json.RawMessage `json:"sessions"`
	NextCursor string            `json:"nextCursor"`
}

type createAPIKeyWireRequest struct {
	ClientID  string  `json:"client_id"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

type createAPIKeyWireResponse struct {
	ID        string  `json:"id"`
	ClientID  string  `json:"client_id"`
	Key       string  `json:"key"`
	KeyPrefix string  `json:"key_prefix"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

type createCredentialWireRequest struct {
	ClientID string `json:"clientId"`
}

type createCredentialWireResponse struct {
	CredentialID string `json:"credentialId"`
	ClientID     string `json:"clientId"`
	Secret       string `json:"secret"`
	CreatedAt    string `json:"createdAt"`
}

// ListAPIKeys fetches non-secret API key summaries for a client.
func (c *Client) ListAPIKeys(ctx context.Context, clientID string) ([]domain.APIKeySummary, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "list_api_keys")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.list_api_keys")
	defer span.End()

	query := url.Values{}
	query.Set("client_id", clientID)
	reqURL := fmt.Sprintf("%s/v1/api-keys?%s", c.baseURL, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return nil, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("dashboard.session_manager.list_api_keys.unavailable", zap.Error(err))
		return nil, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "session-manager returned non-200")
		c.logger.Error("dashboard.session_manager.list_api_keys.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire listAPIKeysWireResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return nil, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	keys := make([]domain.APIKeySummary, len(wire.Keys))
	for i, k := range wire.Keys {
		keys[i] = domain.APIKeySummary{
			ID:              k.ID,
			ClientID:        k.ClientID,
			KeyPrefix:       k.KeyPrefix,
			Status:          k.Status,
			CreatedAt:       k.CreatedAt,
			ExpiresAt:       k.ExpiresAt,
			LastValidatedAt: k.LastValidatedAt,
		}
	}
	return keys, nil
}

// CountActiveSessions sums active sessions by iterating consecutive created_at windows (R8).
func (c *Client) CountActiveSessions(ctx context.Context, clientID string) (int, bool, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "count_active_sessions")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.count_active_sessions")
	defer span.End()

	now := c.now().UTC()
	horizon := now.Add(-c.countCfg.Lookback)
	window := c.countCfg.Window
	if window <= 0 {
		window = 168 * time.Hour
	}
	maxPages := c.countCfg.MaxPages
	if maxPages <= 0 {
		maxPages = 20
	}

	total := 0
	capped := false
	end := now

	for end.After(horizon) {
		startTime := end.Add(-window)
		if startTime.Before(horizon) {
			startTime = horizon
		}
		isOldestWindow := startTime.Equal(horizon)

		windowCount, windowCapped, err := c.countActiveSessionsInWindow(ctx, clientID, startTime, end, maxPages)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, "window count failed")
			return 0, false, err
		}
		total += windowCount
		if windowCapped {
			capped = true
		}
		if isOldestWindow && windowCount > 0 {
			capped = true
		}

		end = startTime
	}

	return total, capped, nil
}

func (c *Client) countActiveSessionsInWindow(
	ctx context.Context,
	clientID string,
	windowStart, windowEnd time.Time,
	maxPages int,
) (int, bool, error) {
	cursor := ""
	pages := 0
	total := 0
	capped := false

	for {
		if pages >= maxPages {
			capped = true
			break
		}

		page, nextCursor, err := c.listActiveSessionsPage(ctx, clientID, windowStart, windowEnd, cursor)
		if err != nil {
			return 0, false, err
		}
		total += len(page)
		pages++

		if nextCursor == "" {
			break
		}
		cursor = nextCursor
	}

	return total, capped, nil
}

func (c *Client) listActiveSessionsPage(
	ctx context.Context,
	clientID string,
	windowStart, windowEnd time.Time,
	cursor string,
) ([]json.RawMessage, string, error) {
	query := url.Values{}
	query.Set("client_id", clientID)
	query.Set("status", "active")
	query.Set("start", windowStart.UTC().Format(time.RFC3339Nano))
	query.Set("end", windowEnd.UTC().Format(time.RFC3339Nano))
	query.Set("limit", strconv.Itoa(sessionListPageSize))
	if cursor != "" {
		query.Set("cursor", cursor)
	}

	reqURL := fmt.Sprintf("%s/v1/sessions?%s", c.baseURL, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.logger.Error("dashboard.session_manager.list_sessions.unavailable", zap.Error(err))
		return nil, "", fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("dashboard.session_manager.list_sessions.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return nil, "", classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire listSessionsWireResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		return nil, "", fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return wire.Sessions, wire.NextCursor, nil
}

// CreateAPIKey mints an API key via session-manager POST /v1/api-keys.
// The raw key is returned to the caller and must never be logged or traced.
func (c *Client) CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.APIKeyCreated, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "create_api_key")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.create_api_key")
	defer span.End()

	reqBody, err := json.Marshal(createAPIKeyWireRequest{
		ClientID:  clientID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return domain.APIKeyCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamRejected, err)
	}

	reqURL := fmt.Sprintf("%s/v1/api-keys", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(reqBody))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.APIKeyCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("dashboard.session_manager.create_api_key.unavailable", zap.Error(err))
		return domain.APIKeyCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		span.SetStatus(codes.Error, "session-manager returned non-201")
		c.logger.Error("dashboard.session_manager.create_api_key.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.APIKeyCreated{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire createAPIKeyWireResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.APIKeyCreated{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return domain.APIKeyCreated{
		ID:        wire.ID,
		ClientID:  wire.ClientID,
		Key:       wire.Key,
		KeyPrefix: wire.KeyPrefix,
		Status:    wire.Status,
		CreatedAt: wire.CreatedAt,
		ExpiresAt: wire.ExpiresAt,
	}, nil
}

// RevokeAPIKey revokes an API key via session-manager DELETE /v1/api-keys/{keyId}.
func (c *Client) RevokeAPIKey(ctx context.Context, keyID string) error {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "revoke_api_key")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.revoke_api_key")
	defer span.End()

	reqURL := fmt.Sprintf("%s/v1/api-keys/%s", c.baseURL, keyID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, reqURL, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("dashboard.session_manager.revoke_api_key.unavailable", zap.Error(err))
		return fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNoContent {
		span.SetStatus(codes.Error, "session-manager returned non-204")
		c.logger.Error("dashboard.session_manager.revoke_api_key.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return classifyHTTPStatus(resp.StatusCode)
	}

	return nil
}

// CreateCredential mints a client credential via session-manager POST /v1/credentials.
// The raw secret is returned to the caller and must never be logged or traced.
func (c *Client) CreateCredential(ctx context.Context, clientID string) (domain.CredentialCreated, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "create_credential")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.create_credential")
	defer span.End()

	reqBody, err := json.Marshal(createCredentialWireRequest{ClientID: clientID})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return domain.CredentialCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamRejected, err)
	}

	reqURL := fmt.Sprintf("%s/v1/credentials", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(reqBody))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.CredentialCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("dashboard.session_manager.create_credential.unavailable", zap.Error(err))
		return domain.CredentialCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		span.SetStatus(codes.Error, "session-manager returned non-201")
		c.logger.Error("dashboard.session_manager.create_credential.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.CredentialCreated{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire createCredentialWireResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.CredentialCreated{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return domain.CredentialCreated{
		CredentialID: wire.CredentialID,
		ClientID:     wire.ClientID,
		Secret:       wire.Secret,
		CreatedAt:    wire.CreatedAt,
	}, nil
}

// RevokeClientSessions revokes all active sessions for a client via session-manager DELETE /v1/sessions/by-client/{clientId}.
func (c *Client) RevokeClientSessions(ctx context.Context, clientID string) (domain.SessionsRevoked, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "revoke_client_sessions")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.session_manager.revoke_client_sessions")
	defer span.End()

	reqURL := fmt.Sprintf("%s/v1/sessions/by-client/%s", c.baseURL, clientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, reqURL, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.SessionsRevoked{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session-manager call failed")
		c.logger.Error("dashboard.session_manager.revoke_client_sessions.unavailable", zap.Error(err))
		return domain.SessionsRevoked{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "session-manager returned non-200")
		c.logger.Error("dashboard.session_manager.revoke_client_sessions.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.SessionsRevoked{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire struct {
		ClientID     string `json:"clientId"`
		RevokedCount int    `json:"revokedCount"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.SessionsRevoked{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return domain.SessionsRevoked{
		ClientID:     wire.ClientID,
		RevokedCount: wire.RevokedCount,
	}, nil
}

// HealthCheck probes session-manager GET /healthz for readiness.
func (c *Client) HealthCheck(ctx context.Context) error {
	reqURL := fmt.Sprintf("%s/healthz", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("session-manager unreachable: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("session-manager unreachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("session-manager unreachable: returned %d", resp.StatusCode)
	}
	return nil
}

var _ domain.SessionManagerPort = (*Client)(nil)

func classifyHTTPStatus(statusCode int) error {
	switch {
	case statusCode == http.StatusBadGateway:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamRejected, statusCode)
	case statusCode >= 500:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamUnavailable, statusCode)
	case statusCode == http.StatusNotFound:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamNotFound, statusCode)
	case statusCode == http.StatusConflict:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamConflict, statusCode)
	case statusCode == http.StatusForbidden:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamDenied, statusCode)
	default:
		return fmt.Errorf("%w: session-manager returned %d", upstream.ErrUpstreamRejected, statusCode)
	}
}
