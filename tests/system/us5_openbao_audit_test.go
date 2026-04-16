//go:build system

package system

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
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

// auditRecord is the subset of an OpenBao audit entry we care about for
// FR-008 / SC-005 verification. OpenBao emits one JSON line per request or
// response; we only need the request headers map.
type auditRecord struct {
	Type    string `json:"type"`
	Request struct {
		Path    string              `json:"path"`
		Headers map[string][]string `json:"headers"`
	} `json:"request"`
}

// auditEntriesForPath parses OpenBao audit log bytes (JSONL) and returns
// every audit request record whose request.path matches the given API path.
func auditEntriesForPath(t *testing.T, data []byte, wantPath string) []auditRecord {
	t.Helper()
	scanner := bufio.NewScanner(bytes.NewReader(data))
	// Audit entries can exceed the default bufio scanner line limit.
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)

	var matched []auditRecord
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec auditRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		if rec.Type == "request" && rec.Request.Path == wantPath {
			matched = append(matched, rec)
		}
	}
	require.NoError(t, scanner.Err(), "scan audit log")
	return matched
}

// TestUS5_SessionContext_HeadersInOpenBaoAuditLog exercises the real OpenBao
// file-audit device (T060). It enables the device inside the Testcontainers
// helper, drives a Get() with SessionContext, reads the audit log from the
// container, and asserts the three X-Agentkeeper-* headers appear in the
// request record. Satisfies FR-008 / SC-005.
func TestUS5_SessionContext_HeadersInOpenBaoAuditLog(t *testing.T) {
	auditPath := "/tmp/openbao_audit.log"
	env := newOpenBaoTestEnvWithFileAudit(t, auditPath)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "audit-device-secret",
	})

	cfg := openbao.Config{
		Address:    env.address,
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
		ClientID:      "audit-client",
		SessionID:     "audit-session",
		CorrelationID: "audit-correlation",
	})

	_, err = provider.Get(ctx, "db/password")
	require.NoError(t, err)

	// Audit writes are synchronous by default, but give the container's
	// filesystem a brief beat to flush before we cat the file.
	time.Sleep(250 * time.Millisecond)

	raw := env.readContainerFile(t, auditPath)
	require.NotEmpty(t, raw, "audit log should contain at least the request record")

	entries := auditEntriesForPath(t, raw, "secret/data/db/password")
	require.NotEmpty(t, entries, "expected a KV read audit entry for secret/data/db/password")

	// Normalise header keys — OpenBao lowercases them in audit output.
	last := entries[len(entries)-1]
	headers := map[string][]string{}
	for k, v := range last.Request.Headers {
		headers[strings.ToLower(k)] = v
	}
	assert.Equal(t, []string{"audit-client"}, headers["x-agentkeeper-client-id"])
	assert.Equal(t, []string{"audit-session"}, headers["x-agentkeeper-session-id"])
	assert.Equal(t, []string{"audit-correlation"}, headers["x-agentkeeper-correlation-id"])
}

// TestUS5_NoSessionContext_NoHeadersInOpenBaoAuditLog verifies that when no
// SessionContext is attached to the request, the corresponding audit entry
// does not carry any X-Agentkeeper-* header (T060 / FR-008).
func TestUS5_NoSessionContext_NoHeadersInOpenBaoAuditLog(t *testing.T) {
	auditPath := "/tmp/openbao_audit_no_ctx.log"
	env := newOpenBaoTestEnvWithFileAudit(t, auditPath)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "audit-no-context",
	})

	cfg := openbao.Config{
		Address:    env.address,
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

	_, err = provider.Get(context.Background(), "db/password")
	require.NoError(t, err)

	time.Sleep(250 * time.Millisecond)

	raw := env.readContainerFile(t, auditPath)
	require.NotEmpty(t, raw)

	entries := auditEntriesForPath(t, raw, "secret/data/db/password")
	require.NotEmpty(t, entries, "expected a KV read audit entry")

	last := entries[len(entries)-1]
	headers := map[string][]string{}
	for k, v := range last.Request.Headers {
		headers[strings.ToLower(k)] = v
	}
	assert.NotContains(t, headers, "x-agentkeeper-client-id")
	assert.NotContains(t, headers, "x-agentkeeper-session-id")
	assert.NotContains(t, headers, "x-agentkeeper-correlation-id")
}
