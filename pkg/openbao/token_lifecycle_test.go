package openbao

// T089 / T094: the deterministic lifecycle behaviour (proactive renewal
// success, degraded-on-failure, recovery) is covered by the fake-watcher
// tests below. They drive RenewCh / DoneCh directly, eliminating the
// wall-clock time.Sleep the earlier generation of tests relied on. A handful
// of HTTP-backed tests remain but only to validate the production SDK seam.

import (
	"context"
	"encoding/json"
	"errors"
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
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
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
	// Disable the SDK's built-in 3-retry / 1-1.5s-wait policy so
	// retryReauth's RenewSelfWithContext returns promptly on dial
	// failures. Without this, the Vault/OpenBao SDK would burn ~3-5s
	// per RenewSelf call against the unreachable http://127.0.0.1:0
	// sentinel address and every time-bounded Eventually() assertion
	// below would fail with a false positive. (FR-041 Phase 16d test
	// seam — production clients retain the SDK default.)
	cfg.MaxRetries = 0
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

// TestRetryReauth_RejectsEmptyClientToken is the T188 regression guard for
// R1-new (plan.md Theme 43 point 4). When the configured auth method answers
// retryReauth with a protocol-valid *api.Secret whose SecretAuth.ClientToken
// is the empty string, the lifecycle loop must:
//  1. route through the same degraded-state + backoff ladder as any other
//     re-auth failure (so operators see a uniform audit surface),
//  2. tag the failure with reason="empty_client_token" and a zap.Error whose
//     chain contains errEmptyClientToken (errors.Is must report true), and
//  3. crucially, NEVER call client.SetToken("") — doing so would silently
//     downgrade every subsequent OpenBao request to unauthenticated.
//
// We drive the loop deterministically via the fake-watcher + fakeAuthMethod
// scaffolding: the first Login returns an empty-token secret (no gate), then
// once the manager has reported degraded we open a gate that releases a
// healthy renewable secret so we can prove the recovery path writes a real
// token back onto the client.
func TestRetryReauth_RejectsEmptyClientToken(t *testing.T) {
	const (
		initialToken   = "test-token"
		recoveredToken = "recovered-token"
	)

	w1 := newFakeWatcher()
	w2 := newFakeWatcher()
	factory, _ := watcherFactory(w1, w2)

	recoveryGate := make(chan struct{})
	emptyTokenSecret := &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   "",
			Renewable:     true,
			LeaseDuration: 60,
		},
	}
	recoverySecret := &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   recoveredToken,
			Renewable:     true,
			LeaseDuration: 300,
		},
	}
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{secret: emptyTokenSecret}, // empty ClientToken — must be rejected
			{secret: recoverySecret, gate: recoveryGate},
		},
	}

	core, obs := observer.New(zapcore.DebugLevel)
	client := lifecycleClient(t, "http://127.0.0.1:0")
	require.Equal(t, initialToken, client.Token(),
		"lifecycleClient must start with the sentinel initial token so we can "+
			"prove retryReauth never overwrites it with the empty string")

	mgr := newLifecycleManager(
		client, auth,
		zap.New(core), newOTelInstrumentation(nil, nil),
	)
	mgr.newWatcher = factory
	mgr.initialBackoff = time.Millisecond
	mgr.maxBackoff = 5 * time.Millisecond
	mgr.start(renewableAuthSecret(300))
	defer func() { _ = mgr.Close() }()

	w1.doneCh <- fmt.Errorf("simulated expiry")

	assert.Eventually(t, mgr.IsDegraded, time.Second, time.Millisecond,
		"manager must enter degraded state after retryReauth rejects empty ClientToken")

	// R1-new assertion A: the live token must NOT have been overwritten with
	// the empty string. This is the load-bearing invariant — every downstream
	// OpenBao request still needs a usable token while we retry.
	assert.Equal(t, initialToken, client.Token(),
		"client.SetToken must NOT be called with an empty ClientToken; "+
			"live token must still be %q while degraded", initialToken)

	// R1-new assertion B: the reauth_failed log must carry the typed sentinel
	// in its error chain and label the reason so operators can tell an empty
	// token apart from a transport error or a structurally empty auth
	// response.
	assert.Eventually(t, func() bool {
		for _, e := range obs.FilterMessage("openbao.lifecycle.reauth_failed").All() {
			var (
				reason   string
				errField error
			)
			for _, f := range e.Context {
				switch f.Key {
				case "reason":
					reason = f.String
				case "error":
					if ferr, ok := f.Interface.(error); ok {
						errField = ferr
					}
				}
			}
			if reason == "empty_client_token" && errField != nil && errors.Is(errField, errEmptyClientToken) {
				return true
			}
		}
		return false
	}, time.Second, time.Millisecond,
		"expected a reauth_failed log with reason=empty_client_token and an error wrapping errEmptyClientToken")

	// Open the gate — the next Login returns a renewable secret with a real
	// ClientToken and retryReauth must recover.
	close(recoveryGate)

	assert.Eventually(t, func() bool { return !mgr.IsDegraded() },
		time.Second, time.Millisecond,
		"manager must recover from degraded state once auth method returns a non-empty ClientToken")

	assert.Equal(t, recoveredToken, client.Token(),
		"client token must be overwritten with the recovered ClientToken on re-auth success")

	assert.GreaterOrEqual(t, auth.callCount(), 2,
		"retryReauth must have called Login at least twice (empty-token rejection, then recovery)")
}

// --- FR-041: openbao_token_renewal_errors_total counter tests ---
//
// T242–T245 enforce the 6-bucket reason taxonomy and the zero-spam
// guarantee from plan.md §Per-FR Decisions — FR-041. The counter MUST
// be incremented ONLY from `retryReauth` (and its helpers) with one of
// the six canonical bucket names; any other reason string is
// plan-drift.

// newOTelWithReader builds a real SDK MeterProvider wired to a manual
// metric reader so tests can snapshot datapoints on the new
// openbao_token_renewal_errors_total counter. Each call returns a
// fresh reader so parallel tests do not leak counter state.
func newOTelWithReader(t *testing.T) (*otelInstrumentation, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })
	return newOTelInstrumentation(mp, nil), reader
}

// collectRenewalErrorsByReason snapshots the metric reader and
// returns a map of reason-attribute value to the sum of int64
// datapoints for `openbao_token_renewal_errors_total`. Reasons that
// never fired are absent from the map (treated as zero by callers).
func collectRenewalErrorsByReason(t *testing.T, reader *sdkmetric.ManualReader) map[string]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	counts := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "openbao_token_renewal_errors_total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.Truef(t, ok,
				"openbao_token_renewal_errors_total must be a Sum[int64], got %T", m.Data)
			for _, dp := range sum.DataPoints {
				reason, _ := dp.Attributes.Value("reason")
				counts[reason.AsString()] += dp.Value
			}
		}
	}
	return counts
}

// newRetryReauthManager builds a stand-alone TokenLifecycleManager
// suitable for directly exercising retryReauth in unit tests: the
// background goroutine is started against a non-renewable seed secret
// so Close() resolves immediately, backoff is collapsed to a
// millisecond, and the caller controls the auth method + client +
// maxAttempts. Returns the manager plus a manual reader snapshotted
// by the FR-041 tests.
func newRetryReauthManager(
	t *testing.T,
	client *api.Client,
	auth AuthMethod,
	logger *zap.Logger,
	maxAttempts int,
) (*TokenLifecycleManager, *sdkmetric.ManualReader) {
	t.Helper()
	inst, reader := newOTelWithReader(t)
	mgr := newLifecycleManager(client, auth, logger, inst)
	mgr.initialBackoff = time.Millisecond
	mgr.maxBackoff = time.Millisecond
	mgr.maxAttempts = maxAttempts
	// Seed the goroutine lifecycle so Close() does not block: a
	// non-renewable secret causes start() to close m.done immediately
	// without spawning a watcher.
	mgr.start(nonRenewableAuthSecret())
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr, reader
}

// renewSelfServer spins up an httptest server whose
// /v1/auth/token/renew-self endpoint responds with a fresh renewable
// SecretAuth envelope. Used to exercise the happy path in T245 where
// retryReauth's first RenewSelf call succeeds and the error counter
// stays at zero.
func newRenewSelfOKServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/token/renew-self", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"auth": map[string]interface{}{
				"client_token":   "renewed-token",
				"policies":       []string{"default"},
				"renewable":      true,
				"lease_duration": 300,
			},
		})
	})
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

// TestRetryReauth_RenewSelfFailure_RecordsCounter (T242) asserts that
// when RenewSelfWithContext fails (simulated via an HTTP:0 client
// that cannot dial), retryReauth records exactly one datapoint on
// `openbao_token_renewal_errors_total` with reason="renew_self_failed"
// for the single iteration where Login then succeeds. The other five
// buckets MUST NOT fire on this path.
func TestRetryReauth_RenewSelfFailure_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{secret: renewableAuthSecret(300)}, // Login succeeds on first call
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0") // RenewSelf will network-fail
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 0)

	result := mgr.retryReauth(context.Background())
	require.NotNil(t, result, "retryReauth must succeed via the Login fallback after RenewSelf fails")
	require.NotNil(t, result.Auth)
	assert.Equal(t, "test-token", result.Auth.ClientToken)

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorRenewSelfFailed],
		"exactly one renew_self_failed increment on the single iteration")
	assert.Zero(t, counts[renewalErrorReauthLoginFailed],
		"Login succeeded — reauth_login_failed MUST NOT fire")
	assert.Zero(t, counts[renewalErrorEmptyClientToken],
		"no empty-token path — empty_client_token MUST NOT fire")
	assert.Zero(t, counts[renewalErrorLookupSelfFailed],
		"no lookup-self sentinel — lookup_self_failed MUST NOT fire")
	assert.Zero(t, counts[renewalErrorContextCancelled],
		"ctx not cancelled — context_cancelled MUST NOT fire")
	assert.Zero(t, counts[renewalErrorBackoffExhausted],
		"unbounded maxAttempts — backoff_exhausted MUST NOT fire")
}

// TestRetryReauth_ReauthLoginFailure_RecordsCounter (T243) covers the
// "two increments per retry" rule: one iteration that fails both
// RenewSelf and Login emits one renew_self_failed AND one
// reauth_login_failed — never a single generic bucket. maxAttempts=1
// forces the loop to give up after this single iteration so the test
// is deterministic.
func TestRetryReauth_ReauthLoginFailure_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("upstream unavailable")},
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0")
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 1)

	result := mgr.retryReauth(context.Background())
	assert.Nil(t, result, "retryReauth must return nil after exhausting one failing attempt")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorRenewSelfFailed],
		"one renew_self_failed increment for the single iteration's RenewSelf step")
	assert.Equal(t, int64(1), counts[renewalErrorReauthLoginFailed],
		"one reauth_login_failed increment for the same iteration's Login fallback")
	assert.Zero(t, counts[renewalErrorEmptyClientToken],
		"Login error was a transport failure — empty_client_token MUST NOT fire")
	assert.Zero(t, counts[renewalErrorLookupSelfFailed],
		"Login error was not a lookup-self sentinel — lookup_self_failed MUST NOT fire")
	assert.Zero(t, counts[renewalErrorContextCancelled],
		"ctx not cancelled — context_cancelled MUST NOT fire")
}

// TestRetryReauth_BackoffExhausted_RecordsCounter (T244) pins the
// backoff_exhausted bucket to exactly one datapoint at give-up, no
// matter how many attempts preceded it. Three attempts are configured
// here so the loop records renew_self_failed + reauth_login_failed
// three times, then records backoff_exhausted once at the final
// give-up.
func TestRetryReauth_BackoffExhausted_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: repeatFailResults(10, fmt.Errorf("upstream unavailable")),
	}
	client := lifecycleClient(t, "http://127.0.0.1:0")
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 3)

	result := mgr.retryReauth(context.Background())
	assert.Nil(t, result, "retryReauth must return nil after exhausting the configured attempt budget")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorBackoffExhausted],
		"backoff_exhausted MUST be recorded exactly once at the final give-up point")
	assert.Equal(t, int64(3), counts[renewalErrorRenewSelfFailed],
		"one renew_self_failed per attempted iteration")
	assert.Equal(t, int64(3), counts[renewalErrorReauthLoginFailed],
		"one reauth_login_failed per attempted iteration")
}

// TestRetryReauth_Success_NoErrorCounter (T245) is the load-bearing
// zero-spam guarantee: on the happy path — RenewSelf succeeds on the
// first call — the counter MUST remain at zero across every bucket.
// Regressions here (e.g. a stray Add(ctx, 1) inside the success
// branch) are the exact class of bug the plan is guarding against.
func TestRetryReauth_Success_NoErrorCounter(t *testing.T) {
	ts := newRenewSelfOKServer(t)
	client := lifecycleClient(t, ts.URL)
	auth := &fakeAuthMethod{} // must NOT be called on the success path
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 0)

	result := mgr.retryReauth(context.Background())
	require.NotNil(t, result, "retryReauth must succeed via RenewSelf on the happy path")
	require.NotNil(t, result.Auth)
	assert.Equal(t, "renewed-token", result.Auth.ClientToken,
		"RenewSelf success must return the freshly-renewed token")
	assert.Zero(t, auth.callCount(),
		"Login MUST NOT be invoked when RenewSelf succeeds — zero-spam starts with no fallback call")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Empty(t, counts,
		"zero-spam: no reason bucket may fire on the happy path (got %v)", counts)
}

// TestRetryReauth_ContextCancelled_RecordsCounter (T293 / Phase 17d
// M3) pins the `context_cancelled` bucket on the FR-041 counter. A
// single iteration fails RenewSelf (dial error on
// http://127.0.0.1:0), then blocks inside the AuthMethod.Login call
// on a gate while the parent ctx is cancelled. The Login call
// observes ctx.Done() via its derived authCtx and returns
// context.Canceled, which tryReauthLogin classifies as
// `reauth_login_failed`. Control returns to retryReauth, the
// backoff select picks ctx.Done() first (parent ctx is already
// cancelled) and records `context_cancelled` exactly once before
// returning nil. retryReauth MUST exit cleanly within the 2s test
// budget and MUST NOT double-record `context_cancelled` by also
// entering the top-of-loop ctx.Err() branch.
func TestRetryReauth_ContextCancelled_RecordsCounter(t *testing.T) {
	gate := make(chan struct{})
	t.Cleanup(func() {
		// Defensive drain: keeps fakeAuthMethod.Login from leaking if
		// the test exits before the Login call observes ctx.Done().
		select {
		case <-gate:
		default:
			close(gate)
		}
	})
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{gate: gate}, // Login blocks until ctx cancel trips its inner select
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0") // RenewSelf will network-fail
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 0)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *api.Secret, 1)
	go func() {
		done <- mgr.retryReauth(ctx)
	}()

	// Wait until retryReauth has driven past tryRenewSelf and entered
	// tryReauthLogin — i.e. fakeAuthMethod.Login has been called and
	// is now parked on the gate. This is the "mid-backoff" pivot
	// point the plan-spec requires.
	require.Eventually(t, func() bool { return auth.callCount() == 1 },
		2*time.Second, time.Millisecond,
		"fakeAuthMethod.Login must be invoked once before we cancel ctx")

	cancel()

	var result *api.Secret
	select {
	case result = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("retryReauth did not exit within 2s of ctx cancel — goroutine leak")
	}
	assert.Nil(t, result, "retryReauth must return nil after the parent ctx is cancelled")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorContextCancelled],
		"context_cancelled MUST fire exactly once on the backoff-select cancel path")
	assert.Zero(t, counts[renewalErrorBackoffExhausted],
		"ctx cancel short-circuits the attempt budget — backoff_exhausted MUST NOT fire")
	assert.Zero(t, counts[renewalErrorEmptyClientToken],
		"Login returned an error, not an empty-token payload — empty_client_token MUST NOT fire")
	assert.Zero(t, counts[renewalErrorLookupSelfFailed],
		"Login error was context.Canceled, not a lookup-self sentinel — lookup_self_failed MUST NOT fire")
}

// TestRetryReauth_LookupSelfFailure_RecordsCounter (T294 / Phase
// 17d M3) pins the `lookup_self_failed` bucket on the FR-041
// counter. A `fakeAuthMethod` returns a wrapped
// `errLookupSelfTokenMismatch` from Login on the single iteration
// before maxAttempts=1 forces retryReauth to give up. tryReauthLogin
// walks the `errors.Is` chain at token_lifecycle.go:394-398 and
// classifies the failure onto the lookup_self_failed bucket —
// NOT the generic reauth_login_failed bucket.
func TestRetryReauth_LookupSelfFailure_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("openbao: token auth: %w", errLookupSelfTokenMismatch)},
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0") // RenewSelf will network-fail
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 1)

	result := mgr.retryReauth(context.Background())
	assert.Nil(t, result, "retryReauth must return nil after the lookup-self failure exhausts the 1-attempt budget")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorLookupSelfFailed],
		"lookup_self_failed MUST fire exactly once when Login returns a wrapped errLookupSelfTokenMismatch")
	assert.Zero(t, counts[renewalErrorReauthLoginFailed],
		"lookup-self sentinel MUST route to lookup_self_failed, not the generic reauth_login_failed bucket")
	assert.Equal(t, int64(1), counts[renewalErrorRenewSelfFailed],
		"RenewSelf still dials http://127.0.0.1:0 and fails — renew_self_failed records one datapoint")
	assert.Equal(t, int64(1), counts[renewalErrorBackoffExhausted],
		"maxAttempts=1 forces the give-up path — backoff_exhausted MUST record exactly once")
	assert.Zero(t, counts[renewalErrorEmptyClientToken],
		"Login returned a classified error, not an empty-token payload — empty_client_token MUST NOT fire")
	assert.Zero(t, counts[renewalErrorContextCancelled],
		"ctx not cancelled — context_cancelled MUST NOT fire")
}

// TestRetryReauth_LookupSelfMissingTTL_RecordsCounter pins the
// Codex Round-2 P2 finding (AGE-402) on pkg/openbao/token_lifecycle.go:
// when Login returns a wrapped `errLookupSelfMissingTTL`, tryReauthLogin
// MUST classify the failure onto the `lookup_self_failed` bucket
// alongside the other lookup-self validation sentinels
// (errLookupSelfEmpty / errLookupSelfTokenMismatch /
// errLookupSelfMissingAccessor) rather than letting it fall through
// to the default `reauth_login_failed` bucket. Round-1 Fix #1 added
// the new `errLookupSelfMissingTTL` sentinel in pkg/openbao/auth.go
// but the FR-041 classification switch was not updated, so missing-TTL
// lookup-self failures were silently mis-classified on the OTel
// counter. This test is the plan-drift guard against that taxonomy
// gap.
func TestRetryReauth_LookupSelfMissingTTL_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("openbao: token auth: %w", errLookupSelfMissingTTL)},
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0") // RenewSelf will network-fail
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 1)

	result := mgr.retryReauth(context.Background())
	assert.Nil(t, result, "retryReauth must return nil after the lookup-self failure exhausts the 1-attempt budget")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorLookupSelfFailed],
		"lookup_self_failed MUST fire exactly once when Login returns a wrapped errLookupSelfMissingTTL")
	assert.Zero(t, counts[renewalErrorReauthLoginFailed],
		"missing-TTL lookup-self sentinel MUST route to lookup_self_failed, not the generic reauth_login_failed bucket")
	assert.Equal(t, int64(1), counts[renewalErrorRenewSelfFailed],
		"RenewSelf still dials http://127.0.0.1:0 and fails — renew_self_failed records one datapoint")
	assert.Equal(t, int64(1), counts[renewalErrorBackoffExhausted],
		"maxAttempts=1 forces the give-up path — backoff_exhausted MUST record exactly once")
	assert.Zero(t, counts[renewalErrorEmptyClientToken],
		"Login returned a classified error, not an empty-token payload — empty_client_token MUST NOT fire")
	assert.Zero(t, counts[renewalErrorContextCancelled],
		"ctx not cancelled — context_cancelled MUST NOT fire")
}

// TestRetryReauth_EmptyClientToken_RecordsCounter (T295 / Phase
// 17d M3) pins the `empty_client_token` bucket on the FR-041
// counter. A `fakeAuthMethod` returns
// `(&api.Secret{Auth: &api.SecretAuth{ClientToken: ""}}, nil)` — the
// nil-error-but-empty-token shape that tryReauthLogin routes to
// `renewalErrorEmptyClientToken` at token_lifecycle.go:386-393.
// maxAttempts=1 forces a clean give-up so the test is deterministic.
func TestRetryReauth_EmptyClientToken_RecordsCounter(t *testing.T) {
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{secret: &api.Secret{Auth: &api.SecretAuth{ClientToken: ""}}},
		},
	}
	client := lifecycleClient(t, "http://127.0.0.1:0") // RenewSelf will network-fail
	mgr, reader := newRetryReauthManager(t, client, auth, zap.NewNop(), 1)

	result := mgr.retryReauth(context.Background())
	assert.Nil(t, result, "retryReauth must return nil after the empty-token failure exhausts the 1-attempt budget")

	counts := collectRenewalErrorsByReason(t, reader)
	assert.Equal(t, int64(1), counts[renewalErrorEmptyClientToken],
		"empty_client_token MUST fire exactly once when Login returns a non-nil Secret with empty ClientToken")
	assert.Zero(t, counts[renewalErrorReauthLoginFailed],
		"nil-error-but-empty-token MUST route to empty_client_token, not the generic reauth_login_failed bucket")
	assert.Zero(t, counts[renewalErrorLookupSelfFailed],
		"no lookup-self sentinel in the error chain — lookup_self_failed MUST NOT fire")
	assert.Equal(t, int64(1), counts[renewalErrorRenewSelfFailed],
		"RenewSelf still dials http://127.0.0.1:0 and fails — renew_self_failed records one datapoint")
	assert.Equal(t, int64(1), counts[renewalErrorBackoffExhausted],
		"maxAttempts=1 forces the give-up path — backoff_exhausted MUST record exactly once")
	assert.Zero(t, counts[renewalErrorContextCancelled],
		"ctx not cancelled — context_cancelled MUST NOT fire")
}
