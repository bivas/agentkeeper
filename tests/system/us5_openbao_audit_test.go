//go:build system

package system

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// headerCapturingProxy is a reverse proxy that records request headers for
// forensic verification. OpenBao's audit log does not include HTTP headers,
// so this proxy stands between the provider and OpenBao to capture them.
type headerCapturingProxy struct {
	mu       sync.Mutex
	captured []capturedRequest
	server   *httptest.Server
}

type capturedRequest struct {
	Path   string
	Header http.Header
}

func newHeaderCapturingProxy(t *testing.T, target string) *headerCapturingProxy {
	t.Helper()
	targetURL, err := url.Parse(target)
	require.NoError(t, err)

	p := &headerCapturingProxy{}
	proxy := httputil.NewSingleHostReverseProxy(targetURL)
	p.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		p.captured = append(p.captured, capturedRequest{
			Path:   r.URL.Path,
			Header: r.Header.Clone(),
		})
		p.mu.Unlock()
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(p.server.Close)
	return p
}

func (p *headerCapturingProxy) url() string { return p.server.URL }

func (p *headerCapturingProxy) requestsForPath(path string) []capturedRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	var matched []capturedRequest
	for _, c := range p.captured {
		if c.Path == path {
			matched = append(matched, c)
		}
	}
	return matched
}

func TestUS5_SessionContext_HeadersInAuditLog(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "audit-test-secret",
	})

	proxy := newHeaderCapturingProxy(t, env.address)

	cfg := openbao.Config{
		Address:    proxy.url(),
		KVMount:    "secret",
		KVVersion:  2,
		PathPrefix: "",
		Timeout:    10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: env.tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	ctx := secret.WithSessionContext(context.Background(), secret.SessionContext{
		ClientID:      "test-client-id",
		SessionID:     "test-session-id",
		CorrelationID: "test-correlation-id",
	})

	sv, err := provider.Get(ctx, "db/password")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "audit-test-secret", data["password"])

	reqs := proxy.requestsForPath("/v1/secret/data/db/password")
	require.NotEmpty(t, reqs, "expected at least one request to secret/data/db/password")

	hdrs := reqs[len(reqs)-1].Header
	assert.Equal(t, "test-client-id", hdrs.Get("X-Agentkeeper-Client-ID"))
	assert.Equal(t, "test-session-id", hdrs.Get("X-Agentkeeper-Session-ID"))
	assert.Equal(t, "test-correlation-id", hdrs.Get("X-Agentkeeper-Correlation-ID"))
}

func TestUS5_NoSessionContext_NoHeaders(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "no-context-secret",
	})

	proxy := newHeaderCapturingProxy(t, env.address)

	cfg := openbao.Config{
		Address:    proxy.url(),
		KVMount:    "secret",
		KVVersion:  2,
		PathPrefix: "",
		Timeout:    10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "token",
			Token:  openbao.TokenAuthConfig{TokenFile: env.tokenFile},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	sv, err := provider.Get(context.Background(), "db/password")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "no-context-secret", data["password"])

	reqs := proxy.requestsForPath("/v1/secret/data/db/password")
	require.NotEmpty(t, reqs, "expected at least one request to secret/data/db/password")

	hdrs := reqs[len(reqs)-1].Header
	assert.Empty(t, hdrs.Get("X-Agentkeeper-Client-ID"),
		"X-Agentkeeper-Client-ID should not be set without SessionContext")
	assert.Empty(t, hdrs.Get("X-Agentkeeper-Session-ID"),
		"X-Agentkeeper-Session-ID should not be set without SessionContext")
	assert.Empty(t, hdrs.Get("X-Agentkeeper-Correlation-ID"),
		"X-Agentkeeper-Correlation-ID should not be set without SessionContext")
}
