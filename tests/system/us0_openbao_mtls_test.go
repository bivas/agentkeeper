//go:build system

package system

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/openbao"
)

// TestMTLS_CertPresented_FirstHealthProbeSucceeds and
// TestMTLS_CertAbsent_FirstHealthProbeFails (Phase 17c / T292a,
// CISO binding C1 criterion #3 from AGE-358) close the CISO gap
// that `ConfigureTLS` was never exercised on the wire: prior
// coverage only asserted the PEM loaded from disk, which did NOT
// prove the client cert ever left the broker's socket.
//
// Both sub-tests target the same mTLS-fronted OpenBao fixture:
// server mode with `tls_require_and_verify_client_cert = true` on the
// TCP listener, so any socket that fails to present a CA-signed client
// cert is rejected during the TLS handshake (before the HTTP layer
// sees the first byte).
//
//   - Positive: provider client loads the CA-signed client cert pair
//     → handshake completes → /sys/health returns Healthy=true.
//   - Negative: provider client omits the client cert entirely → the
//     server rejects the handshake → /sys/health returns
//     Healthy=false with FR-060 Reason="server unreachable" (NOT
//     "server sealed" — cross-verifies H3 classification at the
//     system layer per tasks §Phase 17c T292a).
//
// Wire-level evidence comes from `tls_require_and_verify_client_cert`
// — it is the server itself (not a test assertion) that rejects the
// socket when no client cert is presented. A handshake completion
// therefore proves the cert was transmitted on the wire; a handshake
// rejection proves it was not.

// mtlsCA bundles an RSA CA key + certificate so the test can mint
// both server and client certificates from the same trust anchor.
type mtlsCA struct {
	cert    *x509.Certificate
	key     *rsa.PrivateKey
	certPEM []byte
}

// generateMTLSTestCA mints a short-lived RSA-2048 self-signed CA
// used by the mTLS fixture. Serial numbers are deterministic within
// the test scope; lifetime is 24h which is well outside any test run.
func generateMTLSTestCA(t *testing.T) *mtlsCA {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			CommonName:   "Agentkeeper mTLS Test CA",
			Organization: []string{"Agentkeeper Test"},
		},
		NotBefore:             time.Now().Add(-1 * time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	parsed, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return &mtlsCA{cert: parsed, key: key, certPEM: certPEM}
}

// mintCertForExtKeyUsage is the shared cert minting path for the mTLS
// fixture; the caller supplies the Subject CN, the ExtKeyUsage (Server
// or Client auth), and optional SAN entries.
func (ca *mtlsCA) mintCertForExtKeyUsage(
	t *testing.T,
	serial int64,
	commonName string,
	usage x509.ExtKeyUsage,
	dnsNames []string,
	ipAddresses []net.IP,
) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    time.Now().Add(-1 * time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{usage},
		DNSNames:     dnsNames,
		IPAddresses:  ipAddresses,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	require.NoError(t, err)

	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	})
	return certPEM, keyPEM
}

// mtlsEnv holds the mTLS OpenBao fixture together with the on-disk
// cert paths the broker needs to connect (or fail to connect).
type mtlsEnv struct {
	address        string
	caFile         string
	clientCertFile string
	clientKeyFile  string
	rootToken      string
	logger         *zap.Logger
}

// newOpenBaoMTLSTestEnv starts an OpenBao server configured with a
// mandatory-client-cert TLS listener, initializes and unseals it, and
// enables the default KV v2 mount at `secret`. Returns the broker-side
// TLS material (CA + client cert pair) plus the root token so the
// caller can attach it to an api.Client and drive a /sys/health probe.
//
// The server cert carries `localhost`, `127.0.0.1`, and `0.0.0.0` as
// SANs so most Docker-host resolutions (macOS, Linux, colima) see a
// valid certificate; where that doesn't hold, the caller's api.Client
// flips `Insecure=true` to skip server-cert verification — it is the
// *client* cert presentation that this test pins, not the server-cert
// chain (the negative test proves the server rejects sockets with no
// client cert, which is the wire-level evidence criterion #3 demands).
func newOpenBaoMTLSTestEnv(t *testing.T) *mtlsEnv {
	t.Helper()

	ca := generateMTLSTestCA(t)
	serverCertPEM, serverKeyPEM := ca.mintCertForExtKeyUsage(
		t,
		2,
		"openbao-mtls-test-server",
		x509.ExtKeyUsageServerAuth,
		[]string{"localhost", "openbao-mtls"},
		[]net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("0.0.0.0"), net.ParseIP("::1")},
	)
	clientCertPEM, clientKeyPEM := ca.mintCertForExtKeyUsage(
		t,
		3,
		"agentkeeper-broker-mtls-client",
		x509.ExtKeyUsageClientAuth,
		nil,
		nil,
	)

	// All TLS material lives directly under /etc/openbao/ (no nested
	// sub-directory). testcontainers' ContainerFile writer copies a
	// single file per entry via a tar stream and does NOT guarantee
	// intermediate directory creation across all Docker backends; the
	// existing file-audit helper (`newOpenBaoTestEnvWithFileAudit`)
	// places its HCL at `/etc/openbao/audit.hcl` for the same reason.
	const (
		serverCertPath = "/etc/openbao/server.crt"
		serverKeyPath  = "/etc/openbao/server.key"
		caCertPath     = "/etc/openbao/ca.crt"
		configPath     = "/etc/openbao/config.hcl"
	)

	configHCL := fmt.Sprintf(`listener "tcp" {
  address                            = "0.0.0.0:8200"
  tls_cert_file                      = %q
  tls_key_file                       = %q
  tls_client_ca_file                 = %q
  tls_require_and_verify_client_cert = "true"
}

storage "inmem" {}

disable_mlock = true
`, serverCertPath, serverKeyPath, caCertPath)

	ctx := context.Background()
	req := testcontainers.ContainerRequest{
		Image:        openbaoImage,
		ExposedPorts: []string{openbaoPort},
		Cmd:          []string{"server", "-config=" + configPath},
		Files: []testcontainers.ContainerFile{
			// File mode 0o644 (world-readable) is required because the
			// OpenBao image's docker-entrypoint.sh drops privileges
			// from root to the `openbao` user (uid=100) before
			// exec'ing `bao server`. ContainerFile entries are
			// streamed in as root, so anything stricter than 0o644
			// would leave the server key unreadable by the
			// de-privileged process and fail startup with
			// `permission denied`. This fixture is test-only —
			// permissive modes have no production impact.
			{
				Reader:            strings.NewReader(string(serverCertPEM)),
				ContainerFilePath: serverCertPath,
				FileMode:          0o644,
			},
			{
				Reader:            strings.NewReader(string(serverKeyPEM)),
				ContainerFilePath: serverKeyPath,
				FileMode:          0o644,
			},
			{
				Reader:            strings.NewReader(string(ca.certPEM)),
				ContainerFilePath: caCertPath,
				FileMode:          0o644,
			},
			{
				Reader:            strings.NewReader(configHCL),
				ContainerFilePath: configPath,
				FileMode:          0o644,
			},
		},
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
	address := fmt.Sprintf("https://%s:%s", host, mappedPort.Port())

	dir := t.TempDir()
	caFile := filepath.Join(dir, "ca.crt")
	require.NoError(t, os.WriteFile(caFile, ca.certPEM, 0o600))
	clientCertFile := filepath.Join(dir, "client.crt")
	require.NoError(t, os.WriteFile(clientCertFile, clientCertPEM, 0o600))
	clientKeyFile := filepath.Join(dir, "client.key")
	require.NoError(t, os.WriteFile(clientKeyFile, clientKeyPEM, 0o600))

	// Build an admin api.Client that presents the client cert so we
	// can initialize + unseal OpenBao over the mTLS socket. Server
	// cert verification is intentionally skipped — the wire-level
	// evidence lives on the *client* cert (the server's tls_require_
	// and_verify_client_cert gate is the oracle), and the SAN set we
	// can bake into the server cert cannot cover every possible
	// testcontainers-resolved Docker host (DinD in particular).
	adminCfg := api.DefaultConfig()
	adminCfg.Address = address
	adminCfg.Timeout = 10 * time.Second
	require.NoError(t, adminCfg.ConfigureTLS(&api.TLSConfig{
		CACert:     caFile,
		ClientCert: clientCertFile,
		ClientKey:  clientKeyFile,
		Insecure:   true,
	}))
	admin, err := api.NewClient(adminCfg)
	require.NoError(t, err)

	initCtx, initCancel := context.WithTimeout(ctx, 30*time.Second)
	defer initCancel()

	initResp, err := admin.Sys().InitWithContext(initCtx, &api.InitRequest{
		SecretShares:    1,
		SecretThreshold: 1,
	})
	require.NoError(t, err, "mTLS OpenBao init must succeed via client cert")
	require.Len(t, initResp.Keys, 1)

	_, err = admin.Sys().UnsealWithContext(initCtx, initResp.Keys[0])
	require.NoError(t, err)

	admin.SetToken(initResp.RootToken)
	require.NoError(t, admin.Sys().MountWithContext(initCtx, "secret", &api.MountInput{
		Type:    "kv",
		Options: map[string]string{"version": "2"},
	}), "enabling KV v2 at secret/ over mTLS")

	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	return &mtlsEnv{
		address:        address,
		caFile:         caFile,
		clientCertFile: clientCertFile,
		clientKeyFile:  clientKeyFile,
		rootToken:      initResp.RootToken,
		logger:         logger,
	}
}

// newMTLSProbeClient builds an api.Client pointed at the mTLS fixture
// with or without the client cert pair. When clientCert/clientKey are
// empty strings, the resulting client will negotiate TLS without
// presenting a client cert — which is the negative-path wire
// evidence the server-side tls_require_and_verify_client_cert gate
// must reject.
func newMTLSProbeClient(t *testing.T, env *mtlsEnv, clientCert, clientKey string) *api.Client {
	t.Helper()
	cfg := api.DefaultConfig()
	cfg.Address = env.address
	cfg.Timeout = 10 * time.Second
	cfg.MaxRetries = 0
	require.NoError(t, cfg.ConfigureTLS(&api.TLSConfig{
		CACert:     env.caFile,
		ClientCert: clientCert,
		ClientKey:  clientKey,
		Insecure:   true,
	}))
	client, err := api.NewClient(cfg)
	require.NoError(t, err)
	return client
}

// TestMTLS_CertPresented_FirstHealthProbeSucceeds (Phase 17c / T292a /
// CISO C1 criterion #3 — positive half) proves the mTLS client cert
// IS presented on the wire: the OpenBao listener is configured with
// `tls_require_and_verify_client_cert = true`, so the handshake would
// be rejected if the cert were not actually transmitted. A
// Healthy=true outcome from the provider's first /sys/health probe
// therefore cannot be explained by anything other than a completed
// client-cert handshake.
//
// NewProviderForSystemTest is used (system-build-tag-only backdoor)
// to bypass Login bootstrap so the probe reaches /sys/health on the
// first outbound call — the assertion is scoped to the mTLS wire
// contract, not the auth-method code path.
func TestMTLS_CertPresented_FirstHealthProbeSucceeds(t *testing.T) {
	env := newOpenBaoMTLSTestEnv(t)

	client := newMTLSProbeClient(t, env, env.clientCertFile, env.clientKeyFile)
	client.SetToken(env.rootToken)

	provider := openbao.NewProviderForSystemTest(client, 2, "secret", "", env.logger)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	status := provider.HealthWithContext(ctx)
	require.Truef(t, status.Healthy,
		"first /sys/health probe MUST succeed when broker presents a CA-signed client cert; reason=%q",
		status.Reason)
	assert.Empty(t, status.Reason,
		"healthy probe must carry an empty reason per FR-060 Table A/B happy path")
}

// TestMTLS_CertAbsent_FirstHealthProbeFails (Phase 17c / T292a / CISO
// C1 criterion #3 — negative half AND H3 regression guard) proves the
// converse: when the broker omits the client cert entirely, the
// OpenBao listener rejects the TLS handshake before any HTTP layer
// sees the first byte. The `*api.ResponseError` error path is NOT
// reached (no HTTP status is ever returned), so the FR-060 Table A
// "any other non-200 → server unreachable" row fires via the
// fall-through branch in mapHealthReason — NOT the Sealed branch at
// `if resp.Sealed`. This cross-verifies Phase 17e's deletion of the
// `case http.StatusServiceUnavailable: return "server sealed"` line
// (H3 regression): a rejected TLS handshake MUST surface as "server
// unreachable", never "server sealed".
func TestMTLS_CertAbsent_FirstHealthProbeFails(t *testing.T) {
	env := newOpenBaoMTLSTestEnv(t)

	client := newMTLSProbeClient(t, env, "", "")
	// No token set — TLS rejection happens before any HTTP request is
	// framed, so setting the token would make no difference. Leaving
	// it empty keeps the test's semantic focus on the client-cert
	// wire gate.

	provider := openbao.NewProviderForSystemTest(client, 2, "", "", env.logger)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	status := provider.HealthWithContext(ctx)
	require.Falsef(t, status.Healthy,
		"first /sys/health probe MUST fail when broker omits the mTLS client cert; reason=%q",
		status.Reason)
	assert.Equalf(t, "server unreachable", status.Reason,
		"rejected mTLS handshake MUST map to FR-060 \"server unreachable\" — NOT \"server sealed\" (H3 regression guard)")
}
