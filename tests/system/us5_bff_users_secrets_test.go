//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type bffAPIKeyCreatedResp struct {
	ID        string  `json:"id"`
	ClientID  string  `json:"clientId"`
	Key       string  `json:"key"`
	KeyPrefix string  `json:"keyPrefix"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"createdAt"`
	ExpiresAt *string `json:"expiresAt,omitempty"`
}

type bffCredentialCreatedResp struct {
	CredentialID string `json:"credentialId"`
	ClientID     string `json:"clientId"`
	Secret       string `json:"secret"`
	CreatedAt    string `json:"createdAt"`
}

// TestUS5_BFFUsersSecrets verifies one-time secret return, log/audit redaction,
// and paired revoke audit (SC-003/004, FR-013).
func TestUS5_BFFUsersSecrets(t *testing.T) {
	const (
		operatorName  = "Eve Operator"
		operatorEmail = "eve@example.com"
	)

	akEnv := setupSessionAPIKeyTestEnv(t)
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)
	router := setupBFFUsersRouter(t, akEnv.adminURL, akEnv.sessionURL, akEnv.auditDir, identity.DevConfig{Enabled: false}, logger)

	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	env := &bffUsersTestEnv{
		adminURL:    akEnv.adminURL,
		sessionURL:  akEnv.sessionURL,
		bffURL:      srv.URL,
		auditDir:    akEnv.auditDir,
		adminPool:   akEnv.adminPool,
		sessionPool: akEnv.sessionPool,
	}

	client := createBFFUsersTestClient(t, env, "bff-us5-secrets")

	keyResp := env.postJSONWithOperator(t, "/api/users/"+client.ID+"/api-keys", map[string]interface{}{}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, keyResp.StatusCode)
	createdKey := decodeBody[bffAPIKeyCreatedResp](t, keyResp)
	require.NotEmpty(t, createdKey.Key)
	require.NotEmpty(t, createdKey.ID)
	require.NotEmpty(t, createdKey.KeyPrefix)

	credResp := env.postJSONWithOperator(t, "/api/users/"+client.ID+"/credentials", map[string]interface{}{}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, credResp.StatusCode)
	createdCred := decodeBody[bffCredentialCreatedResp](t, credResp)
	require.NotEmpty(t, createdCred.Secret)
	require.NotEmpty(t, createdCred.CredentialID)

	time.Sleep(200 * time.Millisecond)
	afterCreate := readAuditEventsFromDir(t, env.auditDir)

	intentKeyCreate := findLatestAuditEventBySourceAction(afterCreate, "dashboard-api", "api_key.create")
	require.NotNil(t, intentKeyCreate, "expected dashboard-api api_key.create intent")
	assert.Equal(t, audit.TargetTypeAPIKey, intentKeyCreate.Target.Type)
	assert.Equal(t, createdKey.ID, intentKeyCreate.Target.ID)
	assert.Equal(t, createdKey.KeyPrefix, intentKeyCreate.Metadata["prefix"])
	assertAuditNeverContains(t, afterCreate, createdKey.Key)

	intentCredCreate := findLatestAuditEventBySourceAction(afterCreate, "dashboard-api", "credential.create")
	require.NotNil(t, intentCredCreate, "expected dashboard-api credential.create intent")
	assert.Equal(t, audit.TargetTypeClient, intentCredCreate.Target.Type)
	assert.Equal(t, client.ID, intentCredCreate.Target.ID)
	assert.Equal(t, createdCred.CredentialID, intentCredCreate.Metadata["credential_id"])
	assertAuditNeverContains(t, afterCreate, createdCred.Secret)

	assertLogsNeverContain(t, logs.All(), createdKey.Key, createdCred.Secret)
	assertAuditFilesNeverContain(t, env.auditDir, createdKey.Key, createdCred.Secret)

	beforeRevoke := env.auditEventCount(t)
	revokeResp := env.deleteWithOperator(t, "/api/users/"+client.ID+"/api-keys/"+createdKey.ID, operatorName, operatorEmail)
	require.Equal(t, http.StatusNoContent, revokeResp.StatusCode)
	drainResponseBody(t, revokeResp)

	time.Sleep(200 * time.Millisecond)
	afterRevoke := readAuditEventsFromDir(t, env.auditDir)
	require.Greater(t, len(afterRevoke), beforeRevoke, "revoke should emit audit events")

	intentRevoke := findLatestAuditEventBySourceAction(afterRevoke, "dashboard-api", "api_key.revoke")
	require.NotNil(t, intentRevoke, "expected dashboard-api api_key.revoke intent")
	assert.Equal(t, createdKey.ID, intentRevoke.Target.ID)
	assert.Equal(t, audit.ResultStatusSuccess, intentRevoke.Result.Status)
	assertAuditNeverContains(t, afterRevoke, createdKey.Key)
}

func assertAuditNeverContains(t *testing.T, events []audit.Event, secret string) {
	t.Helper()
	for _, evt := range events {
		raw, err := json.Marshal(evt)
		require.NoError(t, err)
		assert.NotContains(t, string(raw), secret, "audit event %s must not contain raw secret", evt.Action)
	}
}

func assertLogsNeverContain(t *testing.T, entries []observer.LoggedEntry, secrets ...string) {
	t.Helper()
	for _, entry := range entries {
		for _, field := range entry.Context {
			val := field.String
			if field.Type == zapcore.ByteStringType {
				val = string(field.Interface.([]byte))
			}
			for _, secret := range secrets {
				assert.NotContains(t, val, secret, "log field %q must not contain raw secret", field.Key)
			}
		}
	}
}

func assertAuditFilesNeverContain(t *testing.T, auditDir string, secrets ...string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(auditDir, "audit-*.jsonl"))
	require.NoError(t, err)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		content := string(raw)
		for _, secret := range secrets {
			assert.NotContains(t, content, secret, "audit file %s must not contain raw secret", f)
		}
	}
}
