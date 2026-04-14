//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS4_RoleAssignment_AssignIdempotentRevoke(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "role-assign-bot")

	// Create a custom role
	resp := env.postJSON(t, "/v1/roles", map[string]interface{}{
		"name": "deployer",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	role := decodeBody[adminRoleResp](t, resp)

	// Assign role to client
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
		"roleId":     role.ID,
		"assignedBy": "operator-001",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assignment := decodeBody[adminAssignRoleResp](t, resp)
	assert.Equal(t, client.ID, assignment.ClientID)
	assert.Equal(t, role.ID, assignment.RoleID)

	// Re-assign same role (idempotent) → should succeed
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
		"roleId":     role.ID,
		"assignedBy": "operator-001",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Verify role appears on profile
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	profile := decodeBody[adminProfileResp](t, resp)
	require.Len(t, profile.Roles, 1)
	assert.Equal(t, "deployer", profile.Roles[0].Name)

	// Revoke the role
	resp = env.del(t, fmt.Sprintf("/v1/clients/%s/roles/%s", client.ID, role.ID))
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Verify role no longer on profile
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	profile = decodeBody[adminProfileResp](t, resp)
	assert.Empty(t, profile.Roles)

	// Verify audit events
	events := env.auditEvents(t)
	assignEvents := countAuditEvents(events, "client.role.assign")
	assert.GreaterOrEqual(t, assignEvents, 2, "expected at least 2 assign audit events (original + idempotent)")

	revokeEvt := findAuditEvent(events, "client.role.revoke", client.ID)
	require.NotNil(t, revokeEvt, "expected client.role.revoke audit event")
	assert.Equal(t, "success", revokeEvt.Result.Status)
}

// T136: US4-AC4: Assign role to deleted client → 422
func TestUS4_RoleAssignment_AssignToDeletedClient_Returns422(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "deleted-assign-bot")

	resp := env.postJSON(t, "/v1/roles", map[string]interface{}{
		"name": "temp-role",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	role := decodeBody[adminRoleResp](t, resp)

	// Soft-delete the client
	resp = env.del(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Assign role to the deleted client → 422
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
		"roleId":     role.ID,
		"assignedBy": "operator-001",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "client_not_active", errResp.Error)
}
