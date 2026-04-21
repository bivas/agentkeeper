//go:build system

package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricNoop "go.opentelemetry.io/otel/metric/noop"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	sessionclient "github.com/bivas/agentkeeper/internal/broker/client/session"
	brokeridentity "github.com/bivas/agentkeeper/internal/broker/identity"
	brokersvc "github.com/bivas/agentkeeper/internal/broker/service"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestUS5_KeyStoredAsHashOnly(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-hash-storage")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	rawKey := keyResp.Key
	hexBody := rawKey[4:]
	h := sha256.Sum256([]byte(hexBody))
	expectedHash := hex.EncodeToString(h[:])

	var storedHash string
	err := env.sessionPool.QueryRow(context.Background(),
		"SELECT key_hash FROM api_keys WHERE id = $1", keyResp.ID,
	).Scan(&storedHash)
	require.NoError(t, err, "should find key in DB")

	assert.Equal(t, expectedHash, storedHash, "stored hash should be SHA-256 of hex body")

	var count int
	err = env.sessionPool.QueryRow(context.Background(),
		"SELECT COUNT(*) FROM api_keys WHERE key_hash = $1", hexBody,
	).Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 0, count, "plaintext hex body should not be stored as hash")
}

func TestUS5_PlaintextNeverStoredInDB(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-no-plaintext")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	plaintext := keyResp.Key

	rows, err := env.sessionPool.Query(context.Background(),
		"SELECT key_hash, key_prefix FROM api_keys WHERE id = $1", keyResp.ID,
	)
	require.NoError(t, err)
	defer rows.Close()

	for rows.Next() {
		var keyHash, keyPrefix string
		require.NoError(t, rows.Scan(&keyHash, &keyPrefix))

		assert.NotEqual(t, plaintext, keyHash, "plaintext must not be stored in key_hash")
		assert.NotEqual(t, plaintext, keyPrefix, "plaintext must not be stored in key_prefix")
		assert.NotContains(t, keyHash, "agk_", "key_hash must not contain raw key prefix")
	}
}

func TestUS5_ResolveNonExistentAndRevoked_IdenticalError_SC007(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-error-uniformity")

	// Resolve a non-existent key
	nonExistentResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL,
		"agk_aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		http.StatusNotFound)
	nonExistentErr := decodeAPIKeyError(t, nonExistentResp)

	// Create and revoke a key, then try to resolve
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)
	sessionRevokeAPIKey(t, env.sessionURL, keyResp.ID)

	revokedResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL, keyResp.Key, http.StatusNotFound)
	revokedErr := decodeAPIKeyError(t, revokedResp)

	assert.Equal(t, nonExistentErr.Error, revokedErr.Error,
		"SC-007: error code for non-existent and revoked keys must be identical")
	assert.Equal(t, nonExistentErr.Message, revokedErr.Message,
		"SC-007: error message for non-existent and revoked keys must be identical")

	assert.Equal(t, "key_not_found", nonExistentErr.Error)
}

func TestUS5_ResolveExpiredKey_SameError(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-expired-error")

	shortExpiry := time.Now().UTC().Add(2 * time.Second).Format(time.RFC3339)
	keyResp := sessionCreateAPIKeyWithExpiry(t, env.sessionURL, clientID, &shortExpiry)

	time.Sleep(3 * time.Second)

	expiredResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL, keyResp.Key, http.StatusNotFound)
	expiredErr := decodeAPIKeyError(t, expiredResp)

	nonExistentResp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL,
		"agk_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		http.StatusNotFound)
	nonExistentErr := decodeAPIKeyError(t, nonExistentResp)

	assert.Equal(t, expiredErr.Error, nonExistentErr.Error,
		"FR-018: expired key error must be identical to non-existent")
	assert.Equal(t, expiredErr.Message, nonExistentErr.Message,
		"FR-018: expired key message must be identical to non-existent")
}

func TestUS5_KeyPrefix_CorrectExtraction(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-prefix")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	rawKey := keyResp.Key
	require.True(t, len(rawKey) > 12, "key should be longer than 12 chars")

	expectedPrefix := rawKey[4:12]
	assert.Equal(t, expectedPrefix, keyResp.KeyPrefix,
		"key_prefix should be chars 4-12 of the raw key (first 8 hex chars after agk_)")
}

func TestUS5_KeyRedactedInLogs(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-log-redaction")
	_, credSecret := sessionProvisionCredentials(t, env.sessionURL, clientID)
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	rawKey := keyResp.Key
	hexBody := rawKey[4:]

	core, logs := observer.New(zapcore.DebugLevel)
	logger := zap.New(core)

	auditDir := t.TempDir()
	brokerAuditor, err := audit.NewFileAuditor(audit.Config{
		OutputDir: auditDir, MaxFileSize: 1 << 30, FsyncPerEvent: true,
	}, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = brokerAuditor.Close(context.Background()) }()

	brokerAuditEmitter := brokersvc.NewAuditEmitter(brokerAuditor, logger, metricNoop.Meter{})
	t.Cleanup(brokerAuditEmitter.Stop)
	sessionValidator := sessionclient.NewClient(env.sessionURL, 5*time.Second, logger, traceNoop.Tracer{}, metricNoop.Meter{})

	idsCfg := brokeridentity.Config{
		RevalidationInterval: 50 * time.Millisecond,
		SessionTTL:           5 * time.Minute,
		RotationThreshold:    0.8,
	}

	identitySrc, err := brokeridentity.NewCallerIdentitySource(
		rawKey, sessionValidator, credSecret, idsCfg,
		logger, traceNoop.Tracer{}, metricNoop.Meter{}, brokerAuditEmitter,
	)
	require.NoError(t, err)
	defer func() { _ = identitySrc.Close() }()

	time.Sleep(200 * time.Millisecond)

	var prefixFound bool
	for _, entry := range logs.All() {
		msg := entry.Message
		assert.NotContains(t, msg, hexBody, "raw key hex body must not appear in log message %q", msg)
		assert.NotContains(t, msg, rawKey, "raw key must not appear in log message %q", msg)

		for _, f := range entry.Context {
			if f.Type == zapcore.StringType {
				assert.NotEqual(t, hexBody, f.String, "raw hex body must not be in log field %q", f.Key)
				assert.NotEqual(t, rawKey, f.String, "raw key must not be in log field %q", f.Key)
			}
			if f.Key == "key_prefix" && f.Type == zapcore.StringType {
				prefixFound = true
				assert.True(t, len(f.String) <= 12,
					"key_prefix should be short, not the full key")
				assert.False(t, strings.Contains(f.String, hexBody),
					"key_prefix must not contain full hex body")
			}
		}
	}
	assert.True(t, prefixFound, "at least one log entry should contain key_prefix field")
}

func TestUS5_KeyHash_Deterministic(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us5-hash-determinism")
	keyResp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	hexBody := keyResp.Key[4:]
	h1 := sha256.Sum256([]byte(hexBody))
	h2 := sha256.Sum256([]byte(hexBody))

	assert.Equal(t, hex.EncodeToString(h1[:]), hex.EncodeToString(h2[:]),
		"SHA-256 hash should be deterministic")

	resolved := sessionResolveAPIKey(t, env.sessionURL, keyResp.Key)
	assert.Equal(t, clientID, resolved.ClientID)
}
