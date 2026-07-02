package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

func rotatorTestConfig(ttl time.Duration) Config {
	return Config{
		RevalidationInterval: time.Hour,
		SessionTTL:           ttl,
		RotationThreshold:    0.8,
	}
}

func TestSessionRotator_RotatesAtThreshold(t *testing.T) {
	sessionCounter := int32(0)
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, clientID, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			n := atomic.AddInt32(&sessionCounter, 1)
			return &SessionResult{
				SessionID: fmt.Sprintf("sess-%04d", n),
				Token:     "token",
				ExpiresAt: time.Now().Add(200 * time.Millisecond),
				ClientID:  clientID,
			}, nil
		},
	}

	cfg := rotatorTestConfig(200 * time.Millisecond)

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		&SessionResult{
			SessionID: "sess-0000",
			Token:     "token",
			ExpiresAt: time.Now().Add(200 * time.Millisecond),
			ClientID:  validResolveResult().ClientID,
		},
		cfg,
		zaptest.NewLogger(t),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	// 80% of 200ms = 160ms; wait enough for at least one rotation
	time.Sleep(350 * time.Millisecond)

	sess, err := rotator.currentSession()
	require.NoError(t, err)
	assert.NotEqual(t, "sess-0000", sess.SessionID, "session should have rotated")

	rotator.stop()
}

func TestSessionRotator_RotationFailure_ContinuesWithCurrentSession(t *testing.T) {
	createCount := int32(0)
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			n := atomic.AddInt32(&createCount, 1)
			if n > 0 {
				return nil, errors.New("session-manager unavailable")
			}
			return validSessionResult(), nil
		},
	}

	initialSession := &SessionResult{
		SessionID: "sess-initial",
		Token:     "token",
		ExpiresAt: time.Now().Add(1 * time.Second),
		ClientID:  validResolveResult().ClientID,
	}

	cfg := Config{
		RevalidationInterval: time.Hour,
		SessionTTL:           100 * time.Millisecond,
		RotationThreshold:    0.08,
	}

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		initialSession,
		cfg,
		zaptest.NewLogger(t),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	// Rotation fires at ~80ms (1s * 0.08), fails, but session valid until 1s
	time.Sleep(200 * time.Millisecond)

	sess, err := rotator.currentSession()
	require.NoError(t, err)
	assert.Equal(t, "sess-initial", sess.SessionID, "should keep original session on rotation failure")

	rotator.stop()
}

func TestSessionRotator_RotationFailure_SessionExpiry_DegradedState(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return nil, errors.New("session-manager unavailable")
		},
	}

	initialSession := &SessionResult{
		SessionID: "sess-expiring",
		Token:     "token",
		ExpiresAt: time.Now().Add(150 * time.Millisecond),
		ClientID:  validResolveResult().ClientID,
	}

	cfg := rotatorTestConfig(150 * time.Millisecond)

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		initialSession,
		cfg,
		zaptest.NewLogger(t),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	// Wait for session to expire (150ms) plus some buffer
	time.Sleep(300 * time.Millisecond)

	_, err := rotator.currentSession()
	require.Error(t, err, "should be degraded after session expiry with rotation failures")

	rotator.stop()
}

func TestSessionRotator_ConcurrentCurrentSession(t *testing.T) {
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, clientID, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			return &SessionResult{
				SessionID: "sess-concurrent",
				Token:     "token",
				ExpiresAt: time.Now().Add(5 * time.Minute),
				ClientID:  clientID,
			}, nil
		},
	}

	initialSession := &SessionResult{
		SessionID: "sess-0000",
		Token:     "token",
		ExpiresAt: time.Now().Add(100 * time.Millisecond),
		ClientID:  validResolveResult().ClientID,
	}

	cfg := rotatorTestConfig(100 * time.Millisecond)

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		initialSession,
		cfg,
		zap.NewNop(),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sess, err := rotator.currentSession()
			if err == nil {
				assert.NotEmpty(t, sess.SessionID)
			}
		}()
	}
	wg.Wait()

	rotator.stop()
}

// --- Phase 11 (T088): Panic Recovery in Rotation Loop ---

func TestSessionRotator_RotationPanic_CaughtAndDegraded(t *testing.T) {
	createCount := int32(0)
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, _, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			n := atomic.AddInt32(&createCount, 1)
			if n > 0 {
				panic("simulated panic in rotation")
			}
			return validSessionResult(), nil
		},
	}

	initialSession := &SessionResult{
		SessionID: "sess-initial",
		Token:     "token",
		ExpiresAt: time.Now().Add(100 * time.Millisecond),
		ClientID:  validResolveResult().ClientID,
	}

	cfg := rotatorTestConfig(100 * time.Millisecond)

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		initialSession,
		cfg,
		zaptest.NewLogger(t),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	time.Sleep(200 * time.Millisecond)

	rotator.stop()

	_, err := rotator.currentSession()
	require.Error(t, err, "should be degraded after panic in rotation loop")
}

func TestSessionRotator_CloseStopsGoroutine(t *testing.T) {
	createCount := int32(0)
	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, clientID, _ string, _ time.Duration, _ string) (*SessionResult, error) {
			atomic.AddInt32(&createCount, 1)
			return &SessionResult{
				SessionID: "sess-close-test",
				Token:     "token",
				ExpiresAt: time.Now().Add(5 * time.Minute),
				ClientID:  clientID,
			}, nil
		},
	}

	initialSession := &SessionResult{
		SessionID: "sess-0000",
		Token:     "token",
		ExpiresAt: time.Now().Add(100 * time.Millisecond),
		ClientID:  validResolveResult().ClientID,
	}

	cfg := rotatorTestConfig(100 * time.Millisecond)

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		initialSession,
		cfg,
		zap.NewNop(),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rotator.start(ctx)

	rotator.stop()

	countAfterStop := atomic.LoadInt32(&createCount)
	time.Sleep(200 * time.Millisecond)
	assert.Equal(t, countAfterStop, atomic.LoadInt32(&createCount),
		"no more session creates after stop")
}

func TestSessionRotator_Rotate_PassesOutgoingSessionID(t *testing.T) {
	var (
		mu              sync.Mutex
		rotatesFromIDs  []string
		sessionCounter  int32
	)
	initialSessionID := "sess-0000"

	mock := &mockSessionClient{
		resolveFunc: func(_ context.Context, _ string) (*ResolvedKeyResult, error) {
			return validResolveResult(), nil
		},
		createFunc: func(_ context.Context, clientID, _ string, _ time.Duration, rotatesFromSessionID string) (*SessionResult, error) {
			mu.Lock()
			rotatesFromIDs = append(rotatesFromIDs, rotatesFromSessionID)
			mu.Unlock()

			n := atomic.AddInt32(&sessionCounter, 1)
			return &SessionResult{
				SessionID: fmt.Sprintf("sess-%04d", n),
				Token:     "token",
				ExpiresAt: time.Now().Add(5 * time.Minute),
				ClientID:  clientID,
			}, nil
		},
	}

	rotator := newSessionRotator(
		mock,
		validResolveResult().ClientID,
		"cred-secret",
		&SessionResult{
			SessionID: initialSessionID,
			Token:     "token",
			ExpiresAt: time.Now().Add(5 * time.Minute),
			ClientID:  validResolveResult().ClientID,
		},
		rotatorTestConfig(5*time.Minute),
		zaptest.NewLogger(t),
		noop.Tracer{},
		metricNoop.Meter{},
	)

	ctx := context.Background()

	rotator.rotate(ctx)
	mu.Lock()
	require.Len(t, rotatesFromIDs, 1)
	assert.Equal(t, initialSessionID, rotatesFromIDs[0],
		"first rotation must pass the outgoing session id")
	mu.Unlock()

	sess, err := rotator.currentSession()
	require.NoError(t, err)
	secondOutgoingID := sess.SessionID

	rotator.rotate(ctx)
	mu.Lock()
	require.Len(t, rotatesFromIDs, 2)
	assert.Equal(t, secondOutgoingID, rotatesFromIDs[1],
		"subsequent rotation must pass the then-current outgoing session id")
	mu.Unlock()
}
