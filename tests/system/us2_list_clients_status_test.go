//go:build system

package system

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS2_ListClients_StatusFilter(t *testing.T) {
	env := setupAdminTestEnv(t)
	ctx := context.Background()

	active := createTestClient(t, env, "filter-active")
	suspended := createTestClient(t, env, "filter-suspended")
	toDelete := createTestClient(t, env, "filter-deleted")

	_, err := env.pool.Exec(ctx, `UPDATE clients SET status = 'suspended' WHERE id = $1`, suspended.ID)
	require.NoError(t, err)

	delResp := env.del(t, "/v1/clients/"+toDelete.ID)
	require.Equal(t, http.StatusNoContent, delResp.StatusCode)

	t.Run("single status active", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?status=active")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		for _, item := range page.Clients {
			assert.Equal(t, "active", item.Status)
		}
		ids := clientIDsFromList(page.Clients)
		assert.Contains(t, ids, active.ID)
		assert.NotContains(t, ids, suspended.ID)
		assert.NotContains(t, ids, toDelete.ID)
	})

	t.Run("multiple statuses OR union", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?status=active&status=suspended")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		for _, item := range page.Clients {
			assert.Contains(t, []string{"active", "suspended"}, item.Status)
		}
		ids := clientIDsFromList(page.Clients)
		assert.Contains(t, ids, active.ID)
		assert.Contains(t, ids, suspended.ID)
		assert.NotContains(t, ids, toDelete.ID)
	})

	t.Run("deleted via status filter", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?status=deleted")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		for _, item := range page.Clients {
			assert.Equal(t, "deleted", item.Status)
		}
		ids := clientIDsFromList(page.Clients)
		assert.Contains(t, ids, toDelete.ID)
		assert.NotContains(t, ids, active.ID)
		assert.NotContains(t, ids, suspended.ID)
	})

	t.Run("invalid status returns 400", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?status=not-a-status")
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		errBody := decodeBody[adminErrorResp](t, resp)
		assert.Equal(t, "validation_failed", errBody.Error)
	})
}

func clientIDsFromList(clients []adminProfileResp) []string {
	ids := make([]string, len(clients))
	for i, c := range clients {
		ids[i] = c.ID
	}
	return ids
}
