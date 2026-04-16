package openbao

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
}

func (f *fakeAuthMethod) Login(_ context.Context, _ *api.Client) (*api.Secret, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := f.calls
	f.calls++
	if idx >= len(f.results) {
		return nil, fmt.Errorf("fake: no result configured for call %d", idx)
	}
	return f.results[idx].secret, f.results[idx].err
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

	mgr, err := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, renewableAuthSecret(300),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	assert.False(t, mgr.IsDegraded())
}

func TestTokenLifecycleManager_NonRenewableToken(t *testing.T) {
	srv := newRenewalServer(t, 0)
	client := lifecycleClient(t, srv.ts.URL)

	mgr, err := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, nonRenewableAuthSecret(),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	assert.False(t, mgr.IsDegraded())
}

func TestTokenLifecycleManager_RenewalSucceeds(t *testing.T) {
	srv := newRenewalServer(t, 4)
	client := lifecycleClient(t, srv.ts.URL)
	auth := &fakeAuthMethod{}

	mgr, err := NewTokenLifecycleManager(
		client, auth, renewableAuthSecret(4),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	time.Sleep(6 * time.Second)
	assert.False(t, mgr.IsDegraded(), "should stay healthy when renewals succeed")
	assert.Zero(t, auth.callCount(), "should not attempt re-auth on successful renewals")
}

func TestTokenLifecycleManager_DegradedOnFailure(t *testing.T) {
	srv := newRenewalServer(t, 3)
	srv.renewOK.Store(false)

	client := lifecycleClient(t, srv.ts.URL)
	auth := &fakeAuthMethod{
		results: repeatFailResults(20, fmt.Errorf("re-auth unavailable")),
	}

	mgr, err := NewTokenLifecycleManager(
		client, auth, renewableAuthSecret(3),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	assert.Eventually(t, mgr.IsDegraded, 15*time.Second, 200*time.Millisecond,
		"should enter degraded state when renewal and re-auth both fail")
}

func TestTokenLifecycleManager_RecoveryAfterReauth(t *testing.T) {
	srv := newRenewalServer(t, 3)
	srv.renewOK.Store(false)

	client := lifecycleClient(t, srv.ts.URL)
	auth := &fakeAuthMethod{
		results: []fakeAuthResult{
			{err: fmt.Errorf("re-auth temporarily unavailable")},
			{secret: renewableAuthSecret(300)},
			{secret: renewableAuthSecret(300)},
		},
	}

	mgr, err := NewTokenLifecycleManager(
		client, auth, renewableAuthSecret(3),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)
	defer func() { _ = mgr.Close() }()

	assert.Eventually(t, mgr.IsDegraded, 15*time.Second, 200*time.Millisecond,
		"should enter degraded state first")

	assert.Eventually(t, func() bool { return !mgr.IsDegraded() },
		30*time.Second, 500*time.Millisecond,
		"should recover after successful re-auth")
}

func TestTokenLifecycleManager_CloseStopsGoroutine(t *testing.T) {
	srv := newRenewalServer(t, 300)
	client := lifecycleClient(t, srv.ts.URL)

	mgr, err := NewTokenLifecycleManager(
		client, &fakeAuthMethod{}, renewableAuthSecret(300),
		zap.NewNop(), newOTelInstrumentation(nil, nil),
	)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- mgr.Close() }()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Close() did not return within 5 seconds")
	}
}
