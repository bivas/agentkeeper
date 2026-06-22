//go:build system

package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type adminListClientsResp struct {
	Clients    []adminProfileResp `json:"clients"`
	NextCursor string             `json:"nextCursor"`
}

func TestUS1_ListClients_CursorPaginationExhaustion(t *testing.T) {
	env := setupAdminTestEnv(t)
	const pageSize = 10
	const totalClients = 25

	created := make(map[string]adminClientResp, totalClients)
	for i := 0; i < totalClients; i++ {
		name := fmt.Sprintf("list-bot-%03d", i)
		client := createTestClient(t, env, name)
		created[client.ID] = client

		if i%5 == 0 {
			resp := env.get(t, "/v1/roles")
			require.Equal(t, http.StatusOK, resp.StatusCode)
			rolesList := decodeBody[adminListRolesResp](t, resp)
			require.NotEmpty(t, rolesList.Roles)

			resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
				"roleId":     rolesList.Roles[0].ID,
				"assignedBy": "operator-001",
			})
			require.Equal(t, http.StatusOK, resp.StatusCode)

			resp = env.postJSON(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
				"pattern":   "secrets/data/*",
				"createdBy": "operator-001",
			})
			require.Equal(t, http.StatusCreated, resp.StatusCode)
		}
	}

	seen := make(map[string]bool)
	var cursor string

	for pageNum := 0; pageNum < 20; pageNum++ {
		path := fmt.Sprintf("/v1/clients?pageSize=%d", pageSize)
		if cursor != "" {
			path += "&cursor=" + cursor
		}

		resp := env.get(t, path)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		page := decodeBody[adminListClientsResp](t, resp)

		for _, item := range page.Clients {
			assert.False(t, seen[item.ID], "duplicate client %s on page %d", item.ID, pageNum)
			seen[item.ID] = true

			byID := env.get(t, "/v1/clients/"+item.ID)
			require.Equal(t, http.StatusOK, byID.StatusCode)
			profile := decodeBody[adminProfileResp](t, byID)

			profileJSON, err := json.Marshal(profile)
			require.NoError(t, err)
			itemJSON, err := json.Marshal(item)
			require.NoError(t, err)
			assert.JSONEq(t, string(profileJSON), string(itemJSON))
		}

		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, totalClients, "cursor walk should return every seeded client exactly once")
}
