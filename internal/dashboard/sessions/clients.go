package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/operator"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// ErrDownstreamTransport indicates a transport failure or downstream 5xx response.
var ErrDownstreamTransport = errors.New("downstream transport error")

// ListParams are the resolved query parameters for session-manager GET /v1/sessions.
type ListParams struct {
	Start     string
	End       string
	Status    []string
	ClientID  string
	Limit     int
	Cursor    string
	RequestID string
}

// DownstreamPage is one page of flat sessions from session-manager.
type DownstreamPage struct {
	Sessions   []DownstreamSession
	NextCursor string
}

// SessionLister fans out to session-manager GET /v1/sessions (contracts/downstream-fanout.md §1).
type SessionLister interface {
	List(ctx context.Context, params ListParams) (DownstreamPage, error)
}

// SessionRevoker fans out to session-manager DELETE /v1/sessions/{sessionId} (§2).
type SessionRevoker interface {
	Revoke(ctx context.Context, sessionID uuid.UUID, id operator.Identity, correlationID string) (RevokeOutcome, error)
}

// ClientNamer resolves client display names via client-admin GET /v1/clients (§3).
type ClientNamer interface {
	Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// FieldError is one platform error envelope detail entry.
type FieldError struct {
	Field   string
	Message string
}

// DownstreamError carries a decoded platform error envelope from a downstream service.
type DownstreamError struct {
	StatusCode int
	Code       string
	Message    string
	Details    []FieldError
}

func (e *DownstreamError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("downstream %d: %s", e.StatusCode, e.Code)
}

type platformErrorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Details []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"details,omitempty"`
}

const maxDownstreamResponseBytes = 1 << 20 // 1 MB

// downstreamClient is the shared HTTP base for sessions slice fan-out clients (T007).
type downstreamClient struct {
	baseURL           string
	httpClient        *http.Client
	logger            *zap.Logger
	tracer            trace.Tracer
	callDuration      metric.Float64Histogram
	downstreamHeaders identity.DownstreamHeaders
	propagator        propagation.TextMapPropagator
}

// DownstreamClientConfig holds shared HTTP client wiring for fan-out clients.
type DownstreamClientConfig struct {
	BaseURL           string
	Timeout           time.Duration
	Logger            *zap.Logger
	Tracer            trace.Tracer
	Meter             metric.Meter
	DownstreamHeaders identity.DownstreamHeaders
}

// NewDownstreamClientConfig builds a DownstreamClientConfig from common wiring parameters.
func NewDownstreamClientConfig(
	baseURL string,
	timeout time.Duration,
	logger *zap.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
	headers identity.DownstreamHeaders,
) DownstreamClientConfig {
	return DownstreamClientConfig{
		BaseURL:           baseURL,
		Timeout:           timeout,
		Logger:            logger,
		Tracer:            tracer,
		Meter:             meter,
		DownstreamHeaders: headers,
	}
}

func newDownstreamClient(cfg DownstreamClientConfig) *downstreamClient {
	c := &downstreamClient{
		baseURL:           cfg.BaseURL,
		httpClient:        &http.Client{Timeout: cfg.Timeout},
		logger:            cfg.Logger,
		tracer:            cfg.Tracer,
		downstreamHeaders: cfg.DownstreamHeaders,
		propagator:        otel.GetTextMapPropagator(),
	}
	if cfg.Meter != nil {
		hist, err := cfg.Meter.Float64Histogram("dashboard_sessions_downstream_call_duration_seconds",
			metric.WithDescription("Duration of dashboard-api sessions slice downstream HTTP calls in seconds"),
			metric.WithUnit("s"),
		)
		if err == nil {
			c.callDuration = hist
		} else if cfg.Logger != nil {
			cfg.Logger.Warn("sessions.downstream.metrics_unavailable", zap.Error(err))
		}
	}
	return c
}

type downstreamCall struct {
	ctx       context.Context
	span      trace.Span
	operation string
	start     time.Time
}

func (c *downstreamClient) beginCall(ctx context.Context, spanName, operation string, attrs ...attribute.KeyValue) downstreamCall {
	start := time.Now()
	ctx, span := c.tracer.Start(ctx, spanName, trace.WithAttributes(attrs...))
	return downstreamCall{ctx: ctx, span: span, operation: operation, start: start}
}

func (c *downstreamClient) endCall(call downstreamCall, err error) {
	if err != nil {
		call.span.RecordError(err)
		call.span.SetStatus(codes.Error, err.Error())
	}
	call.span.End()
	if c.callDuration != nil {
		c.callDuration.Record(call.ctx, time.Since(call.start).Seconds(),
			metric.WithAttributes(attribute.String("operation", call.operation)))
	}
}

func (c *downstreamClient) newRequest(ctx context.Context, method, url string, injectIdentity bool) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: build request: %w", ErrDownstreamTransport, err)
	}
	if injectIdentity {
		identity.InjectDownstream(ctx, req, c.downstreamHeaders)
	}
	c.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	return req, nil
}

func (c *downstreamClient) do(req *http.Request) (*http.Response, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if c.logger != nil {
			c.logger.Error("sessions.downstream.call_failed",
				zap.String("method", req.Method),
				zap.String("url", req.URL.String()),
				zap.Error(err),
			)
		}
		return nil, fmt.Errorf("%w: %w", ErrDownstreamTransport, err)
	}
	return resp, nil
}

func decodePlatformError(resp *http.Response) (*DownstreamError, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownstreamResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read error body: %w", err)
	}

	var pe platformErrorBody
	if len(body) > 0 {
		if err := json.Unmarshal(body, &pe); err != nil {
			return &DownstreamError{
				StatusCode: resp.StatusCode,
				Code:       "upstream_error",
				Message:    http.StatusText(resp.StatusCode),
			}, nil
		}
	}

	details := make([]FieldError, len(pe.Details))
	for i, d := range pe.Details {
		details[i] = FieldError{Field: d.Field, Message: d.Message}
	}

	code := pe.Error
	if code == "" {
		code = "upstream_error"
	}
	message := pe.Message
	if message == "" {
		message = http.StatusText(resp.StatusCode)
	}

	return &DownstreamError{
		StatusCode: resp.StatusCode,
		Code:       code,
		Message:    message,
		Details:    details,
	}, nil
}

func (c *downstreamClient) readSuccessJSON(resp *http.Response, dst any) error {
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 500 {
		if c.logger != nil {
			c.logger.Error("sessions.downstream.call_failed",
				zap.Int("status_code", resp.StatusCode),
			)
		}
		de, err := decodePlatformError(resp)
		if err != nil {
			return fmt.Errorf("%w: decode error body: %w", ErrDownstreamTransport, err)
		}
		return fmt.Errorf("%w: %w", ErrDownstreamTransport, de)
	}

	if resp.StatusCode != http.StatusOK {
		de, err := decodePlatformError(resp)
		if err != nil {
			return fmt.Errorf("decode error body: %w", err)
		}
		return de
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxDownstreamResponseBytes)).Decode(dst); err != nil {
		return fmt.Errorf("%w: decode response: %w", ErrDownstreamTransport, err)
	}
	return nil
}

func (c *downstreamClient) closeNonSuccess(resp *http.Response) (*DownstreamError, error) {
	defer func() { _ = resp.Body.Close() }()
	return decodePlatformError(resp)
}

type sessionListerClient struct {
	*downstreamClient
}

type listSessionsResponse struct {
	Sessions   []DownstreamSession `json:"sessions"`
	NextCursor string              `json:"nextCursor"`
}

// NewSessionListerClient creates a SessionLister backed by session-manager HTTP.
func NewSessionListerClient(cfg DownstreamClientConfig) SessionLister {
	return &sessionListerClient{downstreamClient: newDownstreamClient(cfg)}
}

func (c *sessionListerClient) List(ctx context.Context, params ListParams) (DownstreamPage, error) {
	call := c.beginCall(ctx, "dashboard.sessions.list_sessions", "list_sessions",
		attribute.String("start", params.Start),
		attribute.String("end", params.End),
	)
	var err error
	defer func() { c.endCall(call, err) }()

	u, err := url.Parse(c.baseURL + "/v1/sessions")
	if err != nil {
		return DownstreamPage{}, fmt.Errorf("%w: parse base url: %w", ErrDownstreamTransport, err)
	}
	q := u.Query()
	q.Set("start", params.Start)
	q.Set("end", params.End)
	for _, st := range params.Status {
		q.Add("status", st)
	}
	if params.ClientID != "" {
		q.Set("client_id", params.ClientID)
	}
	if params.Limit > 0 {
		q.Set("limit", strconv.Itoa(params.Limit))
	}
	if params.Cursor != "" {
		q.Set("cursor", params.Cursor)
	}
	u.RawQuery = q.Encode()

	req, err := c.newRequest(call.ctx, http.MethodGet, u.String(), false)
	if err != nil {
		return DownstreamPage{}, err
	}
	if params.RequestID != "" {
		req.Header.Set("X-Request-Id", params.RequestID)
	}

	resp, err := c.do(req) //nolint:bodyclose // readSuccessJSON closes the response body
	if err != nil {
		return DownstreamPage{}, err
	}

	var body listSessionsResponse
	if readErr := c.readSuccessJSON(resp, &body); readErr != nil {
		err = readErr
		if de, ok := readErr.(*DownstreamError); ok {
			return DownstreamPage{}, de
		}
		return DownstreamPage{}, readErr
	}

	return DownstreamPage(body), nil
}

type clientNamerClient struct {
	*downstreamClient
}

type listClientsItem struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

type listClientsResponse struct {
	Clients    []listClientsItem `json:"clients"`
	NextCursor string            `json:"nextCursor"`
}

// NewClientNamerClient creates a ClientNamer backed by client-admin HTTP.
func NewClientNamerClient(cfg DownstreamClientConfig) ClientNamer {
	return &clientNamerClient{downstreamClient: newDownstreamClient(cfg)}
}

func (c *clientNamerClient) logNameResolutionDegraded(reason string, requested, resolved int, err error) {
	if c.logger == nil {
		return
	}
	fields := []zap.Field{
		zap.String("reason", reason),
		zap.Int("requested_client_count", requested),
		zap.Int("resolved_client_count", resolved),
	}
	if err != nil {
		fields = append(fields, zap.Error(err))
	}
	c.logger.Warn("sessions.name_resolution.degraded", fields...)
}

func (c *clientNamerClient) Names(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}

	call := c.beginCall(ctx, "dashboard.sessions.list_clients", "list_clients")
	var err error
	defer func() { c.endCall(call, err) }()

	want := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	found := make(map[uuid.UUID]string, len(ids))

	cursor := ""
	for len(found) < len(want) {
		u, parseErr := url.Parse(c.baseURL + "/v1/clients")
		if parseErr != nil {
			err = fmt.Errorf("%w: parse base url: %w", ErrDownstreamTransport, parseErr)
			return nil, err
		}
		q := u.Query()
		q.Set("pageSize", "200")
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		u.RawQuery = q.Encode()

		req, reqErr := c.newRequest(call.ctx, http.MethodGet, u.String(), false)
		if reqErr != nil {
			err = reqErr
			return nil, err
		}

		resp, doErr := c.do(req) //nolint:bodyclose // readSuccessJSON closes the response body
		if doErr != nil {
			err = doErr
			c.logNameResolutionDegraded("upstream_unavailable", len(want), len(found), err)
			return nil, err
		}

		var body listClientsResponse
		if readErr := c.readSuccessJSON(resp, &body); readErr != nil {
			err = readErr
			c.logNameResolutionDegraded("upstream_unavailable", len(want), len(found), err)
			return nil, readErr
		}

		for _, client := range body.Clients {
			id, idErr := uuid.Parse(client.ID)
			if idErr != nil {
				continue
			}
			if _, ok := want[id]; ok && client.DisplayName != "" {
				found[id] = client.DisplayName
			}
		}

		if body.NextCursor == "" {
			break
		}
		cursor = body.NextCursor
	}

	if len(found) < len(want) {
		c.logNameResolutionDegraded("partial_resolution", len(want), len(found), nil)
	}

	return found, nil
}

type sessionRevokerClient struct {
	*downstreamClient
}

type revokeSessionResponse struct {
	SessionID  string `json:"sessionId"`
	Status     string `json:"status"`
	Idempotent bool   `json:"idempotent"`
}

// NewSessionRevokerClient creates a SessionRevoker backed by session-manager HTTP.
func NewSessionRevokerClient(cfg DownstreamClientConfig) SessionRevoker {
	return &sessionRevokerClient{downstreamClient: newDownstreamClient(cfg)}
}

func (c *sessionRevokerClient) Revoke(ctx context.Context, sessionID uuid.UUID, id operator.Identity, correlationID string) (RevokeOutcome, error) {
	call := c.beginCall(ctx, "dashboard.sessions.revoke_session", "revoke_session",
		attribute.String("session_id", sessionID.String()),
	)
	var err error
	defer func() { c.endCall(call, err) }()

	ctx = operator.WithIdentity(ctx, id)

	u := c.baseURL + "/v1/sessions/" + sessionID.String()
	req, err := c.newRequest(ctx, http.MethodDelete, u, true)
	if err != nil {
		return RevokeOutcome{}, err
	}
	if correlationID != "" {
		req.Header.Set("X-Request-Id", correlationID)
	}

	resp, err := c.do(req)
	if err != nil {
		return RevokeOutcome{}, err
	}

	switch resp.StatusCode {
	case http.StatusOK:
		defer func() { _ = resp.Body.Close() }()
		var body revokeSessionResponse
		if decodeErr := json.NewDecoder(io.LimitReader(resp.Body, maxDownstreamResponseBytes)).Decode(&body); decodeErr != nil {
			err = fmt.Errorf("%w: decode response: %w", ErrDownstreamTransport, decodeErr)
			return RevokeOutcome{}, err
		}
		status := body.Status
		if status == "" {
			status = "revoked"
		}
		return RevokeOutcome{
			SessionID:        sessionID.String(),
			Status:           status,
			DownstreamStatus: http.StatusOK,
			Outcome:          RevokeResultSuccess,
			Idempotent:       body.Idempotent,
		}, nil
	case http.StatusNotFound:
		_, err = c.closeNonSuccess(resp)
		return RevokeOutcome{
			SessionID:        sessionID.String(),
			DownstreamStatus: http.StatusNotFound,
			Outcome:          RevokeResultNotFound,
		}, nil
	default:
		if resp.StatusCode >= 500 {
			de, closeErr := c.closeNonSuccess(resp)
			if closeErr != nil {
				err = closeErr
				return RevokeOutcome{}, fmt.Errorf("%w: %w", ErrDownstreamTransport, closeErr)
			}
			err = fmt.Errorf("%w: %w", ErrDownstreamTransport, de)
			return RevokeOutcome{
				SessionID:        sessionID.String(),
				DownstreamStatus: resp.StatusCode,
				Outcome:          RevokeResultUpstreamError,
			}, nil
		}
		de, closeErr := c.closeNonSuccess(resp)
		if closeErr != nil {
			err = closeErr
			return RevokeOutcome{}, closeErr
		}
		err = de
		return RevokeOutcome{}, de
	}
}
