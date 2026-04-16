//go:build system

package system

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"
)

const (
	openbaoImage    = "quay.io/openbao/openbao:latest"
	openbaoPort     = "8200/tcp"
	openbaoDevToken = "test-root-token"
)

// openbaoTestEnv holds the infrastructure for OpenBao system tests.
type openbaoTestEnv struct {
	address   string
	token     string
	tokenFile string
	client    *api.Client
	logger    *zap.Logger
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
		Cmd: []string{"server", "-dev"},
		WaitingFor: wait.ForHTTP("/v1/sys/health").WithPort("8200").WithStatusCodeMatcher(func(status int) bool {
			return status == http.StatusOK
		}),
	}

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, err := container.Host(ctx)
	require.NoError(t, err)

	mappedPort, err := container.MappedPort(ctx, "8200")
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

// verifyAuditEvent is a placeholder for audit event verification.
// Full audit integration is tested in later phases. Here we verify the
// provider returns the correct metadata.
func verifySecretMetadata(t *testing.T, metadata map[string]string) {
	t.Helper()
	require.Equal(t, "openbao", metadata["provider"])
}

// parseSecretData unmarshals the raw secret data bytes into a map.
func parseSecretData(t *testing.T, data []byte) map[string]interface{} {
	t.Helper()
	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &result))
	return result
}
