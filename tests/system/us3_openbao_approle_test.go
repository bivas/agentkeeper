//go:build system

package system

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
)

func newAppRoleAuthProvider(t *testing.T, env *openbaoTestEnv, roleIDFile, secretIDFile string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   roleIDFile,
				SecretIDFile: secretIDFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS3_OpenBao_AppRoleAuth_SecretRetrieval(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName:      "ci-role",
		TokenPolicies: []string{"default"},
	})

	env.seedKVv2Secret(t, "ci/deploy-key", map[string]interface{}{
		"key": "approle-secret-value",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)

	sv, err := provider.Get(context.Background(), "ci/deploy-key")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "approle-secret-value", data["key"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS3_OpenBao_AppRoleAuth_ProviderName(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "name-role",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)
	assert.Equal(t, "openbao", provider.Name())
}

func TestUS3_OpenBao_AppRoleAuth_MultipleSecrets(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "multi-role",
	})

	env.seedKVv2Secret(t, "ci/first", map[string]interface{}{
		"value": "first-ci-secret",
	})
	env.seedKVv2Secret(t, "ci/second", map[string]interface{}{
		"value": "second-ci-secret",
	})

	provider := newAppRoleAuthProvider(t, env, creds.RoleIDFile, creds.SecretIDFile)

	sv1, err := provider.Get(context.Background(), "ci/first")
	require.NoError(t, err)
	data1 := parseSecretData(t, sv1.Data)
	assert.Equal(t, "first-ci-secret", data1["value"])

	sv2, err := provider.Get(context.Background(), "ci/second")
	require.NoError(t, err)
	data2 := parseSecretData(t, sv2.Data)
	assert.Equal(t, "second-ci-secret", data2["value"])
}

func TestUS3_OpenBao_AppRoleAuth_MissingSecretIDFile(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "missing-file-role",
	})

	missingFile := filepath.Join(t.TempDir(), "nonexistent-secret-id")

	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   creds.RoleIDFile,
				SecretIDFile: missingFile,
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when secret-id file does not exist")
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestUS3_OpenBao_AppRoleAuth_MissingRoleIDFile(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		RoleName: "missing-roleid-role",
	})

	missingFile := filepath.Join(t.TempDir(), "nonexistent-role-id")

	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				RoleIDFile:   missingFile,
				SecretIDFile: creds.SecretIDFile,
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when role-id file does not exist")
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// approleLoginRecorder captures the URL path of every outbound
// /auth/<mount>/login request so Phase 17c / T291 can pin that the
// configured auth.approle.mount_path is honoured verbatim on the wire
// (FR-090 per-method mount_path contract).
type approleLoginRecorder struct {
	mu    sync.Mutex
	seen  []string
	paths []string
	next  http.RoundTripper
}

func (r *approleLoginRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.seen = append(r.seen, req.Method+" "+req.URL.Path)
	r.mu.Unlock()
	if (req.Method == http.MethodPost || req.Method == http.MethodPut) &&
		strings.Contains(req.URL.Path, "/auth/") &&
		strings.HasSuffix(req.URL.Path, "/login") {
		// Drain-and-restore the body so the downstream transport still
		// sees an untouched request.
		if req.Body != nil {
			body, err := io.ReadAll(req.Body)
			if err == nil {
				_ = req.Body.Close()
				req.Body = io.NopCloser(bytes.NewReader(body))
			}
		}
		r.mu.Lock()
		r.paths = append(r.paths, req.URL.Path)
		r.mu.Unlock()
	}
	next := r.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

func (r *approleLoginRecorder) loginPaths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.paths))
	copy(out, r.paths)
	return out
}

func (r *approleLoginRecorder) seenRequests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.seen))
	copy(out, r.seen)
	return out
}

// TestUS3_OpenBao_AppRoleAuth_NonDefaultMountPath (Phase 17c / T291 /
// FR-090) pins the per-method mount_path contract for AppRole auth:
// when an operator configures auth.approle.mount_path to something
// other than the default "approle/", the broker's login request MUST
// target `/v1/auth/<mount_path>/login` verbatim rather than the
// hard-coded default. The pre-FR-090 shared-mount schema silently
// re-routed every auth method through a single `auth.mount_path`,
// which was the class of config drift R10.1 H2 closed; this system
// test is the end-to-end regression guard.
//
// The test enables AppRole at `approle-custom/` on the Testcontainers
// OpenBao, configures the provider with the matching mount, and
// captures every outbound /auth/*/login URL via a recording
// RoundTripper. Login MUST succeed (proving the non-default path
// reaches the right backend) AND the observed URL MUST carry the
// custom mount segment (proving we did not silently fall back to the
// default).
func TestUS3_OpenBao_AppRoleAuth_NonDefaultMountPath(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	const customMount = "approle-custom"
	creds := env.enableAppRoleAuth(t, appRoleAuthOpts{
		MountPath:     customMount,
		RoleName:      "non-default-mount-role",
		TokenPolicies: []string{"default"},
	})

	env.seedKVv2Secret(t, "ci/non-default-mount", map[string]interface{}{
		"key": "approle-custom-mount-value",
	})

	recorder := &approleLoginRecorder{next: http.DefaultTransport}
	httpClient := &http.Client{Transport: recorder, Timeout: 10 * time.Second}

	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "approle",
			AppRole: openbao.AppRoleAuthConfig{
				MountPath:    customMount,
				RoleIDFile:   creds.RoleIDFile,
				SecretIDFile: creds.SecretIDFile,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(env.logger),
		openbao.WithHTTPClient(httpClient),
	)
	require.NoError(t, err,
		"AppRole provider must login successfully against the non-default mount_path=%q", customMount)
	t.Cleanup(func() { _ = provider.Close() })

	sv, err := provider.Get(context.Background(), "ci/non-default-mount")
	require.NoError(t, err,
		"secret Get via non-default AppRole mount must succeed end-to-end")
	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "approle-custom-mount-value", data["key"])

	paths := recorder.loginPaths()
	require.NotEmpty(t, paths,
		"recorder must capture at least one /auth/*/login URL; seen=%v", recorder.seenRequests())

	expectedSegment := "/auth/" + customMount + "/login"
	for i, p := range paths {
		assert.Truef(t, strings.HasSuffix(p, expectedSegment),
			"login path %d (%q) MUST end with %q (FR-090: non-default mount_path must reach the wire)",
			i, p, expectedSegment)
		assert.NotContainsf(t, p, "/auth/approle/login",
			"login path %d (%q) MUST NOT fall back to the default approle/ mount",
			i, p)
	}
}
