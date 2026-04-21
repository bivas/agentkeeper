//go:build system

package system

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"io"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"
)

const (
	// GHCR is the canonical OpenBao image source per FR-101 (008-openbao-provider closure); quay.io is deprecated upstream.
	openbaoImage    = "ghcr.io/openbao/openbao:latest"
	openbaoPort     = "8200/tcp"
	openbaoDevToken = "test-root-token"

	// R2-H6c / T114 — bring-up hardening constants.
	//
	// `openbaoStartupTimeout` is deliberately 120s (not the 30s we used
	// pre-remediation) because the first container of a cold-pull run can
	// take 60–90s on shared CI runners; shorter budgets flaked US4.
	openbaoStartupTimeout = 120 * time.Second
	// `openbaoReadyLogLine` is the exact substring OpenBao 2.x prints right
	// before the listener starts. Verified against
	// `docker run ghcr.io/openbao/openbao:latest server -dev` on 2026-04-17:
	//   "==> OpenBao server started! Log data will stream in below:"
	openbaoReadyLogLine = "OpenBao server started"
	// `openbaoContainerNotReadyHint` is the error substring testcontainers
	// surfaces when the wait strategy times out; we retry once on this class
	// before failing the test (Codex H6c — OpenBao flake retry).
	openbaoContainerNotReadyHint = "container did not become ready"

	// R4-V/F1 / T143 — port-mapping retry constants. Mirrors the
	// postgresConnectionStringWithRetry pattern so the broker-boundary
	// OpenBao tests do not flake when testcontainers' dynamic port
	// publication lags behind `Started: true`. The two error hints below
	// are the substrings Docker/testcontainers surface when the mapped
	// port isn't yet visible; anything else fails fast so real
	// misconfiguration is not masked.
	openbaoMappedPortInvalidHint  = "invalid port"
	openbaoMappedPortNotFoundHint = `port "8200/tcp" not found`
	// openbaoMappedPortRetryAttempts / openbaoMappedPortRetryBackoff are
	// the default retry budget: 10 × 500ms ≈ 5s worst case before we give
	// up and fail the test. This is well inside the 120s startup budget
	// but generous enough to ride out a slow Docker daemon pulling port
	// bindings.
	openbaoMappedPortRetryAttempts = 10
	openbaoMappedPortRetryBackoff  = 500 * time.Millisecond
)

// openbaoStartupWaitStrategy returns the hardened dev-mode wait strategy:
// ForAll(log line, listening port), capped by the 120s startup budget.
func openbaoStartupWaitStrategy() wait.Strategy {
	return wait.ForAll(
		wait.ForLog(openbaoReadyLogLine),
		wait.ForListeningPort(openbaoPort),
	).WithStartupTimeout(openbaoStartupTimeout)
}

// startOpenBaoContainer wraps testcontainers.GenericContainer with one retry
// on the `"container did not become ready"` error class. The retry rebuilds
// the container from scratch — the pre-existing container's Terminate is
// best-effort because on the not-ready path the container may already be in
// an unrecoverable state. Any other error is returned as-is so real failures
// aren't masked.
func startOpenBaoContainer(
	ctx context.Context,
	req testcontainers.ContainerRequest,
) (testcontainers.Container, error) {
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err == nil {
		return container, nil
	}
	if !strings.Contains(err.Error(), openbaoContainerNotReadyHint) {
		return nil, err
	}
	if container != nil {
		_ = container.Terminate(context.Background())
	}
	return testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
}

// openbaoMappedEndpointWithRetry resolves the OpenBao container's host and
// mapped 8200/tcp port, retrying ONLY on the narrow class of transient
// mapped-port-publication errors identified by isOpenBaoMappedPortTransient
// (the Testcontainers race window between `Started: true` and the Docker
// daemon's port-mapping table actually reflecting the reservation). Mirrors
// postgresConnectionStringWithRetry (R4-V/F1 / T143):
//
//   - Retryable class (as defined by isOpenBaoMappedPortTransient): errors
//     whose message contains `invalid port` (Docker's bare-empty-spec
//     surface) OR `port "8200/tcp" not found` (Testcontainers' own lookup
//     miss). Any other error — including `context.DeadlineExceeded` and
//     other `ctx.Err()` classes — is returned immediately so real
//     misconfiguration (bad image, bad port, auth failure) and legitimate
//     upstream timeouts are NOT masked behind silent retries.
//   - `context.DeadlineExceeded` is NOT retried. When the outer context
//     expires mid-sleep, the `case <-ctx.Done():` branch below exits the
//     loop and the caller receives `errors.Join(lastErr, ctx.Err())` —
//     i.e. both the transport cause from the last attempt AND the
//     cancellation cause. When a non-transient error fires first (before
//     any `ctx.Done()`), the caller receives that raw error unwrapped.
//   - Budget is `maxAttempts × backoff` (default 10 × 500 ms). Pass 0 for
//     either argument to inherit the package defaults.
//
// See also: tests/system/us_openbao_broker_boundary_test.go:105-170 —
// the pinned regression table for isOpenBaoMappedPortTransient's two-
// substring contract (the runtime oracle that enforces the retry class
// above).
//
// Callers are expected to use this in place of the
// `container.Host(ctx) + container.MappedPort(ctx, "8200")` pair; see
// newOpenBaoTestEnv / newOpenBaoNonDevTestEnv for the canonical wiring.
func openbaoMappedEndpointWithRetry(
	ctx context.Context,
	container testcontainers.Container,
	maxAttempts int,
	backoff time.Duration,
) (string, network.Port, error) {
	if maxAttempts <= 0 {
		maxAttempts = openbaoMappedPortRetryAttempts
	}
	if backoff <= 0 {
		backoff = openbaoMappedPortRetryBackoff
	}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		host, port, err := openbaoResolveEndpoint(ctx, container)
		if err == nil {
			return host, port, nil
		}
		lastErr = err
		if !isOpenBaoMappedPortTransient(err) {
			return "", network.Port{}, err
		}
		if attempt == maxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return "", network.Port{}, errors.Join(lastErr, ctx.Err())
		case <-time.After(backoff):
		}
	}
	return "", network.Port{}, fmt.Errorf(
		"resolve openbao mapped endpoint after %d attempts: %w",
		maxAttempts, lastErr,
	)
}

// openbaoResolveEndpoint is a one-shot helper extracted for readability:
// Host() + MappedPort() with a single error surface. No retry — retry
// lives in openbaoMappedEndpointWithRetry.
func openbaoResolveEndpoint(
	ctx context.Context,
	container testcontainers.Container,
) (string, network.Port, error) {
	host, err := container.Host(ctx)
	if err != nil {
		return "", network.Port{}, err
	}
	port, err := container.MappedPort(ctx, "8200")
	if err != nil {
		return "", network.Port{}, err
	}
	return host, port, nil
}

// isOpenBaoMappedPortTransient identifies the narrow error class we retry
// on. Matches both the `invalid port` variant (docker returns an empty
// port spec while the mapping propagates) and the `port "8200/tcp" not
// found` variant (testcontainers' own error when the port isn't yet in
// the inspection payload).
func isOpenBaoMappedPortTransient(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, openbaoMappedPortInvalidHint) ||
		strings.Contains(msg, openbaoMappedPortNotFoundHint)
}

// openbaoTestEnv holds the infrastructure for OpenBao system tests.
type openbaoTestEnv struct {
	address   string
	token     string
	tokenFile string
	client    *api.Client
	logger    *zap.Logger
	container testcontainers.Container
}

// newOpenBaoTestEnv starts an OpenBao dev container and returns a test
// environment with a pre-authenticated client.
func newOpenBaoTestEnv(t *testing.T) *openbaoTestEnv {
	t.Helper()

	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        openbaoImage,
		ExposedPorts: []string{openbaoPort},
		Env: map[string]string{
			"BAO_DEV_ROOT_TOKEN_ID":  openbaoDevToken,
			"BAO_DEV_LISTEN_ADDRESS": "0.0.0.0:8200",
		},
		Cmd:        []string{"server", "-dev"},
		WaitingFor: openbaoStartupWaitStrategy(),
	}

	container, err := startOpenBaoContainer(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, mappedPort, err := openbaoMappedEndpointWithRetry(ctx, container, 0, 0)
	require.NoError(t, err)

	address := fmt.Sprintf("http://%s:%s", host, mappedPort.Port())

	cfg := api.DefaultConfig()
	cfg.Address = address
	cfg.Timeout = 10 * time.Second
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	client.SetToken(openbaoDevToken)

	waitForOpenBao(t, client)

	tokenDir := t.TempDir()
	tokenFile := filepath.Join(tokenDir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(openbaoDevToken), 0o600))

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	return &openbaoTestEnv{
		address:   address,
		token:     openbaoDevToken,
		tokenFile: tokenFile,
		client:    client,
		logger:    logger,
		container: container,
	}
}

// waitForOpenBao polls the health endpoint until OpenBao is ready.
func waitForOpenBao(t *testing.T, client *api.Client) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Sys().Health()
		if err == nil && resp != nil && resp.Initialized && !resp.Sealed {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("OpenBao did not become healthy within timeout")
}

// seedKVv2Secret writes a secret into the KV v2 engine at the given path.
func (e *openbaoTestEnv) seedKVv2Secret(t *testing.T, path string, data map[string]interface{}) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := e.client.KVv2("secret").Put(ctx, path, data)
	require.NoError(t, err, "failed to seed KV v2 secret at %s", path)
}

// seedKVv1Secret writes a secret into a KV v1 engine.
// The KV v1 engine must already be enabled at the given mount.
func (e *openbaoTestEnv) seedKVv1Secret(t *testing.T, mount, path string, data map[string]interface{}) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := e.client.KVv1(mount).Put(ctx, path, data)
	require.NoError(t, err, "failed to seed KV v1 secret at %s/%s", mount, path)
}

// enableKVv1 enables a KV v1 secret engine at the given mount path.
func (e *openbaoTestEnv) enableKVv1(t *testing.T, mount string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := e.client.Sys().MountWithContext(ctx, mount, &api.MountInput{
		Type:    "kv",
		Options: map[string]string{"version": "1"},
	})
	require.NoError(t, err, "failed to enable KV v1 at %s", mount)
}

// verifySecretMetadata asserts the metadata map returned by the broker/provider
// carries the expected provider identifier. Full audit-event verification lives
// in the dedicated US5 audit-device system test; this helper is intentionally
// scoped to metadata contract assertions only.
func verifySecretMetadata(t *testing.T, metadata map[string]string) {
	t.Helper()
	require.Equal(t, "openbao", metadata["provider"])
}

// configureAuditedHeaders registers the three X-Agentkeeper-* headers as
// non-HMAC'd audit fields so tests can inspect raw values in the audit log.
// Must be called after an audit device exists (the device itself is declared
// at container start time via newOpenBaoTestEnvWithFileAudit per T060,
// because OpenBao 2.x disallows API-based audit-device enablement).
func (e *openbaoTestEnv) configureAuditedHeaders(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for _, h := range []string{
		"X-Agentkeeper-Client-ID",
		"X-Agentkeeper-Session-ID",
		"X-Agentkeeper-Correlation-ID",
	} {
		_, err := e.client.Logical().WriteWithContext(ctx,
			"sys/config/auditing/request-headers/"+h,
			map[string]interface{}{"hmac": false},
		)
		require.NoError(t, err, "failed to configure audited header %s", h)
	}
}

// newOpenBaoTestEnvWithFileAudit starts OpenBao in dev mode with a
// pre-declared `file` audit device writing to containerAuditPath.
// Declarative audit-device configuration is required because OpenBao 2.x
// removed API-based enablement for CVE-2025-6000 / CVE-2025-54997.
func newOpenBaoTestEnvWithFileAudit(t *testing.T, containerAuditPath string) *openbaoTestEnv {
	t.Helper()

	hcl := fmt.Sprintf(`audit "file" "file-audit" {
  options = {
    file_path = %q
  }
}
`, containerAuditPath)

	auditConfigPath := "/etc/openbao/audit.hcl"

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        openbaoImage,
		ExposedPorts: []string{openbaoPort},
		Env: map[string]string{
			"BAO_DEV_ROOT_TOKEN_ID":  openbaoDevToken,
			"BAO_DEV_LISTEN_ADDRESS": "0.0.0.0:8200",
		},
		Cmd: []string{"server", "-dev", "-config=" + auditConfigPath},
		Files: []testcontainers.ContainerFile{
			{
				Reader:            strings.NewReader(hcl),
				ContainerFilePath: auditConfigPath,
				FileMode:          0o644,
			},
		},
		WaitingFor: openbaoStartupWaitStrategy(),
	}

	container, err := startOpenBaoContainer(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, mappedPort, err := openbaoMappedEndpointWithRetry(ctx, container, 0, 0)
	require.NoError(t, err)

	address := fmt.Sprintf("http://%s:%s", host, mappedPort.Port())

	cfg := api.DefaultConfig()
	cfg.Address = address
	cfg.Timeout = 10 * time.Second
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	client.SetToken(openbaoDevToken)

	waitForOpenBao(t, client)

	tokenDir := t.TempDir()
	tokenFile := filepath.Join(tokenDir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(openbaoDevToken), 0o600))

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	env := &openbaoTestEnv{
		address:   address,
		token:     openbaoDevToken,
		tokenFile: tokenFile,
		client:    client,
		logger:    logger,
		container: container,
	}
	env.configureAuditedHeaders(t)
	return env
}

// readContainerFile cats a file inside the container and returns its bytes.
// Callers are responsible for providing an absolute path that the container's
// runtime user can read.
func (e *openbaoTestEnv) readContainerFile(t *testing.T, containerPath string) []byte {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	code, reader, err := e.container.Exec(ctx, []string{"cat", containerPath}, tcexec.Multiplexed())
	require.NoError(t, err, "exec cat %s", containerPath)
	data, readErr := io.ReadAll(reader)
	require.NoError(t, readErr, "read audit log stream")
	require.Equalf(t, 0, code, "cat %s exited %d: %s", containerPath, code, string(data))
	return data
}

// parseSecretData unmarshals the raw secret data bytes into a map.
func parseSecretData(t *testing.T, data []byte) map[string]interface{} {
	t.Helper()
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &result))
	return result
}

// kvVersionString maps the pre-FR-090 integer KV version used by legacy
// test helpers onto the nested string schema ("v1" / "v2") introduced
// in contracts/broker-config.md §kv.version. Any other value aborts the
// test: we never want to silently mis-version a fixture.
func kvVersionString(t *testing.T, v int) string {
	t.Helper()
	switch v {
	case 1:
		return "v1"
	case 2:
		return "v2"
	default:
		t.Fatalf("unsupported KV version %d (valid: 1, 2)", v)
		return ""
	}
}

// rsaKeyPair holds a generated RSA key pair in PEM format.
type rsaKeyPair struct {
	PrivatePEM []byte
	PublicPEM  []byte
}

// ecdsaKeyPair holds a generated ECDSA P-256 key pair in PEM format.
type ecdsaKeyPair struct {
	PrivatePEM []byte
	PublicPEM  []byte
}

// generateRSAKeyPair generates a 2048-bit RSA key pair and returns both
// private and public keys in PEM encoding.
func generateRSAKeyPair(t *testing.T) rsaKeyPair {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})

	pubBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	publicPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubBytes,
	})

	return rsaKeyPair{PrivatePEM: privatePEM, PublicPEM: publicPEM}
}

// generateECDSAKeyPair generates an ECDSA P-256 key pair and returns both
// private and public keys in PEM encoding.
func generateECDSAKeyPair(t *testing.T) ecdsaKeyPair {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	der, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: der,
	})

	pubBytes, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	publicPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubBytes,
	})

	return ecdsaKeyPair{PrivatePEM: privatePEM, PublicPEM: publicPEM}
}

// writeKeyFile writes PEM key bytes to a temp file and returns its path.
func writeKeyFile(t *testing.T, keyPEM []byte, name string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, keyPEM, 0o600))
	return path
}

// openbaoNonDevTestEnv extends openbaoTestEnv with the unseal key, used for
// seal/unseal testing. Non-dev mode gives us explicit control over the unseal
// keys (dev mode does not expose them in the container logs).
type openbaoNonDevTestEnv struct {
	*openbaoTestEnv
	unsealKey string
}

// newOpenBaoNonDevTestEnv starts an OpenBao container in server mode (non-dev),
// initializes it with a single unseal key, unseals it, and returns the env.
func newOpenBaoNonDevTestEnv(t *testing.T) *openbaoNonDevTestEnv {
	t.Helper()

	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        openbaoImage,
		ExposedPorts: []string{openbaoPort},
		Env: map[string]string{
			"BAO_LOCAL_CONFIG": `{"storage":{"inmem":{}},"listener":{"tcp":{"address":"0.0.0.0:8200","tls_disable":"true"}},"disable_mlock":true}`,
		},
		Cmd: []string{"server"},
		WaitingFor: wait.ForAll(
			wait.ForLog(openbaoReadyLogLine),
			wait.ForListeningPort(openbaoPort),
		).WithStartupTimeout(openbaoStartupTimeout),
	}

	container, err := startOpenBaoContainer(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, mappedPort, err := openbaoMappedEndpointWithRetry(ctx, container, 0, 0)
	require.NoError(t, err)

	address := fmt.Sprintf("http://%s:%s", host, mappedPort.Port())

	cfg := api.DefaultConfig()
	cfg.Address = address
	cfg.Timeout = 10 * time.Second
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	initResp, err := client.Sys().InitWithContext(ctx, &api.InitRequest{
		SecretShares:    1,
		SecretThreshold: 1,
	})
	require.NoError(t, err)
	require.Len(t, initResp.Keys, 1)

	unsealKey := initResp.Keys[0]
	_, err = client.Sys().UnsealWithContext(ctx, unsealKey)
	require.NoError(t, err)

	client.SetToken(initResp.RootToken)
	waitForOpenBao(t, client)

	err = client.Sys().MountWithContext(ctx, "secret", &api.MountInput{
		Type:    "kv",
		Options: map[string]string{"version": "2"},
	})
	require.NoError(t, err)

	tokenDir := t.TempDir()
	tokenFile := filepath.Join(tokenDir, "token")
	require.NoError(t, os.WriteFile(tokenFile, []byte(initResp.RootToken), 0o600))

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	return &openbaoNonDevTestEnv{
		openbaoTestEnv: &openbaoTestEnv{
			address:   address,
			token:     initResp.RootToken,
			tokenFile: tokenFile,
			client:    client,
			logger:    logger,
			container: container,
		},
		unsealKey: unsealKey,
	}
}

// jwtAuthOpts configures the JWT auth mount in OpenBao.
type jwtAuthOpts struct {
	MountPath     string
	PublicKeyPEM  string
	RoleName      string
	BoundAud      string
	TokenPolicies []string
	TokenTTL      string
}

// createSecretReadPolicy creates a policy that allows reading from the default
// KV v2 secret engine. Returns the policy name.
func (e *openbaoTestEnv) createSecretReadPolicy(t *testing.T, policyName string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rules := `path "secret/*" { capabilities = ["read", "list"] }
path "secret/data/*" { capabilities = ["read", "list"] }
path "secret/metadata/*" { capabilities = ["read", "list"] }`

	err := e.client.Sys().PutPolicyWithContext(ctx, policyName, rules)
	require.NoError(t, err, "failed to create policy %s", policyName)
}

// appRoleAuthOpts configures the AppRole auth mount in OpenBao.
type appRoleAuthOpts struct {
	MountPath     string
	RoleName      string
	TokenPolicies []string
	TokenTTL      string
}

// appRoleCreds holds the file paths for AppRole credentials written to temp files.
type appRoleCreds struct {
	RoleIDFile   string
	SecretIDFile string
}

// enableAppRoleAuth enables the AppRole auth method on the OpenBao test container,
// creates a role with the "secret-reader" policy, fetches the role-id and
// generates a secret-id, and writes both to temp files.
func (e *openbaoTestEnv) enableAppRoleAuth(t *testing.T, opts appRoleAuthOpts) appRoleCreds {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	mountPath := opts.MountPath
	if mountPath == "" {
		mountPath = "approle"
	}

	err := e.client.Sys().EnableAuthWithOptionsWithContext(ctx, mountPath, &api.MountInput{
		Type: "approle",
	})
	require.NoError(t, err, "failed to enable AppRole auth at %s", mountPath)

	e.createSecretReadPolicy(t, "secret-reader")

	policies := opts.TokenPolicies
	if len(policies) == 0 {
		policies = []string{"default"}
	}
	policies = append(policies, "secret-reader")

	tokenTTL := opts.TokenTTL
	if tokenTTL == "" {
		tokenTTL = "1h"
	}

	roleName := opts.RoleName
	if roleName == "" {
		roleName = "test-role"
	}

	_, err = e.client.Logical().WriteWithContext(ctx,
		fmt.Sprintf("auth/%s/role/%s", mountPath, roleName),
		map[string]interface{}{
			"token_policies": policies,
			"token_ttl":      tokenTTL,
		},
	)
	require.NoError(t, err, "failed to create AppRole role %s", roleName)

	roleIDResp, err := e.client.Logical().ReadWithContext(ctx,
		fmt.Sprintf("auth/%s/role/%s/role-id", mountPath, roleName),
	)
	require.NoError(t, err, "failed to read role-id for %s", roleName)
	require.NotNil(t, roleIDResp)
	roleID, ok := roleIDResp.Data["role_id"].(string)
	require.True(t, ok, "role_id is not a string")

	secretIDResp, err := e.client.Logical().WriteWithContext(ctx,
		fmt.Sprintf("auth/%s/role/%s/secret-id", mountPath, roleName),
		nil,
	)
	require.NoError(t, err, "failed to generate secret-id for %s", roleName)
	require.NotNil(t, secretIDResp)
	secretID, ok := secretIDResp.Data["secret_id"].(string)
	require.True(t, ok, "secret_id is not a string")

	dir := t.TempDir()
	roleIDFile := filepath.Join(dir, "role-id")
	require.NoError(t, os.WriteFile(roleIDFile, []byte(roleID), 0o600))

	secretIDFile := filepath.Join(dir, "secret-id")
	require.NoError(t, os.WriteFile(secretIDFile, []byte(secretID), 0o600))

	return appRoleCreds{
		RoleIDFile:   roleIDFile,
		SecretIDFile: secretIDFile,
	}
}

// enableJWTAuth enables the JWT auth method on the OpenBao test container,
// configures it with the provided public key, and creates a role.
// It also creates a "secret-reader" policy granting KV read access
// and assigns it to the role alongside any extra policies from opts.
func (e *openbaoTestEnv) enableJWTAuth(t *testing.T, opts jwtAuthOpts) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	mountPath := opts.MountPath
	if mountPath == "" {
		mountPath = "jwt"
	}

	err := e.client.Sys().EnableAuthWithOptionsWithContext(ctx, mountPath, &api.MountInput{
		Type: "jwt",
	})
	require.NoError(t, err, "failed to enable JWT auth at %s", mountPath)

	_, err = e.client.Logical().WriteWithContext(ctx,
		fmt.Sprintf("auth/%s/config", mountPath),
		map[string]interface{}{
			"jwt_validation_pubkeys": []string{opts.PublicKeyPEM},
		},
	)
	require.NoError(t, err, "failed to configure JWT auth")

	e.createSecretReadPolicy(t, "secret-reader")

	policies := opts.TokenPolicies
	if len(policies) == 0 {
		policies = []string{"default"}
	}
	policies = append(policies, "secret-reader")

	tokenTTL := opts.TokenTTL
	if tokenTTL == "" {
		tokenTTL = "1h"
	}

	roleName := opts.RoleName
	if roleName == "" {
		roleName = "test-role"
	}

	_, err = e.client.Logical().WriteWithContext(ctx,
		fmt.Sprintf("auth/%s/role/%s", mountPath, roleName),
		map[string]interface{}{
			"role_type":       "jwt",
			"bound_audiences": []string{opts.BoundAud},
			"user_claim":      "sub",
			"token_policies":  policies,
			"token_ttl":       tokenTTL,
		},
	)
	require.NoError(t, err, "failed to create JWT auth role %s", roleName)
}
