package openbao

// T089 / T094: the deterministic lifecycle behaviour (proactive renewal
// success, degraded-on-failure, recovery) is covered by the fake-watcher
// tests below. They drive RenewCh / DoneCh directly, eliminating the
// wall-clock time.Sleep the earlier generation of tests relied on. A handful
// of HTTP-backed tests remain but only to validate the production SDK seam.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// --- T041: Test helpers for TokenLifecycleManager ---

type fakeAuthMethod struct {
	mu      sync.Mutex
	calls   int
	results []fakeAuthResult
}

type fakeAuthResult struct {
	secret *api.Secret
	err    error
	// gate, when non-nil, blocks Login until the channel is closed. Allows
	// deterministic tests to observe the degraded state before recovery.
	gate <-chan struct{}
}

func (f *fakeAuthMethod) Login(ctx context.Context, _ *api.Client) (*api.Secret, error) {
	f.mu.Lock()
	idx := f.calls
	f.calls++
	var res fakeAuthResult
	if idx < len(f.results) {
		res = f.results[idx]
	} else {
		f.mu.Unlock()
		return nil, fmt.Errorf("fake: no result configured for call %d", idx)
	}
	f.mu.Unlock()

	if res.gate != nil {
		select {
		case <-res.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return res.secret, res.err
}

func (f *fakeAuthMethod) Name() string { return "fake" }

func (f *fakeAuthMethod) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type renewalServer struct {
	renewOK  atomic.Bool
	renewTTL atomic.Int32
	ts       *httptest.Server
}

func newRenewalServer(t *testing.T, ttl int) *renewalServer {
	t.Helper()
	srv := &renewalServer{}
	srv.renewOK.Store(true)
	srv.renewTTL.Store(int32(ttl))

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/token/renew-self", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !srv.renewOK.Load() {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"errors": []string{"permission denied"}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"auth": map[string]interface{}{
				"client_token":   "test-token",
				"policies":       []string{"default"},
				"renewable":      true,
				"lease_duration": int(srv.renewTTL.Load()),
			},
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	srv.ts = httptest.NewServer(mux)
	t.Cleanup(srv.ts.Close)
	return srv
}

func lifecycleClient(t *testing.T, addr string) *api.Client {
	t.Helper()
	cfg := api.DefaultConfig()
	cfg.Address = addr
	c, err := api.NewClient(cfg)
	require.NoError(t, err)
	c.SetToken("test-token")
	return c
}

func renewableAuthSecret(ttl int) *api.Secret {
	return &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   "test-token",
			Renewable:     true,
			LeaseDuration: ttl,
		},
	}
}

func nonRenewableAuthSecret() *api.Secret {
	return &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   "test-token",
			Renewable:     false,
			LeaseDuration: 0,
		},
	}
}

func repeatFailResults(n int, err error) []fakeAuthResult {
	results := make([]fakeAuthResult, n)
	for i := range results {
		results[i] = fakeAuthResult{err: err}
	}
	return results
}

// --- T041: TokenLifecycleManager unit tests ---

func TestTokenLifecycleManager_StartsHealthy(t *testing.T) {
	srv := newRenewalServer(t, 300)
	client := lifecycleClient(t, srv.ts.URL)

	mgr := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, renewableAuthSecret(300),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	defer func() { _ = mgr.Close() }()

	assert.False(t, mgr.IsDegraded())
}

func TestTokenLifecycleManager_NonRenewableToken(t *testing.T) {
	srv := newRenewalServer(t, 0)
	client := lifecycleClient(t, srv.ts.URL)

	mgr := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, nonRenewableAuthSecret(),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	defer func() { _ = mgr.Close() }()

	assert.False(t, mgr.IsDegraded())
}

// fakeWatcher drives the lifecycle loop via channels so tests can assert
// renewal/expiry transitions without wall-clock waits. Each iteration of
// run() pulls a fresh watcher from the factory, so the factory rotates
// through per-iteration watchers when supplied.
type fakeWatcher struct {
	renewCh chan *api.RenewOutput
	doneCh  chan error
	started atomic.Bool
	stopped atomic.Bool
}

func newFakeWatcher() *fakeWatcher {
	return &fakeWatcher{
		renewCh: make(chan *api.RenewOutput, 8),
		doneCh:  make(chan error, 1),
	}
}

func (f *fakeWatcher) Start()                           { f.started.Store(true) }
func (f *fakeWatcher) Stop()                            { f.stopped.Store(true) }
func (f *fakeWatcher) RenewCh() <-chan *api.RenewOutput { return f.renewCh }
func (f *fakeWatcher) DoneCh() <-chan error             { return f.doneCh }

// watcherFactory returns a function that hands out watchers in order, then
// blocks with a permanently-pending watcher so run() stays parked.
func watcherFactory(watchers ...*fakeWatcher) (func(*api.Secret) (lifetimeWatcher, error), *atomic.Int32) {
	var idx atomic.Int32
	return func(*api.Secret) (lifetimeWatcher, error) {
		i := int(idx.Add(1)) - 1
		if i < len(watchers) {
			return watchers[i], nil
		}
		return newFakeWatcher(), nil
	}, &idx
}

func TestTokenLifecycleManager_RenewalSucceeds_Deterministic(t *testing.T) {
	w := newFakeWatcher()
	factory, _ := watcherFactory(w)

	auth := &fakeAuthMethod{}
	mgr := newLifecycleManager(
		lifecycleClient(t, "http://127.0.0.1:0"), auth,
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	mgr.newWatcher = factory
	mgr.start(renewableAuthSecret(300))
	defer func() { _ = mgr.Close() }()

	w.renewCh <- &api.RenewOutput{Secret: renewableAuthSecret(300)}
	w.renewCh <- &api.RenewOutput{Secret: renewableAuthSecret(300)}

	assert.Eventually(t, func() bool { return w.started.Load() },
		time.Second, time.Millisecond, "watcher.Start must be invoked")
	assert.False(t, mgr.IsDegraded(), "healthy while renewals land on RenewCh")
	assert.Zero(t, auth.callCount(), "no re-auth while renewals succeed")
}

func TestTokenLifecycleManager_DegradedOnFailure_Deterministic(t *testing.T) {
	w := newFakeWatcher()
	factory, _ := watcherFactory(w)

	auth := &fakeAuthMethod{
		results: repeatFailResults(20, fmt.Errorf("re-auth unavailable")),
	}
	mgr := newLifecycleManager(
		lifecycleClient(t, "http://127.0.0.1:0"), auth,
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	mgr.newWatcher = factory
	mgr.initialBackoff = time.Millisecond
	mgr.maxBackoff = 5 * time.Millisecond
	mgr.start(renewableAuthSecret(300))
	defer func() { _ = mgr.Close() }()

	w.doneCh <- fmt.Errorf("simulated expiry")

	assert.Eventually(t, mgr.IsDegraded, time.Second, time.Millisecond,
		"should enter degraded state once expiry + re-auth failure both observed")
}

func TestTokenLifecycleManager_RecoveryAfterReauth_Deterministic(t *testing.T) {
	w1 := newFakeWatcher()
	w2 := newFakeWatcher()
	factory, _ := watcherFactory(w1, w2)

	recoveryGate := make(chan struct{})
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("re-auth temporarily unavailable")},
			{secret: renewableAuthSecret(300), gate: recoveryGate},
		},
	}
	mgr := newLifecycleManager(
		lifecycleClient(t, "http://127.0.0.1:0"), auth,
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	mgr.newWatcher = factory
	mgr.initialBackoff = time.Millisecond
	mgr.maxBackoff = 5 * time.Millisecond
	mgr.start(renewableAuthSecret(300))
	defer func() { _ = mgr.Close() }()

	w1.doneCh <- fmt.Errorf("simulated expiry")

	assert.Eventually(t, mgr.IsDegraded, time.Second, time.Millisecond,
		"degraded after first re-auth failure")

	close(recoveryGate)

	assert.Eventually(t, func() bool { return !mgr.IsDegraded() },
		time.Second, time.Millisecond,
		"recovered after second re-auth success")
}

// TestEffectiveReauthBounds_InvertedBoundsClamped exercises the R4-L2
// contract documented on WithReauthBackoff: when a caller specifies a
// maxBackoff smaller than the initial backoff, the effective bounds are
// clamped so maxBackoff == initial. The defaults branch and the zero
// branches are covered alongside so the helper's full decision table
// remains regression-safe.
func TestEffectiveReauthBounds_InvertedBoundsClamped(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		initial     time.Duration
		maxBackoff  time.Duration
		wantInitial time.Duration
		wantMax     time.Duration
	}{
		{
			name:        "inverted bounds clamps max up to initial",
			initial:     500 * time.Millisecond,
			maxBackoff:  50 * time.Millisecond,
			wantInitial: 500 * time.Millisecond,
			wantMax:     500 * time.Millisecond,
		},
		{
			name:        "equal bounds are preserved",
			initial:     200 * time.Millisecond,
			maxBackoff:  200 * time.Millisecond,
			wantInitial: 200 * time.Millisecond,
			wantMax:     200 * time.Millisecond,
		},
		{
			name:        "normal bounds are preserved",
			initial:     1 * time.Second,
			maxBackoff:  30 * time.Second,
			wantInitial: 1 * time.Second,
			wantMax:     30 * time.Second,
		},
		{
			name:        "zero values fall back to package defaults",
			initial:     0,
			maxBackoff:  0,
			wantInitial: reauthInitialBackoff,
			wantMax:     reauthMaxBackoff,
		},
		{
			name:        "negative values fall back to package defaults",
			initial:     -1,
			maxBackoff:  -1,
			wantInitial: reauthInitialBackoff,
			wantMax:     reauthMaxBackoff,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gotInitial, gotMax := effectiveReauthBounds(tc.initial, tc.maxBackoff)
			assert.Equal(t, tc.wantInitial, gotInitial, "initial")
			assert.Equal(t, tc.wantMax, gotMax, "maxBackoff")
			assert.GreaterOrEqual(t, gotMax, gotInitial,
				"maxBackoff must never be < initial after clamping")
		})
	}
}

// TestTokenLifecycleManager_RetryReauth_InvertedBoundsStaysClamped wires
// a lifecycle manager with an inverted (max < initial) backoff pair and
// asserts recovery still completes — i.e. the clamp keeps the backoff
// sequence well-defined and retryReauth neither wedges nor returns
// prematurely because of the pathological configuration.
func TestTokenLifecycleManager_RetryReauth_InvertedBoundsStaysClamped(t *testing.T) {
	w1 := newFakeWatcher()
	w2 := newFakeWatcher()
	factory, _ := watcherFactory(w1, w2)

	recoveryGate := make(chan struct{})
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("re-auth unavailable")},
			{err: fmt.Errorf("re-auth unavailable")},
			{secret: renewableAuthSecret(300), gate: recoveryGate},
		},
	}
	mgr := newLifecycleManager(
		lifecycleClient(t, "http://127.0.0.1:0"), auth,
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	mgr.newWatcher = factory
	// Inverted: max (1ms) < initial (10ms) — must still produce a
	// well-defined backoff sequence clamped at initial.
	mgr.initialBackoff = 10 * time.Millisecond
	mgr.maxBackoff = 1 * time.Millisecond
	mgr.start(renewableAuthSecret(300))
	defer func() { _ = mgr.Close() }()

	w1.doneCh <- fmt.Errorf("simulated expiry")

	assert.Eventually(t, mgr.IsDegraded, time.Second, time.Millisecond,
		"degraded after re-auth failure with inverted bounds")

	close(recoveryGate)

	assert.Eventually(t, func() bool { return !mgr.IsDegraded() },
		2*time.Second, time.Millisecond,
		"recovered after re-auth success with inverted-bounds clamping")
}

func TestTokenLifecycleManager_CloseStopsGoroutine(t *testing.T) {
	srv := newRenewalServer(t, 300)
	client := lifecycleClient(t, srv.ts.URL)

	mgr := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, renewableAuthSecret(300),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)

	done := make(chan error, 1)
	go func() { done <- mgr.Close() }()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not return within 5 seconds")
	}
}

// TestNextBackoff_JitterRange is the T168 regression guard that locks in the
// documented contract of the math/rand/v2 jitter source: for any positive
// backoff, nextBackoff must return a value in the closed-open window
// [0, backoff+1). A range assertion (instead of a deterministic-seed
// equality assertion) is the explicitly-preferred migration path because
// math/rand/v2's top-level generator is the one shared by the runtime and
// cannot be reseeded from test code — which is exactly the property that
// let us delete backoffMu.
//
// The boundary case nextBackoff(0) must short-circuit to 0 (we never call
// Int64N with a non-positive argument; doing so panics under rand/v2).
// (L2 — R5 Code Reviewer AGE-322 / T168)
func TestNextBackoff_JitterRange(t *testing.T) {
	m := &TokenLifecycleManager{}

	assert.Equal(t, time.Duration(0), m.nextBackoff(0),
		"backoff=0 must short-circuit to 0 without touching the RNG")
	assert.Equal(t, time.Duration(0), m.nextBackoff(-1*time.Second),
		"non-positive backoff must short-circuit to 0 — never reach Int64N")

	const backoff = 200 * time.Millisecond
	upper := backoff + 1 // closed-open window: [0, backoff+1)

	// 2_000 trials is enough to make a silently-broken range assertion
	// (e.g., an off-by-one in the upper bound or a regression that always
	// returns 0) statistically impossible without turning the test into a
	// flake magnet. We are asserting the invariant on every draw, not the
	// distribution.
	const trials = 2_000
	var sawNonZero bool
	for i := 0; i < trials; i++ {
		got := m.nextBackoff(backoff)
		require.GreaterOrEqual(t, got, time.Duration(0),
			"nextBackoff must never return a negative duration (iteration %d)", i)
		require.Less(t, got, upper,
			"nextBackoff must stay in the closed-open window [0, backoff+1) (iteration %d)", i)
		if got > 0 {
			sawNonZero = true
		}
	}
	assert.True(t, sawNonZero,
		"over %d trials nextBackoff must produce at least one non-zero draw — always-zero would mean the RNG seam is dead", trials)
}
