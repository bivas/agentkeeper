package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

type mockSessionClient struct {
	mu           sync.Mutex
	resolveFunc  func(ctx context.Context, rawKey string) (*ResolvedKeyResult, error)
	createFunc   func(ctx context.Context, clientID, secret string) (*SessionResult, error)
	resolveCalls int
	createCalls  int
}

func (m *mockSessionClient) ResolveKey(ctx context.Context, rawKey string) (*ResolvedKeyResult, error) {
	m.mu.Lock()
	m.resolveCalls++
	m.mu.Unlock()
	return m.resolveFunc(ctx, rawKey)
}

func (m *mockSessionClient) CreateSession(ctx context.Context, clientID, secret string) (*SessionResult, error) {
	m.mu.Lock()
	m.createCalls++
	m.mu.Unlock()
	return m.createFunc(ctx, clientID, secret)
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
		createFunc: func(_ context.Context, clientID, sec string) (*SessionResult, error) {
			assert.Equal(t, "550e8400-e29b-41d4-a716-446655440000", clientID)
			assert.Equal(t, "cred-secret", sec)
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_testkey123", mock, "cred-secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
	)
	require.NoError(t, err)
	defer func() { _ = src.Close() }()

	assert.Equal(t, 1, mock.getResolveCalls())
	assert.Equal(t, 1, mock.getCreateCalls())
}

func TestNewCallerIdentitySource_ResolveFailure(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return nil, errors.New("resolve failed")
		},
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return nil, errors.New("should not be called")
		},
	}

	_, err := NewCallerIdentitySource(
		"agk_bad", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
	)
	require.Error(t, err)
	assert.Equal(t, 0, mock.getCreateCalls())
}

func TestNewCallerIdentitySource_SessionCreateFailure(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return nil, errors.New("session create failed")
		},
	}

	_, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
	)
	require.Error(t, err)
}

func TestCallerIdentitySource_CurrentSession(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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
		createFunc: func(_ context.Context, _, _ string) (*SessionResult, error) {
			return validSessionResult(), nil
		},
	}

	src, err := NewCallerIdentitySource(
		"agk_key", mock, "secret", testConfig(),
		zap.NewNop(), noop.Tracer{}, metricNoop.Meter{},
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

var _ domain.IdentitySource = (*CallerIdentitySource)(nil)
