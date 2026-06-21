//go:build system

package system

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS3_ListClients_NameSearch(t *testing.T) {
	env := setupAdminTestEnv(t)
	ctx := context.Background()

	activeBot := createTestClient(t, env, "prod-search-bot")
	suspendedBot := createTestClient(t, env, "staging-search-bot")
	other := createTestClient(t, env, "unrelated-agent")
	metachar := createTestClient(t, env, "100% complete-bot")

	_, err := env.pool.Exec(ctx, `UPDATE clients SET status = 'suspended' WHERE id = $1`, suspendedBot.ID)
	require.NoError(t, err)

	t.Run("substring alone case insensitive", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?name=SEARCH-BOT")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		require.Len(t, page.Clients, 2)
		for _, item := range page.Clients {
			assert.Contains(t, strings.ToLower(item.DisplayName), "search-bot")
		}
		ids := clientIDsFromList(page.Clients)
		assert.Contains(t, ids, activeBot.ID)
		assert.Contains(t, ids, suspendedBot.ID)
		assert.NotContains(t, ids, other.ID)
		assert.NotContains(t, ids, metachar.ID)
	})

	t.Run("combined with status filter", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?name=search-bot&status=active")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		require.Len(t, page.Clients, 1)
		assert.Equal(t, activeBot.ID, page.Clients[0].ID)
		assert.Equal(t, "active", page.Clients[0].Status)
		assert.Contains(t, strings.ToLower(page.Clients[0].DisplayName), "search-bot")
	})

	t.Run("metacharacter treated literally", func(t *testing.T) {
		resp := env.get(t, "/v1/clients?name=100%25")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		require.Len(t, page.Clients, 1)
		assert.Equal(t, metachar.ID, page.Clients[0].ID)
		assert.Equal(t, "100% complete-bot", page.Clients[0].DisplayName)
	})
}
