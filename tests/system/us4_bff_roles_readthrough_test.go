//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type bffRolesResponse struct {
	Roles []adminRoleResp `json:"roles"`
}

// TestUS4_BFFRolesReadthrough verifies SC-004 and FR-013: GET /api/roles mirrors
// client-admin's catalog exactly and surfaces upstream failure as 502 without
// fabricating a catalog.
func TestUS4_BFFRolesReadthrough(t *testing.T) {
	env := setupBFFTestEnv(t)

	auditBefore := len(env.admin.auditEvents(t))

	adminRoles := decodeBody[adminListRolesResp](t, env.admin.get(t, "/v1/roles"))
	require.NotEmpty(t, adminRoles.Roles, "client-admin must expose seed roles")

	resp := env.getWithOperator(t, "/api/roles", "Catalog Reader", "reader@example.com")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	bffRoles := decodeBody[bffRolesResponse](t, resp)

	meResp := env.getWithOperator(t, "/api/me", "Catalog Reader", "reader@example.com")
	require.Equal(t, http.StatusOK, meResp.StatusCode)
	meResp.Body.Close()

	auditAfter := env.admin.auditEvents(t)
	require.Equal(t, auditBefore, len(auditAfter),
		"SC-005: GET /v1/roles, /api/roles, and /api/me must emit no client-admin audit events")

	require.Len(t, bffRoles.Roles, len(adminRoles.Roles))

	for i, want := range adminRoles.Roles {
		got := bffRoles.Roles[i]
		require.Equal(t, want.ID, got.ID)
		require.Equal(t, want.Name, got.Name)
		require.Equal(t, want.CreatedAt, got.CreatedAt)
	}

	t.Run("client_admin_down", func(t *testing.T) {
		deadAdmin := httptest.NewServer(http.NotFoundHandler())
		deadAdmin.Close()

		downEnv := setupBFFWithAdminURL(t, deadAdmin.URL)
		resp, err := http.Get(downEnv.baseURL + "/api/roles")
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode,
			"identity-less request must be rejected before upstream call")

		req, err := http.NewRequest(http.MethodGet, downEnv.baseURL+"/api/roles", nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "Catalog Reader", "reader@example.com")

		resp, err = http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusBadGateway, resp.StatusCode)

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Equal(t, "upstream_unavailable", body["error"])
		require.Equal(t, "role catalog is temporarily unavailable", body["message"])
	})
}
