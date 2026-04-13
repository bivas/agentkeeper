//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS5_RoleCRUD_SeedCreateListDeleteLifecycle(t *testing.T) {
	env := setupAdminTestEnv(t)

	// Verify seed roles exist (reader, writer, admin)
	resp := env.get(t, "/v1/roles")
	require.Equal(t, http.StatusOK, resp.StatusCode)

	rolesList := decodeBody[adminListRolesResp](t, resp)
	seedNames := make(map[string]bool)
	for _, r := range rolesList.Roles {
		seedNames[r.Name] = true
	}
	assert.True(t, seedNames["reader"], "seed role 'reader' must exist")
	assert.True(t, seedNames["writer"], "seed role 'writer' must exist")
	assert.True(t, seedNames["admin"], "seed role 'admin' must exist")
	initialCount := len(rolesList.Roles)

	// Create a custom role
	resp = env.postJSON(t, "/v1/roles", map[string]interface{}{
		"name": "deployer",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	customRole := decodeBody[adminRoleResp](t, resp)
	assert.NotEmpty(t, customRole.ID)
	assert.Equal(t, "deployer", customRole.Name)

	// List all → count increased
	resp = env.get(t, "/v1/roles")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	rolesList = decodeBody[adminListRolesResp](t, resp)
	assert.Len(t, rolesList.Roles, initialCount+1)

	// Assign role to a client
	client := createTestClient(t, env, "role-crud-bot")
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
		"roleId":     customRole.ID,
		"assignedBy": "operator-001",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Attempt to delete the assigned role → rejected (409)
	resp = env.del(t, "/v1/roles/"+customRole.ID)
	require.Equal(t, http.StatusConflict, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "conflict", errResp.Error)

	// Unassign the role
	resp = env.del(t, fmt.Sprintf("/v1/clients/%s/roles/%s", client.ID, customRole.ID))
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Now delete succeeds
	resp = env.del(t, "/v1/roles/"+customRole.ID)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// List → back to initial count
	resp = env.get(t, "/v1/roles")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	rolesList = decodeBody[adminListRolesResp](t, resp)
	assert.Len(t, rolesList.Roles, initialCount)

	// Verify audit events for role assignment and revocation
	events := env.auditEvents(t)

	assignEvt := findAuditEvent(events, "client.role.assign", client.ID)
	require.NotNil(t, assignEvt, "expected client.role.assign audit event")
	assert.Equal(t, "success", assignEvt.Result.Status)

	revokeEvt := findAuditEvent(events, "client.role.revoke", client.ID)
	require.NotNil(t, revokeEvt, "expected client.role.revoke audit event")
	assert.Equal(t, "success", revokeEvt.Result.Status)
}

// T137: US5-AC3: Delete role with active assignments → rejected (409)
func TestUS5_RoleCRUD_DeleteAssignedRole_Returns409(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "assigned-role-bot")

	resp := env.postJSON(t, "/v1/roles", map[string]interface{}{
		"name": "active-role",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	role := decodeBody[adminRoleResp](t, resp)

	// Assign the role
	resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
		"roleId":     role.ID,
		"assignedBy": "operator-001",
	})
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Attempt to delete → 409
	resp = env.del(t, "/v1/roles/"+role.ID)
	assert.Equal(t, http.StatusConflict, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "conflict", errResp.Error)
}
