//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS2_PathRules_GrantQueryRevoke(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "path-rules-bot")

	// Grant an exact path rule
	resp := env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/db-password",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	exactRule := decodeBody[adminPathRule](t, resp)
	assert.NotEmpty(t, exactRule.ID)
	assert.Equal(t, client.ID, exactRule.ClientID)
	assert.Equal(t, "payments/db-password", exactRule.Pattern)
	assert.Equal(t, "exact", exactRule.PatternType)
	assert.Equal(t, "allow", exactRule.Effect)

	// Grant a wildcard path rule
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/*",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	wildcardRule := decodeBody[adminPathRule](t, resp)
	assert.Equal(t, "prefix_wildcard", wildcardRule.PatternType)

	// Verify both rules appear on the client profile
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	profile := decodeBody[adminProfileResp](t, resp)
	assert.Len(t, profile.PathRules, 2)

	// Revoke the exact rule
	resp = env.del(t, fmt.Sprintf("/v1/clients/%s/path-rules/%s", client.ID, exactRule.ID))
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Verify only the wildcard rule remains
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	profile = decodeBody[adminProfileResp](t, resp)
	require.Len(t, profile.PathRules, 1)
	assert.Equal(t, wildcardRule.ID, profile.PathRules[0].ID)

	// Verify audit events for grant and revoke
	events := env.auditEvents(t)
	grantEvents := countAuditEvents(events, "client.path.grant")
	assert.Equal(t, 2, grantEvents, "expected 2 grant audit events")

	revokeEvt := findAuditEvent(events, "client.path.revoke", client.ID)
	require.NotNil(t, revokeEvt, "expected client.path.revoke audit event")
	assert.Equal(t, "success", revokeEvt.Result.Status)
}

// T135: US2-AC4: Grant duplicate path pattern → 409
func TestUS2_PathRules_DuplicatePattern_Returns409(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "dup-pattern-bot")

	resp := env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/db-password",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	resp.Body.Close()

	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/db-password",
		"createdBy": "operator-001",
	})
	assert.Equal(t, http.StatusConflict, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "conflict", errResp.Error)
}

// T127: Revoke path rule from deleted client → 422
func TestUS2_PathRules_RevokeFromDeletedClient_Returns422(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "revoke-deleted-bot")

	// Grant a path rule
	resp := env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "payments/db-password",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	rule := decodeBody[adminPathRule](t, resp)

	// Soft-delete the client
	resp = env.del(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Attempt to revoke the path rule from the deleted client → 422
	resp = env.del(t, fmt.Sprintf("/v1/clients/%s/path-rules/%s", client.ID, rule.ID))
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "client_not_active", errResp.Error)
}
