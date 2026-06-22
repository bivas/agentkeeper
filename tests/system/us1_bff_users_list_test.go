//go:build system

package system

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type bffListClientsResp struct {
	Clients    []bffClientSummary `json:"clients"`
	NextCursor string             `json:"nextCursor"`
}

type bffClientSummary struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// TestUS1_BFFUsersList verifies GET /api/users paging, status, and name filters
// match client-admin and emit no audit events (SC-006/007).
func TestUS1_BFFUsersList(t *testing.T) {
	env := setupBFFUsersTestEnv(t)
	ctx := context.Background()

	active := createBFFUsersTestClient(t, env, "bff-list-active")
	suspended := createBFFUsersTestClient(t, env, "bff-list-suspended")
	toDelete := createBFFUsersTestClient(t, env, "bff-list-deleted")
	searchBot := createBFFUsersTestClient(t, env, "bff-search-bot")

	_, err := env.adminPool.Exec(ctx, `UPDATE clients SET status = 'suspended' WHERE id = $1`, suspended.ID)
	require.NoError(t, err)

	delResp := env.deleteAdmin(t, "/v1/clients/"+toDelete.ID)
	require.Equal(t, http.StatusNoContent, delResp.StatusCode)
	drainResponseBody(t, delResp)

	beforeAudit := env.auditEventCount(t)

	t.Run("status filter active", func(t *testing.T) {
		assertBFFListMatchesAdmin(t, env, "/api/users?status=active", "/v1/clients?status=active")
		page := getBFFList(t, env, "/api/users?status=active")
		ids := bffSummaryIDs(page.Clients)
		assert.Contains(t, ids, active.ID)
		assert.NotContains(t, ids, suspended.ID)
		assert.NotContains(t, ids, toDelete.ID)
	})

	t.Run("multiple statuses", func(t *testing.T) {
		assertBFFListMatchesAdmin(t, env, "/api/users?status=active&status=suspended", "/v1/clients?status=active&status=suspended")
	})

	t.Run("name search", func(t *testing.T) {
		assertBFFListMatchesAdmin(t, env, "/api/users?name=bff-search-bot", "/v1/clients?name=bff-search-bot")
		page := getBFFList(t, env, "/api/users?name=bff-search-bot")
		require.Len(t, page.Clients, 1)
		assert.Equal(t, searchBot.ID, page.Clients[0].ID)
	})

	t.Run("paging", func(t *testing.T) {
		assertBFFListMatchesAdmin(t, env, "/api/users?pageSize=1&status=active", "/v1/clients?pageSize=1&status=active")
		page := getBFFList(t, env, "/api/users?pageSize=1&status=active")
		require.Len(t, page.Clients, 1)
		if page.NextCursor != "" {
			nextBFF := "/api/users?pageSize=1&status=active&cursor=" + page.NextCursor
			nextAdmin := "/v1/clients?pageSize=1&status=active&cursor=" + page.NextCursor
			assertBFFListMatchesAdmin(t, env, nextBFF, nextAdmin)
		}
	})

	assert.Equal(t, beforeAudit, env.auditEventCount(t), "list reads must not emit audit events")
}

func createBFFUsersTestClient(t *testing.T, env *bffUsersTestEnv, displayName string) adminClientResp {
	t.Helper()
	resp := env.postJSONAdmin(t, "/v1/clients", map[string]interface{}{
		"displayName": displayName,
		"metadata":    map[string]string{"env": "test"},
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	return decodeBody[adminClientResp](t, resp)
}

func assertBFFListMatchesAdmin(t *testing.T, env *bffUsersTestEnv, bffPath, adminPath string) {
	t.Helper()

	bffPage := getBFFList(t, env, bffPath)
	adminPage := getAdminList(t, env, adminPath)

	require.Len(t, bffPage.Clients, len(adminPage.Clients))
	for i, bffClient := range bffPage.Clients {
		adminClient := adminPage.Clients[i]
		assert.Equal(t, adminClient.ID, bffClient.ID)
		assert.Equal(t, adminClient.DisplayName, bffClient.DisplayName)
		assert.Equal(t, adminClient.Status, bffClient.Status)
		assert.Equal(t, adminClient.CreatedAt, bffClient.CreatedAt)
		assert.Equal(t, adminClient.UpdatedAt, bffClient.UpdatedAt)
	}
	assert.Equal(t, adminPage.NextCursor, bffPage.NextCursor)
}

func getBFFList(t *testing.T, env *bffUsersTestEnv, path string) bffListClientsResp {
	t.Helper()
	resp := env.getWithOperator(t, path, "Operator", "op@example.com")
	return decodeBody[bffListClientsResp](t, resp)
}

func getAdminList(t *testing.T, env *bffUsersTestEnv, path string) adminListClientsResp {
	t.Helper()
	resp := env.getAdmin(t, path)
	return decodeBody[adminListClientsResp](t, resp)
}

func bffSummaryIDs(clients []bffClientSummary) []string {
	ids := make([]string, len(clients))
	for i, c := range clients {
		ids[i] = c.ID
	}
	return ids
}
