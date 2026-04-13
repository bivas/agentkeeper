//go:build system

package system

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS3_Authorization_ExactPrefixDenyAndSoftDelete(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "authz-bot")

	// Grant exact rule
	resp := env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/db-password",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	// Grant wildcard rule
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/*",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	// Exact match → allowed
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "payments/db-password",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	authz := decodeBody[adminAuthzResp](t, resp)
	assert.True(t, authz.Allowed)
	require.NotNil(t, authz.MatchedRule)
	assert.Equal(t, "exact", authz.MatchedRule.PatternType)

	// Prefix match → allowed
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "payments/api-key",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	authz = decodeBody[adminAuthzResp](t, resp)
	assert.True(t, authz.Allowed)
	require.NotNil(t, authz.MatchedRule)
	assert.Equal(t, "prefix_wildcard", authz.MatchedRule.PatternType)

	// No match → denied
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "infra/ssh-key",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	authz = decodeBody[adminAuthzResp](t, resp)
	assert.False(t, authz.Allowed)
	assert.Contains(t, authz.Reason, "no matching rule")

	// Soft-delete client
	resp = env.del(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Authorization after delete → denied (client not active)
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "payments/db-password",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	authz = decodeBody[adminAuthzResp](t, resp)
	assert.False(t, authz.Allowed)
	assert.Contains(t, authz.Reason, "client not active")
}

// T096: Non-allow effect rule inserted via SQL should result in denial.
func TestUS3_Authorization_NonAllowEffectDenied(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "authz-effect-bot")

	ruleID := uuid.New()
	_, err := env.pool.Exec(context.Background(),
		`INSERT INTO path_rules (id, client_id, pattern, pattern_type, effect, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		ruleID, client.ID, "secrets/api-key", "exact", "deny", "test-operator",
	)
	require.NoError(t, err)

	resp := env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "secrets/api-key",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	authz := decodeBody[adminAuthzResp](t, resp)
	assert.False(t, authz.Allowed, "rule with 'deny' effect should not grant access")
	assert.Contains(t, authz.Reason, "no matching rule")
}
