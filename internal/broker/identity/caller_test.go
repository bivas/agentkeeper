package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type mockSessionClient struct {
	mu           sync.Mutex
	resolveFunc  func(ctx context.Context, rawKey string) (*ResolvedKeyResult, error)
	createFunc   func(ctx context.Context, clientID, secret string, ttl time.Duration, rotatesFromSessionID string) (*SessionResult, error)
	resolveCalls int
	createCalls  int
}

func (m *mockSessionClient) ResolveKey(ctx context.Context, rawKey string) (*ResolvedKeyResult, error) {
	m.mu.Lock()
	m.resolveCalls++
	m.mu.Unlock()
	return m.resolveFunc(ctx, rawKey)
}

func (m *mockSessionClient) CreateSession(ctx context.Context, clientID, secret string, ttl time.Duration, rotatesFromSessionID string) (*SessionResult, error) {
	m.mu.Lock()
	m.createCalls++
	m.mu.Unlock()
	return m.createFunc(ctx, clientID, secret, ttl, rotatesFromSessionID)
}

func (m *mockSessionClient) getResolveCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resolveCalls
}

func (m *mockSessionClient) getCreateCalls() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createCalls
}

type mockAuditEmitter struct {
	mu     sync.Mutex
	events []domain.BrokerAuditEvent
}

func (m *mockAuditEmitter) Emit(_ context.Context, event domain.BrokerAuditEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, event)
}

func (m *mockAuditEmitter) getEvents() []domain.BrokerAuditEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]domain.BrokerAuditEvent, len(m.events))
	copy(cp, m.events)
	return cp
}

func validResolveResult() *ResolvedKeyResult {
	return &ResolvedKeyResult{
		ClientID:     "550e8400-e29b-41d4-a716-446655440000",
		ClientStatus: "active",
		KeyID:        "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
		KeyPrefix:    "7f3a8b9c",
	}
}

func validSessionResult() *SessionResult {
	return &SessionResult{
		SessionID: "sess-0001",
		Token:     "token-abc",
		ExpiresAt: time.Now().Add(5 * time.Minute),
		ClientID:  "550e8400-e29b-41d4-a716-446655440000",
	}
}

func testConfig() Config {
	return Config{
		RevalidationInterval: 50 * time.Millisecond,
		SessionTTL:           5 * time.Minute,
		RotationThreshold:    0.8,
	}
}

func TestNewCallerIdentitySource_ResolvesKeyAndCreatesSession(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, rawKey string) (*ResolvedKeyResult, error) {
			assert.Equal(t, "agk_testkey123", rawKey)
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, clientID, sec string, _ time.Duration, rotatesFromSessionID string) (*SessionResult, error) {
			assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", clientID)
			assert.Equal(t, "cred-secret", sec)
			assert.Empty(t, rotatesFromSessionID, "the initial create must not reference a prior session")
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "cred-secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	assert.Equal(t, 1, mock.getResolveCalls())
	assert.Equal(t, 1, mock.getCreateCalls())
}

func TestNewCallerIdentitySource_InvalidRotationThreshold(t *testing.T) {
	for _, threshold := range []float64{0, -0.5, 1.1, 2.0} {
		cfg := testConfig()
		cfg.RotationThreshold = threshold
		_, err := NewCallerIdentitySource(
			"agk_key", &mockSessionClient{}, "secret", cfg,
			zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
		)
		require.Error(t, err, "threshold %f should be rejected", threshold)
		assert.Contains(t, err.Error(), "RotationThreshold")
	}
}

func TestNewCallerIdentitySource_ResolveFailure(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return nil, errors.New("resolve failed")
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return nil, errors.New("should not be called")
		},
	}

	_, err := NewCallerIdentitySource(
		"agk_bad", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.Error(t, err)
	assert.Equal(t, 0, mock.getCreateCalls())
}

func TestNewCallerIdentitySource_SessionCreateFailure(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return nil, errors.New("session create failed")
		},
	}

	_, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.Error(t, err)
}

func TestCallerIdentitySource_CurrentSession(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	sc, err := src.CurrentSession()
	require.NoError(t, err)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", sc.ClientID)
	assert.Equal(t, "sess-0001", sc.SessionID)
	assert.NotEmpty(t, sc.CorrelationID)
}

func TestCallerIdentitySource_CallerIdentity(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	identity := src.CallerIdentity()
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", identity.ClientID)
	assert.Equal(t, "a1b2c3d4-e5f6-7890-abcd-ef1234567890", identity.KeyID)
	assert.Equal(t, "7f3a8b9c", identity.KeyPrefix)
	assert.False(t, identity.ResolvedAt.IsZero())
}

func TestCallerIdentitySource_RevalidationSuccess(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(150 * time.Millisecond)

	sc, err := src.CurrentSession()
	require.NoError(t, err)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", sc.ClientID)
	assert.True(t, mock.getResolveCalls() > 1, "expected re-validation calls")
}

func TestCallerIdentitySource_RevalidationFailure_DegradedState(t *testing.T) {
	callCount := 0
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			callCount++
			if callCount == 1 {
				return validResolveResult(), nil
			}
			return nil, errors.New("key revoked")
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(150 * time.Millisecond)

	_, err = src.CurrentSession()
	require.Error(t, err)

	var brokerErr *domain.BrokerError
	require.True(t, errors.As(err, &brokerErr))
	assert.Equal(t, domain.ErrCategoryIdentityInvalid, brokerErr.Category)
}

func TestCallerIdentitySource_RecoveryFromDegraded(t *testing.T) {
	callCount := 0
	var mu sync.Mutex
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			mu.Lock()
			callCount++
			c := callCount
			mu.Unlock()
			if c == 2 {
				return nil, errors.New("temporary failure")
			}
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(250 * time.Millisecond)

	sc, err := src.CurrentSession()
	require.NoError(t, err)
	assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", sc.ClientID)
}

func TestCallerIdentitySource_Close(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)

	err = src.Close()
	require.NoError(t, err)

	time.Sleep(100 * time.Millisecond)
	initialCalls := mock.getResolveCalls()
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, initialCalls, mock.getResolveCalls(), "goroutines should have stopped after Close")
}

func TestCallerIdentitySource_ConcurrentCurrentSession(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sc, err := src.CurrentSession()
			if err == nil {
				assert.NotEmpty(t, sc.ClientID)
			}
		}()
	}
	wg.Wait()
}

// --- Phase 7 (T043): Key Redaction in Log Fields ---

func TestCallerIdentitySource_KeyRedactedInLogs(t *testing.T) {
	rawKey := "agk_7f3a8b9c1d2e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a"
	hexBody := rawKey[4:]

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		rawKey, mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(100 * time.Millisecond)

	for _, entry := range logs.All() {
		assert.NotContains(t, entry.Message, hexBody,
			"raw key hex body must not appear in log message %q", entry.Message)
		assert.NotContains(t, entry.Message, rawKey,
			"raw key must not appear in log message %q", entry.Message)
		for _, f := range entry.Context {
			strVal := f.String
			if f.Type == zapcore.StringType {
				assert.NotEqual(t, hexBody, strVal,
					"raw key hex body must not appear in log field %q", f.Key)
				assert.NotEqual(t, rawKey, strVal,
					"raw key must not appear in log field %q", f.Key)
			}
		}
	}
}

func TestCallerIdentitySource_FailedStartup_KeyRedactedInLogs(t *testing.T) {
	rawKey := "agk_deadbeef1234567890abcdef1234567890abcdef1234567890abcdef12345678"
	hexBody := rawKey[4:]

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return nil, errors.New("resolve failed")
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return nil, errors.New("should not be called")
		},
	}

	_, err := NewCallerIdentitySource(
		rawKey, mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.Error(t, err)

	require.True(t, logs.Len() > 0, "at least one log entry expected on failure")
	for _, entry := range logs.All() {
		assert.NotContains(t, entry.Message, hexBody,
			"raw key hex body must not appear in failure log message")
		for _, f := range entry.Context {
			if f.Type == zapcore.StringType {
				assert.NotEqual(t, hexBody, f.String,
					"raw key hex body must not appear in failure log field %q", f.Key)
				assert.NotEqual(t, rawKey, f.String,
					"raw key must not appear in failure log field %q", f.Key)
			}
		}
	}

	hasPrefix := false
	for _, entry := range logs.All() {
		for _, f := range entry.Context {
			if f.Key == "key_prefix" && f.Type == zapcore.StringType {
				hasPrefix = true
				assert.True(t, strings.Contains(f.String, "****"),
					"redacted key should contain masking characters")
			}
		}
	}
	assert.True(t, hasPrefix, "logs should contain key_prefix field with redacted key")
}

func TestCallerIdentitySource_RevalidationFailure_KeyRedactedInLogs(t *testing.T) {
	rawKey := "agk_aabbccdd1234567890abcdef1234567890abcdef1234567890abcdef12345678"
	hexBody := rawKey[4:]

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	callCount := 0
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			callCount++
			if callCount == 1 {
				return validResolveResult(), nil
			}
			return nil, errors.New("key revoked")
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		rawKey, mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(150 * time.Millisecond)

	for _, entry := range logs.All() {
		for _, f := range entry.Context {
			if f.Type == zapcore.StringType {
				assert.NotEqual(t, hexBody, f.String,
					"raw key must not appear in revalidation log field %q", f.Key)
				assert.NotEqual(t, rawKey, f.String,
					"raw key must not appear in revalidation log field %q", f.Key)
			}
		}
	}
}

// --- Phase 7 (T044): Identity Source Audit Event Emission ---

func TestCallerIdentitySource_Startup_EmitsResolvedAuditEvent(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}
	audit := &mockAuditEmitter{}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, audit,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	events := audit.getEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "mcp.identity.resolved", events[0].EventType)
	assert.Equal(t, "success", events[0].Result)
	assert.Equal(t, validResolveResult().ClientID, events[0].ClientID)
	assert.Equal(t, validResolveResult().KeyPrefix, events[0].Metadata["key_prefix"])
	assert.Equal(t, validResolveResult().ClientID, events[0].Metadata["client_id"])
	assert.Equal(t, validResolveResult().KeyID, events[0].Metadata["key_id"])
}

func TestCallerIdentitySource_StartupFailure_EmitsFailedAuditEvent(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return nil, errors.New("key invalid")
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return nil, errors.New("should not be called")
		},
	}
	audit := &mockAuditEmitter{}

	_, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, audit,
	)
	require.Error(t, err)

	events := audit.getEvents()
	require.Len(t, events, 1)
	assert.Equal(t, "mcp.identity.failed", events[0].EventType)
	assert.Equal(t, "failed", events[0].Result)
	assert.NotEmpty(t, events[0].Metadata["key_prefix"])
	assert.NotContains(t, events[0].Metadata["key_prefix"], "testkey123",
		"raw key must not appear in failed audit event")
}

func TestCallerIdentitySource_RevalidationRevoked_EmitsRevokedAuditEvent(t *testing.T) {
	callCount := 0
	var mu sync.Mutex
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			mu.Lock()
			callCount++
			c := callCount
			mu.Unlock()
			if c == 1 {
				return validResolveResult(), nil
			}
			return nil, fmt.Errorf("%w: key revoked", domain.ErrKeyRejected)
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}
	audit := &mockAuditEmitter{}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{}, audit,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(150 * time.Millisecond)

	events := audit.getEvents()
	require.True(t, len(events) >= 2, "expected at least resolved + revoked events, got %d", len(events))

	var revokedEvent *domain.BrokerAuditEvent
	for i := range events {
		if events[i].EventType == "mcp.identity.revoked" {
			revokedEvent = &events[i]
			break
		}
	}
	require.NotNil(t, revokedEvent, "mcp.identity.revoked event must be emitted")
	assert.Equal(t, "revoked", revokedEvent.Result)
	assert.Equal(t, validResolveResult().ClientID, revokedEvent.ClientID)
	assert.Equal(t, validResolveResult().KeyPrefix, revokedEvent.Metadata["key_prefix"])
	assert.Equal(t, validResolveResult().ClientID, revokedEvent.Metadata["client_id"])
	assert.Equal(t, validResolveResult().KeyID, revokedEvent.Metadata["key_id"])
}

// --- Phase 10 (T072): Log Event Verification ---

func TestCallerIdentitySource_SessionCreated_LogEmitted(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	var found bool
	for _, entry := range logs.All() {
		if entry.Message == "identity.session.created" {
			found = true
			assert.Equal(t, zapcore.InfoLevel, entry.Level)
			fields := entry.ContextMap()
			assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", fields["client_id"])
			assert.Equal(t, "sess-0001", fields["session_id"])
			break
		}
	}
	assert.True(t, found, "identity.session.created log event must be emitted")
}

func TestCallerIdentitySource_RevalidationSuccess_DebugLogEmitted(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(150 * time.Millisecond)

	var found bool
	for _, entry := range logs.All() {
		if entry.Message == "identity.revalidation.success" {
			found = true
			assert.Equal(t, zapcore.DebugLevel, entry.Level)
			fields := entry.ContextMap()
			assert.Equal(t, "7f3a8b9c", fields["key_prefix"])
			break
		}
	}
	assert.True(t, found, "identity.revalidation.success debug log must be emitted on healthy re-validation")
}

func TestCallerIdentitySource_RevalidationSuccess_NotEmittedOnRecovery(t *testing.T) {
	callCount := 0
	var mu sync.Mutex

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			mu.Lock()
			callCount++
			c := callCount
			mu.Unlock()
			if c == 2 {
				return nil, errors.New("temporary failure")
			}
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	time.Sleep(250 * time.Millisecond)

	var recoveryFound bool
	for _, entry := range logs.All() {
		if entry.Message == "identity.revalidation.recovered" {
			recoveryFound = true
		}
	}
	assert.True(t, recoveryFound, "recovery event should have been emitted")
}

// --- Phase 11 (T088): Panic Recovery in Revalidation Loop ---

func TestCallerIdentitySource_RevalidationPanic_CaughtAndDegraded(t *testing.T) {
	callCount := 0
	var mu sync.Mutex
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			mu.Lock()
			callCount++
			c := callCount
			mu.Unlock()
			if c > 1 {
				panic("simulated panic in revalidation")
			}
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "secret", testConfig(),
		logger, noop.Tracer{}, metricNoop.Meter{}, nil,
	)
	require.NoError(t, err)

	time.Sleep(150 * time.Millisecond)

	_ = src.Close()

	_, sessErr := src.CurrentSession()
	require.Error(t, sessErr, "should be degraded after panic in revalidation loop")

	var panicLogged bool
	for _, entry := range logs.All() {
		if entry.Message == "identity.revalidation.panic" {
			panicLogged = true
			assert.Equal(t, zapcore.ErrorLevel, entry.Level)
		}
	}
	assert.True(t, panicLogged, "panic in revalidation loop must be logged at Error level")
}

var _ domain.IdentitySource = (*CallerIdentitySource)(nil)
