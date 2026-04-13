//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS6_RemoveClient_SoftDeleteDeniesAuthButStillRetrievable(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "deletable-bot")

	// Grant a path rule so we can test auth denial after delete
	resp := env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
		"pattern":   "secrets/*",
		"createdBy": "operator-001",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	// Confirm authorization works before delete
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "secrets/db-password",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	authz := decodeBody[adminAuthzResp](t, resp)
	assert.True(t, authz.Allowed, "should be allowed before deletion")

	// Soft-delete the client
	resp = env.del(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Authorization is now denied
	resp = env.postJSON(t, "/v1/authorize", map[string]interface{}{
		"clientId": client.ID,
		"path":     "secrets/db-password",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)
	authz = decodeBody[adminAuthzResp](t, resp)
	assert.False(t, authz.Allowed)
	assert.Contains(t, authz.Reason, "client not active")

	// Client is still retrievable via GET with deleted status
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	profile := decodeBody[adminProfileResp](t, resp)
	assert.Equal(t, "deleted", profile.Status)
	require.NotNil(t, profile.DeletedAt, "deletedAt should be set")

	// Verify audit event
	events := env.auditEvents(t)
	evt := findAuditEvent(events, "client.delete", client.ID)
	require.NotNil(t, evt, "expected client.delete audit event")
	assert.Equal(t, "success", evt.Result.Status)
}
