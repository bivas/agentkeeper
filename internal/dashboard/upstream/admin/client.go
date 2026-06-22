// Package admin provides an HTTP client for client-admin read-through calls.
package admin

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

type listClientsWireResponse struct {
	Clients    []clientProfileWire `json:"clients"`
	NextCursor string              `json:"nextCursor"`
}

type clientProfileWire struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

type clientProfileDetailWire struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Roles       []roleRefWire     `json:"roles"`
	PathRules   []pathRuleWire    `json:"pathRules"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	DeletedAt   *time.Time        `json:"deletedAt,omitempty"`
}

type roleRefWire struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type pathRuleWire struct {
	ID          string    `json:"id"`
	ClientID    string    `json:"clientId"`
	Pattern     string    `json:"pattern"`
	PatternType string    `json:"patternType"`
	Effect      string    `json:"effect"`
	CreatedAt   time.Time `json:"createdAt"`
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

// ListClients fetches a paginated client list from client-admin GET /v1/clients.
func (c *Client) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "list_clients")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.client_admin.list_clients")
	defer span.End()

	query := buildListClientsQuery(q)
	reqURL := fmt.Sprintf("%s/v1/clients?%s", c.baseURL, query.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.ClientListPage{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("dashboard.client_admin.list_clients.unavailable", zap.Error(err))
		return domain.ClientListPage{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "client-admin returned non-200")
		c.logger.Error("dashboard.client_admin.list_clients.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.ClientListPage{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire listClientsWireResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.ClientListPage{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	clients := make([]domain.ClientSummary, len(wire.Clients))
	for i, profile := range wire.Clients {
		clients[i] = domain.ClientSummary{
			ID:          profile.ID,
			DisplayName: profile.DisplayName,
			Status:      profile.Status,
			CreatedAt:   profile.CreatedAt,
			UpdatedAt:   profile.UpdatedAt,
		}
	}

	return domain.ClientListPage{
		Clients:    clients,
		NextCursor: wire.NextCursor,
	}, nil
}

// GetClientProfile fetches the anchor client profile from client-admin GET /v1/clients/{id}.
func (c *Client) GetClientProfile(ctx context.Context, clientID string) (domain.ClientProfile, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "get_client_profile")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.client_admin.get_client_profile")
	defer span.End()

	reqURL := fmt.Sprintf("%s/v1/clients/%s", c.baseURL, clientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.ClientProfile{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("dashboard.client_admin.get_client_profile.unavailable", zap.Error(err))
		return domain.ClientProfile{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		span.SetStatus(codes.Error, "client-admin returned non-200")
		c.logger.Error("dashboard.client_admin.get_client_profile.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.ClientProfile{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire clientProfileDetailWire
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.ClientProfile{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return wireToClientProfile(wire), nil
}

func wireToClientProfile(wire clientProfileDetailWire) domain.ClientProfile {
	roles := make([]domain.RoleRef, len(wire.Roles))
	for i, r := range wire.Roles {
		roles[i] = domain.RoleRef{
			ID:        r.ID,
			Name:      r.Name,
			CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		}
	}

	pathRules := make([]domain.PathRule, len(wire.PathRules))
	for i, pr := range wire.PathRules {
		pathRules[i] = domain.PathRule{
			ID:          pr.ID,
			ClientID:    pr.ClientID,
			Pattern:     pr.Pattern,
			PatternType: pr.PatternType,
			Effect:      pr.Effect,
			CreatedAt:   pr.CreatedAt.UTC().Format(time.RFC3339),
		}
	}

	var deletedAt *string
	if wire.DeletedAt != nil {
		formatted := wire.DeletedAt.UTC().Format(time.RFC3339)
		deletedAt = &formatted
	}

	return domain.ClientProfile{
		Client: domain.ClientCore{
			ID:          wire.ID,
			DisplayName: wire.DisplayName,
			Status:      wire.Status,
			Metadata:    wire.Metadata,
			CreatedAt:   wire.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:   wire.UpdatedAt.UTC().Format(time.RFC3339),
			DeletedAt:   deletedAt,
		},
		Roles:     roles,
		PathRules: pathRules,
	}
}

type createClientWireRequest struct {
	DisplayName string            `json:"displayName"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

type clientCreatedWire struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

// CreateClient registers a client via client-admin POST /v1/clients.
func (c *Client) CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error) {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "create_client")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.client_admin.create_client")
	defer span.End()

	body, err := json.Marshal(createClientWireRequest{
		DisplayName: displayName,
		Metadata:    metadata,
	})
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "marshal request failed")
		return domain.ClientCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamRejected, err)
	}

	reqURL := fmt.Sprintf("%s/v1/clients", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(body))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "build request failed")
		return domain.ClientCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/json")

	identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("dashboard.client_admin.create_client.unavailable", zap.Error(err))
		return domain.ClientCreated{}, fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusCreated {
		span.SetStatus(codes.Error, "client-admin returned non-201")
		c.logger.Error("dashboard.client_admin.create_client.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return domain.ClientCreated{}, classifyHTTPStatus(resp.StatusCode)
	}

	const maxResponseBytes = 1 << 20
	var wire clientCreatedWire
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&wire); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "decode response failed")
		return domain.ClientCreated{}, fmt.Errorf("%w: decode response: %w", upstream.ErrUpstreamRejected, err)
	}

	return domain.ClientCreated{
		ID:          wire.ID,
		DisplayName: wire.DisplayName,
		Status:      wire.Status,
		Metadata:    wire.Metadata,
		CreatedAt:   wire.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   wire.UpdatedAt.UTC().Format(time.RFC3339),
	}, nil
}

// DeleteClient removes a client via client-admin DELETE /v1/clients/{id}.
func (c *Client) DeleteClient(ctx context.Context, clientID string) error {
	start := time.Now()
	defer func() {
		if c.callDuration != nil {
			c.callDuration.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("operation", "delete_client")))
		}
	}()

	ctx, span := c.tracer.Start(ctx, "dashboard.client_admin.delete_client")
	defer span.End()

	reqURL := fmt.Sprintf("%s/v1/clients/%s", c.baseURL, clientID)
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
		span.SetStatus(codes.Error, "client-admin call failed")
		c.logger.Error("dashboard.client_admin.delete_client.unavailable", zap.Error(err))
		return fmt.Errorf("%w: %w", upstream.ErrUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusNoContent {
		span.SetStatus(codes.Error, "client-admin returned non-204")
		c.logger.Error("dashboard.client_admin.delete_client.failed",
			zap.Int("status_code", resp.StatusCode),
		)
		return classifyHTTPStatus(resp.StatusCode)
	}

	return nil
}

// AssignRole is not yet implemented (US4).
func (c *Client) AssignRole(_ context.Context, _, _, _ string) (domain.RoleAssignment, error) {
	return domain.RoleAssignment{}, fmt.Errorf("%w: assign role not implemented", upstream.ErrUpstreamRejected)
}

// RevokeRole is not yet implemented (US4).
func (c *Client) RevokeRole(_ context.Context, _, _ string) error {
	return fmt.Errorf("%w: revoke role not implemented", upstream.ErrUpstreamRejected)
}

// GrantPathRule is not yet implemented (US4).
func (c *Client) GrantPathRule(_ context.Context, _, _, _ string) (domain.PathRuleCreated, error) {
	return domain.PathRuleCreated{}, fmt.Errorf("%w: grant path rule not implemented", upstream.ErrUpstreamRejected)
}

// RevokePathRule is not yet implemented (US4).
func (c *Client) RevokePathRule(_ context.Context, _, _ string) error {
	return fmt.Errorf("%w: revoke path rule not implemented", upstream.ErrUpstreamRejected)
}

var _ domain.ClientAdminPort = (*Client)(nil)

func buildListClientsQuery(q domain.ListClientsQuery) url.Values {
	values := url.Values{}
	if q.PageSize > 0 {
		values.Set("pageSize", strconv.Itoa(q.PageSize))
	}
	if q.Cursor != "" {
		values.Set("cursor", q.Cursor)
	}
	if q.Offset != nil {
		values.Set("offset", strconv.Itoa(*q.Offset))
	}
	for _, status := range q.Statuses {
		values.Add("status", status)
	}
	if q.NameQuery != "" {
		values.Set("name", q.NameQuery)
	}
	return values
}

func classifyHTTPStatus(statusCode int) error {
	switch {
	case statusCode == http.StatusBadGateway:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamRejected, statusCode)
	case statusCode >= 500:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamUnavailable, statusCode)
	case statusCode == http.StatusNotFound:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamNotFound, statusCode)
	case statusCode == http.StatusConflict:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamConflict, statusCode)
	case statusCode == http.StatusForbidden:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamDenied, statusCode)
	default:
		return fmt.Errorf("%w: client-admin returned %d", upstream.ErrUpstreamRejected, statusCode)
	}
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
