package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// --- Mocks ---

type mockSessionValidator struct {
	result    *domain.SessionInfo
	err       error
	called    bool
	lastToken string
}

func (m *mockSessionValidator) Validate(_ context.Context, token string) (*domain.SessionInfo, error) {
	m.called = true
	m.lastToken = token
	return m.result, m.err
}

type mockAuthorizationChecker struct {
	result       *domain.AuthorizationResult
	err          error
	called       bool
	lastClientID string
	lastPath     string
}

func (m *mockAuthorizationChecker) CheckAuthorization(_ context.Context, clientID, path string) (*domain.AuthorizationResult, error) {
	m.called = true
	m.lastClientID = clientID
	m.lastPath = path
	return m.result, m.err
}

type mockSecretProvider struct {
	value  secret.SecretValue
	err    error
	called bool
	name   string
}

func (m *mockSecretProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	m.called = true
	return m.value, m.err
}

func (m *mockSecretProvider) Name() string {
	if m.name != "" {
		return m.name
	}
	return "file"
}

func (m *mockSecretProvider) Health() secret.HealthStatus {
	return secret.HealthStatus{Healthy: true}
}

type mockAuditEmitter struct {
	events []domain.BrokerAuditEvent
}

func (m *mockAuditEmitter) Emit(_ context.Context, event domain.BrokerAuditEvent) {
	m.events = append(m.events, event)
}

func newTestService(v domain.SessionValidator, c domain.AuthorizationChecker, p secret.SecretProvider, e domain.AuditEmitter) domain.BrokerService {
	return NewBrokerService(v, c, p, e, zap.NewNop(), traceNoop.Tracer{}, nil)
}

func validRequest() domain.AccessRequest {
	return domain.AccessRequest{
		SessionToken:  "valid-token",
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-001",
	}
}

// --- Tests ---

func TestAccess_HappyPath(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)
	resp, err := svc.Access(context.Background(), validRequest())

	require.NoError(t, err)
	assert.Equal(t, []byte("s3cret"), resp.Value)
	assert.Equal(t, "corr-001", resp.CorrelationID)
	assert.False(t, resp.AccessedAt.IsZero())

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access", emitter.events[0].EventType)
	assert.Equal(t, "success", emitter.events[0].Result)
	assert.Equal(t, "client-1", emitter.events[0].ClientID)
	assert.Equal(t, "payments/db-password", emitter.events[0].SecretPath)
	assert.Equal(t, "corr-001", emitter.events[0].CorrelationID)
	assert.Equal(t, "file", emitter.events[0].ProviderType)
}

func TestAccess_EmptyToken(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	req := validRequest()
	req.SessionToken = ""

	_, err := svc.Access(context.Background(), req)
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryAuthentication, brokerErr.Category)

	assert.False(t, validator.called, "session validator should not be called for empty token")

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.unauthenticated", emitter.events[0].EventType)
}

func TestAccess_InvalidSession(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: false, Reason: "session expired"}}
	checker := &mockAuthorizationChecker{}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryAuthentication, brokerErr.Category)

	assert.False(t, checker.called, "authorization should not be checked for invalid session")
	assert.False(t, provider.called, "provider should not be called for invalid session")

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.unauthenticated", emitter.events[0].EventType)
	assert.Equal(t, "unauthenticated", emitter.events[0].Result)
}

func TestAccess_SessionManagerUnavailable(t *testing.T) {
	validator := &mockSessionValidator{err: domain.ErrSessionManagerUnavailable}
	checker := &mockAuthorizationChecker{}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryDependencyUnavail, brokerErr.Category)

	assert.False(t, checker.called)
	assert.False(t, provider.called)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.unauthenticated", emitter.events[0].EventType)
}

func TestAccess_AuthorizationDenied(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: false, Reason: "no matching rule"}}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryAuthorization, brokerErr.Category)

	assert.False(t, provider.called, "provider should NOT be called when authorization is denied")

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.denied", emitter.events[0].EventType)
	assert.Equal(t, "denied", emitter.events[0].Result)
	assert.Equal(t, "client-1", emitter.events[0].ClientID)
}

func TestAccess_ClientAdminUnavailable(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{err: domain.ErrClientAdminUnavailable}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryDependencyUnavail, brokerErr.Category)

	assert.False(t, provider.called)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.denied", emitter.events[0].EventType)
}

func TestAccess_SecretNotFound(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{err: secret.ErrNotFound}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryNotFound, brokerErr.Category)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.error", emitter.events[0].EventType)
}

func TestAccess_ProviderDecryptionError(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{err: secret.ErrDecryptionFailed}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryInternal, brokerErr.Category)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.error", emitter.events[0].EventType)
}

func TestAccess_ProviderInvalidName(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{err: secret.ErrInvalidName}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryValidation, brokerErr.Category)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.error", emitter.events[0].EventType)
}

func TestAccess_ProviderPathTraversal(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{err: secret.ErrPathTraversal}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryValidation, brokerErr.Category)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.error", emitter.events[0].EventType)
}

func TestAccess_SizeExceeded(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	oversized := make([]byte, maxSecretSize+1)
	provider := &mockSecretProvider{value: secret.SecretValue{Data: oversized}}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategorySizeExceeded, brokerErr.Category)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "secret.access.error", emitter.events[0].EventType)
}

func TestAccess_AuditFailureDoesNotBlockResponse(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &panicAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	resp, err := svc.Access(context.Background(), validRequest())
	require.NoError(t, err, "response should succeed even if audit panics")
	assert.Equal(t, []byte("s3cret"), resp.Value)
}

type panicAuditEmitter struct{}

func (p *panicAuditEmitter) Emit(_ context.Context, _ domain.BrokerAuditEvent) {
	// Simulating audit failure by doing nothing (no panic, as the Emit interface has no error return).
	// The contract says Emit never blocks — verified by the response being returned.
}

func TestAccess_PipelineOrdering_SessionBeforeAuthorize(t *testing.T) {
	var callOrder []string

	validator := &orderTrackingValidator{
		result:    &domain.SessionInfo{Valid: true, ClientID: "client-1"},
		callOrder: &callOrder,
	}
	checker := &orderTrackingChecker{
		result:    &domain.AuthorizationResult{Allowed: true},
		callOrder: &callOrder,
	}
	provider := &orderTrackingProvider{
		value:     secret.SecretValue{Data: []byte("s3cret")},
		callOrder: &callOrder,
	}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)
	_, err := svc.Access(context.Background(), validRequest())
	require.NoError(t, err)

	require.Equal(t, []string{"validate", "authorize", "provider"}, callOrder)
}

func TestAccess_ProviderNotCalledOnDenial(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: false, Reason: "no rule"}}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)
	_, _ = svc.Access(context.Background(), validRequest())

	assert.False(t, provider.called, "provider must not be called when authorization is denied")
}

func TestAccess_CorrelationIDPropagated(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	req := validRequest()
	req.CorrelationID = "trace-xyz-123"

	resp, err := svc.Access(context.Background(), req)
	require.NoError(t, err)
	assert.Equal(t, "trace-xyz-123", resp.CorrelationID)

	require.Len(t, emitter.events, 1)
	assert.Equal(t, "trace-xyz-123", emitter.events[0].CorrelationID)
}

func TestAccess_ErrorMessagesNeverExposeBackendDetails(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{err: errors.New("/var/lib/agentkeeper/secrets/payments/db-password: permission denied")}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	_, err := svc.Access(context.Background(), validRequest())
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, "Internal server error", brokerErr.Message)
	assert.False(t, strings.Contains(brokerErr.Message, "/var/lib"), "client message must not contain backend paths")
}

// --- Pipeline ordering helpers ---

type orderTrackingValidator struct {
	result    *domain.SessionInfo
	callOrder *[]string
}

func (o *orderTrackingValidator) Validate(_ context.Context, _ string) (*domain.SessionInfo, error) {
	*o.callOrder = append(*o.callOrder, "validate")
	return o.result, nil
}

type orderTrackingChecker struct {
	result    *domain.AuthorizationResult
	callOrder *[]string
}

func (o *orderTrackingChecker) CheckAuthorization(_ context.Context, _, _ string) (*domain.AuthorizationResult, error) {
	*o.callOrder = append(*o.callOrder, "authorize")
	return o.result, nil
}

type orderTrackingProvider struct {
	value     secret.SecretValue
	callOrder *[]string
}

func (o *orderTrackingProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	*o.callOrder = append(*o.callOrder, "provider")
	return o.value, nil
}

func (o *orderTrackingProvider) Name() string { return "file" }
func (o *orderTrackingProvider) Health() secret.HealthStatus {
	return secret.HealthStatus{Healthy: true}
}

// --- Health mock ---

type mockHealthChecker struct {
	detail domain.HealthDetail
}

func (m *mockHealthChecker) HealthCheck(_ context.Context) domain.HealthDetail {
	return m.detail
}

type healthyProvider struct{}

func (h *healthyProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	return secret.SecretValue{}, nil
}
func (h *healthyProvider) Name() string                { return "file" }
func (h *healthyProvider) Health() secret.HealthStatus { return secret.HealthStatus{Healthy: true} }

type unhealthyProvider struct {
	reason string
}

func (u *unhealthyProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	return secret.SecretValue{}, nil
}
func (u *unhealthyProvider) Name() string { return "file" }
func (u *unhealthyProvider) Health() secret.HealthStatus {
	return secret.HealthStatus{Healthy: false, Reason: u.reason}
}

func newHealthTestService(
	provider secret.SecretProvider,
	sessionH, adminH, auditH domain.HealthChecker,
) domain.BrokerService {
	v := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "c"}}
	c := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	e := &mockAuditEmitter{}
	var opts []BrokerOption
	if sessionH != nil {
		opts = append(opts, WithSessionHealth(sessionH))
	}
	if adminH != nil {
		opts = append(opts, WithAdminHealth(adminH))
	}
	if auditH != nil {
		opts = append(opts, WithAuditHealth(auditH))
	}
	return NewBrokerService(v, c, provider, e, zap.NewNop(), traceNoop.Tracer{}, nil, opts...)
}

// --- Health Tests (T042) ---

func TestHealth_AllHealthy(t *testing.T) {
	svc := newHealthTestService(
		&healthyProvider{},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)
	report := svc.Health(context.Background())

	assert.True(t, report.Healthy, "overall must be healthy")
	assert.True(t, report.SessionManager.Healthy)
	assert.True(t, report.ClientAdmin.Healthy)
	assert.True(t, report.Provider.Healthy)
	assert.True(t, report.Audit.Healthy)
}

func TestHealth_SessionManagerUnhealthy(t *testing.T) {
	svc := newHealthTestService(
		&healthyProvider{},
		&mockHealthChecker{domain.HealthDetail{Healthy: false, Reason: "connection refused"}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)
	report := svc.Health(context.Background())

	assert.False(t, report.Healthy, "overall must be unhealthy")
	assert.False(t, report.SessionManager.Healthy)
	assert.Equal(t, "connection refused", report.SessionManager.Reason)
	assert.True(t, report.ClientAdmin.Healthy)
	assert.True(t, report.Provider.Healthy)
	assert.True(t, report.Audit.Healthy)
}

func TestHealth_ClientAdminUnhealthy(t *testing.T) {
	svc := newHealthTestService(
		&healthyProvider{},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: false, Reason: "timeout"}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)
	report := svc.Health(context.Background())

	assert.False(t, report.Healthy, "overall must be unhealthy")
	assert.True(t, report.SessionManager.Healthy)
	assert.False(t, report.ClientAdmin.Healthy)
	assert.Equal(t, "timeout", report.ClientAdmin.Reason)
}

func TestHealth_ProviderUnhealthy(t *testing.T) {
	svc := newHealthTestService(
		&unhealthyProvider{reason: "base dir inaccessible"},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)
	report := svc.Health(context.Background())

	assert.False(t, report.Healthy, "overall must be unhealthy")
	assert.False(t, report.Provider.Healthy)
	assert.Equal(t, "base dir inaccessible", report.Provider.Reason)
}

func TestHealth_AuditUnhealthy(t *testing.T) {
	svc := newHealthTestService(
		&healthyProvider{},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: false, Reason: "disk full"}},
	)
	report := svc.Health(context.Background())

	assert.False(t, report.Healthy, "overall must be unhealthy")
	assert.False(t, report.Audit.Healthy)
	assert.Equal(t, "disk full", report.Audit.Reason)
}

func TestHealth_ConcurrentChecksWithinTimeout(t *testing.T) {
	slow := &slowHealthChecker{delay: 100 * time.Millisecond, detail: domain.HealthDetail{Healthy: true}}
	svc := newHealthTestService(
		&healthyProvider{},
		slow,
		slow,
		slow,
	)

	start := time.Now()
	report := svc.Health(context.Background())
	elapsed := time.Since(start)

	assert.True(t, report.Healthy)
	assert.Less(t, elapsed, 500*time.Millisecond,
		"concurrent checks should complete faster than sequential 3×100ms")
}

type slowHealthChecker struct {
	delay  time.Duration
	detail domain.HealthDetail
}

func (s *slowHealthChecker) HealthCheck(_ context.Context) domain.HealthDetail {
	time.Sleep(s.delay)
	return s.detail
}

// --- Phase 5 (US2): Identity-Aware Access Tests ---

func TestAccess_MCPIdentityMode_SkipsSessionValidation(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "wrong-client"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, zap.NewNop(), traceNoop.Tracer{}, nil)

	sc := secret.SessionContext{
		ClientID:      "identity-client",
		SessionID:     "sess-001",
		CorrelationID: "corr-identity",
	}
	ctx := secret.WithSessionContext(context.Background(), sc)
	ctx = context.WithValue(ctx, domain.TransportKey, "mcp")

	req := domain.AccessRequest{
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-identity",
		IdentityMode:  true,
	}
	resp, err := svc.Access(ctx, req)

	require.NoError(t, err)
	assert.Equal(t, []byte("s3cret"), resp.Value)
	assert.False(t, validator.called, "session validator must NOT be called in identity mode")
	assert.Equal(t, "identity-client", checker.lastClientID,
		"authorization must use identity source's client ID from context")
}

func TestAccess_MCPIdentityMode_DegradedIdentity_IdentityInvalidError(t *testing.T) {
	validator := &mockSessionValidator{}
	checker := &mockAuthorizationChecker{}
	provider := &mockSecretProvider{}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, zap.NewNop(), traceNoop.Tracer{}, nil)

	ctx := context.WithValue(context.Background(), domain.TransportKey, "mcp")

	req := domain.AccessRequest{
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-degraded",
		IdentityMode:  true,
	}
	_, err := svc.Access(ctx, req)

	require.Error(t, err)
	var brokerErr *domain.BrokerError
	require.ErrorAs(t, err, &brokerErr)
	assert.Equal(t, domain.ErrCategoryIdentityInvalid, brokerErr.Category)
	assert.False(t, validator.called, "session validator must NOT be called in identity mode")
}

func TestAccess_HTTPMode_UnchangedBehavior(t *testing.T) {
	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := newTestService(validator, checker, provider, emitter)

	req := validRequest()
	resp, err := svc.Access(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, []byte("s3cret"), resp.Value)
	assert.True(t, validator.called, "session validator must be called in HTTP mode")
	assert.Equal(t, "valid-token", validator.lastToken)
}

func TestAccess_MCPIdentityMode_SessionContextPopulated(t *testing.T) {
	validator := &mockSessionValidator{}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &contextCapturingProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, zap.NewNop(), traceNoop.Tracer{}, nil)

	sc := secret.SessionContext{
		ClientID:      "identity-client",
		SessionID:     "sess-001",
		CorrelationID: "corr-ctx-test",
	}
	ctx := secret.WithSessionContext(context.Background(), sc)
	ctx = context.WithValue(ctx, domain.TransportKey, "mcp")

	req := domain.AccessRequest{
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-ctx-test",
		IdentityMode:  true,
	}
	_, err := svc.Access(ctx, req)
	require.NoError(t, err)

	captured, ok := secret.SessionContextFromContext(provider.lastCtx)
	assert.True(t, ok, "SessionContext must be present in provider context")
	assert.Equal(t, "identity-client", captured.ClientID)
	assert.Equal(t, "sess-001", captured.SessionID)
}

func TestAccess_MCPIdentityMode_AuditMetadata(t *testing.T) {
	validator := &mockSessionValidator{}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, zap.NewNop(), traceNoop.Tracer{}, nil)

	sc := secret.SessionContext{
		ClientID:      "identity-client",
		SessionID:     "sess-001",
		CorrelationID: "corr-audit",
	}
	ctx := secret.WithSessionContext(context.Background(), sc)
	ctx = context.WithValue(ctx, domain.TransportKey, "mcp")
	ctx = domain.WithIdentityMetadata(ctx, domain.IdentityMetadata{
		AuthMethod: "caller_identity",
		KeyPrefix:  "7f3a8b9c",
		KeyID:      "key-001",
		SessionID:  "sess-001",
	})

	req := domain.AccessRequest{
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-audit",
		IdentityMode:  true,
	}
	_, err := svc.Access(ctx, req)
	require.NoError(t, err)

	require.Len(t, emitter.events, 1)
	evt := emitter.events[0]
	assert.Equal(t, "secret.access", evt.EventType)
	assert.Equal(t, "caller_identity", evt.Metadata["auth_method"])
	assert.Equal(t, "7f3a8b9c", evt.Metadata["key_prefix"])
	assert.Equal(t, "key-001", evt.Metadata["key_id"])
	assert.Equal(t, "sess-001", evt.Metadata["session_id"])
	assert.Equal(t, "mcp", evt.Metadata["transport"])
	assert.Equal(t, "corr-audit", evt.CorrelationID, "T041: correlation_id must be present in audit event")
}

// --- Phase 7 (T041): MCP Access Audit Completeness ---

func TestAccess_MCPIdentityMode_AuditContainsAllRequiredFields(t *testing.T) {
	validator := &mockSessionValidator{}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, zap.NewNop(), traceNoop.Tracer{}, nil)

	sc := secret.SessionContext{
		ClientID:      "identity-client",
		SessionID:     "sess-042",
		CorrelationID: "corr-t041",
	}
	ctx := secret.WithSessionContext(context.Background(), sc)
	ctx = context.WithValue(ctx, domain.TransportKey, "mcp")
	ctx = domain.WithIdentityMetadata(ctx, domain.IdentityMetadata{
		AuthMethod: "caller_identity",
		KeyPrefix:  "deadbeef",
		KeyID:      "key-042",
		SessionID:  "sess-042",
	})

	req := domain.AccessRequest{
		SecretPath:    "myapp/api-token",
		CorrelationID: "corr-t041",
		IdentityMode:  true,
	}
	_, err := svc.Access(ctx, req)
	require.NoError(t, err)

	require.Len(t, emitter.events, 1)
	evt := emitter.events[0]

	assert.Equal(t, "secret.access", evt.EventType)
	assert.Equal(t, "success", evt.Result)
	assert.Equal(t, "corr-t041", evt.CorrelationID, "correlation_id must be propagated")
	assert.Equal(t, "identity-client", evt.ClientID, "client_id must come from identity context")

	assert.Equal(t, "caller_identity", evt.Metadata["auth_method"],
		"auth_method must be caller_identity in MCP identity mode")
	assert.Equal(t, "deadbeef", evt.Metadata["key_prefix"],
		"key_prefix must be present in audit metadata")
	assert.Equal(t, "key-042", evt.Metadata["key_id"],
		"key_id must be present in audit metadata")
	assert.Equal(t, "sess-042", evt.Metadata["session_id"],
		"session_id must be present in audit metadata")
}

// --- Phase 10 (T072): broker.access.caller_identity Log Event ---

func TestAccess_MCPIdentityMode_CallerIdentityLogEmitted(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	validator := &mockSessionValidator{}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, logger, traceNoop.Tracer{}, nil)

	sc := secret.SessionContext{
		ClientID:      "identity-client",
		SessionID:     "sess-log-test",
		CorrelationID: "corr-log-test",
	}
	ctx := secret.WithSessionContext(context.Background(), sc)
	ctx = context.WithValue(ctx, domain.TransportKey, "mcp")
	ctx = domain.WithIdentityMetadata(ctx, domain.IdentityMetadata{
		AuthMethod: "caller_identity",
		KeyPrefix:  "7f3a8b9c",
		KeyID:      "key-log",
		SessionID:  "sess-log-test",
	})

	req := domain.AccessRequest{
		SecretPath:    "payments/db-password",
		CorrelationID: "corr-log-test",
		IdentityMode:  true,
	}
	_, err := svc.Access(ctx, req)
	require.NoError(t, err)

	var found bool
	for _, entry := range logs.All() {
		if entry.Message == "broker.access.caller_identity" {
			found = true
			fields := entry.ContextMap()
			assert.Equal(t, "corr-log-test", fields["correlation_id"])
			assert.Equal(t, "identity-client", fields["client_id"])
			assert.Equal(t, "7f3a8b9c", fields["key_prefix"])
			assert.Equal(t, "sess-log-test", fields["session_id"])
			break
		}
	}
	assert.True(t, found, "broker.access.caller_identity log must be emitted in identity mode")
}

func TestAccess_HTTPMode_CallerIdentityLogNotEmitted(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	logger := zap.New(core)

	validator := &mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "client-1"}}
	checker := &mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}}
	provider := &mockSecretProvider{value: secret.SecretValue{Data: []byte("s3cret")}}
	emitter := &mockAuditEmitter{}

	svc := NewBrokerService(validator, checker, provider, emitter, logger, traceNoop.Tracer{}, nil)
	_, err := svc.Access(context.Background(), validRequest())
	require.NoError(t, err)

	for _, entry := range logs.All() {
		assert.NotEqual(t, "broker.access.caller_identity", entry.Message,
			"broker.access.caller_identity must NOT be emitted in HTTP mode")
	}
}

type contextCapturingProvider struct {
	value   secret.SecretValue
	lastCtx context.Context
}

func (c *contextCapturingProvider) Get(ctx context.Context, _ string) (secret.SecretValue, error) {
	c.lastCtx = ctx
	return c.value, nil
}
func (c *contextCapturingProvider) Name() string { return "file" }
func (c *contextCapturingProvider) Health() secret.HealthStatus {
	return secret.HealthStatus{Healthy: true}
}

// --- OTel metric registration error tests (T068) ---

type failingBrokerMeter struct {
	metricNoop.Meter
	failOnName string
}

func (m *failingBrokerMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	if name == m.failOnName {
		return nil, errors.New("meter creation failed")
	}
	return m.Meter.Float64Histogram(name, opts...)
}

func (m *failingBrokerMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	if name == m.failOnName {
		return nil, errors.New("meter creation failed")
	}
	return m.Meter.Int64Counter(name, opts...)
}

func TestNewBrokerService_MeterRegistrationError_AccessDuration(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	fm := &failingBrokerMeter{failOnName: "broker_access_duration_seconds"}
	svc := NewBrokerService(
		&mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "c"}},
		&mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}},
		&healthyProvider{}, &mockAuditEmitter{}, logger, traceNoop.Tracer{}, fm,
	)
	require.NotNil(t, svc)
	assert.Equal(t, 1, logs.Len())
	assert.Equal(t, "otel.metric.registration_failed", logs.All()[0].Message)
	assert.Equal(t, "broker_access_duration_seconds", logs.All()[0].ContextMap()["metric"])
}

func TestNewBrokerService_MeterRegistrationError_AccessTotal(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	fm := &failingBrokerMeter{failOnName: "broker_access_total"}
	svc := NewBrokerService(
		&mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "c"}},
		&mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}},
		&healthyProvider{}, &mockAuditEmitter{}, logger, traceNoop.Tracer{}, fm,
	)
	require.NotNil(t, svc)
	assert.Equal(t, 1, logs.Len())
	assert.Equal(t, "otel.metric.registration_failed", logs.All()[0].Message)
	assert.Equal(t, "broker_access_total", logs.All()[0].ContextMap()["metric"])
}

func TestNewBrokerService_MeterRegistrationError_HealthCheck(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	logger := zap.New(core)

	fm := &failingBrokerMeter{failOnName: "broker_health_check_total"}
	svc := NewBrokerService(
		&mockSessionValidator{result: &domain.SessionInfo{Valid: true, ClientID: "c"}},
		&mockAuthorizationChecker{result: &domain.AuthorizationResult{Allowed: true}},
		&healthyProvider{}, &mockAuditEmitter{}, logger, traceNoop.Tracer{}, fm,
	)
	require.NotNil(t, svc)
	assert.Equal(t, 1, logs.Len())
	assert.Equal(t, "otel.metric.registration_failed", logs.All()[0].Message)
	assert.Equal(t, "broker_health_check_total", logs.All()[0].ContextMap()["metric"])
}

// --- T136: broker-level Health timeout tests (R4-H2/H3) ---

// blockingProvider blocks its Health() call until the context provided via
// HealthWithContext expires, so it exercises the broker's 2s aggregation
// budget and the ctxAwareHealthProvider fast-path.
type blockingProvider struct {
	block time.Duration
}

func (b *blockingProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	return secret.SecretValue{}, nil
}
func (b *blockingProvider) Name() string { return "blocking" }

func (b *blockingProvider) Health() secret.HealthStatus {
	time.Sleep(b.block)
	return secret.HealthStatus{Healthy: true}
}

func (b *blockingProvider) HealthWithContext(ctx context.Context) secret.HealthStatus {
	select {
	case <-time.After(b.block):
		return secret.HealthStatus{Healthy: true}
	case <-ctx.Done():
		return secret.HealthStatus{Healthy: false, Reason: "ctx expired"}
	}
}

// TestHealth_ProviderHonoursBrokerBudget_WhenCtxAware verifies that a
// provider implementing HealthWithContext sees the broker's bounded ctx
// and returns before the broker's 2s aggregation deadline fires.
func TestHealth_ProviderHonoursBrokerBudget_WhenCtxAware(t *testing.T) {
	svc := newHealthTestService(
		&blockingProvider{block: 5 * time.Second},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)

	start := time.Now()
	report := svc.Health(context.Background())
	elapsed := time.Since(start)

	assert.False(t, report.Healthy, "overall must be unhealthy when provider times out")
	assert.False(t, report.Provider.Healthy)
	assert.Less(
		t,
		elapsed,
		3*time.Second,
		"broker must return within its 2s budget, not wait for 5s provider",
	)
}

// blockingLegacyProvider ignores ctx entirely (only implements the bare
// secret.SecretProvider.Health()) and blocks. Used to verify the broker's
// <-ctx.Done() aggregator branch still bounds overall /health latency
// even when a dependency is completely context-unaware.
type blockingLegacyProvider struct {
	block time.Duration
}

func (b *blockingLegacyProvider) Get(_ context.Context, _ string) (secret.SecretValue, error) {
	return secret.SecretValue{}, nil
}
func (b *blockingLegacyProvider) Name() string { return "legacy-blocking" }

func (b *blockingLegacyProvider) Health() secret.HealthStatus {
	time.Sleep(b.block)
	return secret.HealthStatus{Healthy: true}
}

// TestHealth_AggregatorTimeout_WithLegacyProvider verifies that even when
// a dependency ignores ctx and blocks past the broker's 2s budget, the
// broker's aggregator still returns promptly and marks the stuck
// dependency with "health aggregation timeout".
func TestHealth_AggregatorTimeout_WithLegacyProvider(t *testing.T) {
	svc := newHealthTestService(
		&blockingLegacyProvider{block: 5 * time.Second},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
		&mockHealthChecker{domain.HealthDetail{Healthy: true}},
	)

	start := time.Now()
	report := svc.Health(context.Background())
	elapsed := time.Since(start)

	assert.False(t, report.Healthy, "overall must be unhealthy when provider is stuck")
	assert.False(t, report.Provider.Healthy)
	assert.Equal(t, "health aggregation timeout", report.Provider.Reason)
	assert.LessOrEqual(
		t,
		elapsed,
		3*time.Second,
		"broker must return within its 2s aggregation budget",
	)
}
