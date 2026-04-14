//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS7_ClientDetails_FullProfileWithRolesAndPathRules(t *testing.T) {
	env := setupAdminTestEnv(t)
	client := createTestClient(t, env, "profile-bot")

	// Create two custom roles
	resp := env.postJSON(t, "/v1/roles", map[string]interface{}{
		"name": "deployer",
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	role1 := decodeBody[adminRoleResp](t, resp)

	// Get an existing seed role (reader)
	resp = env.get(t, "/v1/roles")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	rolesList := decodeBody[adminListRolesResp](t, resp)

	var readerRole adminRoleResp
	for _, r := range rolesList.Roles {
		if r.Name == "reader" {
			readerRole = r
			break
		}
	}
	require.NotEmpty(t, readerRole.ID, "seed role 'reader' must exist")

	// Assign both roles to client
	for _, roleID := range []string{role1.ID, readerRole.ID} {
		resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
			"roleId":     roleID,
			"assignedBy": "operator-001",
		})
		require.Equal(t, http.StatusOK, resp.StatusCode)
	}

	// Grant path rules
	for _, pattern := range []string{"payments/db-password", "payments/*"} {
		resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
			"pattern":   pattern,
			"createdBy": "operator-001",
		})
		require.Equal(t, http.StatusCreated, resp.StatusCode)
	}

	// GET full profile
	resp = env.get(t, "/v1/clients/"+client.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	profile := decodeBody[adminProfileResp](t, resp)
	assert.Equal(t, client.ID, profile.ID)
	assert.Equal(t, "profile-bot", profile.DisplayName)
	assert.Equal(t, "active", profile.Status)
	assert.Equal(t, "test", profile.Metadata["env"])

	// Verify roles
	require.Len(t, profile.Roles, 2)
	roleNames := make(map[string]bool)
	for _, r := range profile.Roles {
		roleNames[r.Name] = true
		assert.NotEmpty(t, r.ID)
		assert.NotEmpty(t, r.CreatedAt)
	}
	assert.True(t, roleNames["deployer"])
	assert.True(t, roleNames["reader"])

	// Verify path rules
	require.Len(t, profile.PathRules, 2)
	patterns := make(map[string]string)
	for _, pr := range profile.PathRules {
		patterns[pr.Pattern] = pr.PatternType
		assert.NotEmpty(t, pr.ID)
		assert.Equal(t, client.ID, pr.ClientID)
		assert.Equal(t, "allow", pr.Effect)
	}
	assert.Equal(t, "exact", patterns["payments/db-password"])
	assert.Equal(t, "prefix_wildcard", patterns["payments/*"])

	// Verify timestamps
	assert.NotEmpty(t, profile.CreatedAt)
	assert.NotEmpty(t, profile.UpdatedAt)
}

// T139: US7-AC3: Get non-existent client → 404
func TestUS7_ClientDetails_NonExistentClient_Returns404(t *testing.T) {
	env := setupAdminTestEnv(t)

	resp := env.get(t, "/v1/clients/00000000-0000-0000-0000-000000000000")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "not_found", errResp.Error)
}
