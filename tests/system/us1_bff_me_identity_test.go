//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestUS1_BFFMeIdentity verifies SC-003: GET /api/me returns the proxy-supplied
// operator name and email from request context without downstream I/O.
func TestUS1_BFFMeIdentity(t *testing.T) {
	env := setupBFFTestEnv(t)

	t.Run("name_and_email", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, env.baseURL+"/api/me", nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "Alice Operator", "alice@example.com")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Equal(t, "Alice Operator", body["name"])
		require.Equal(t, "alice@example.com", body["email"])
	})

	t.Run("name_only", func(t *testing.T) {
		req, err := http.NewRequest(http.MethodGet, env.baseURL+"/api/me", nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "Bob", "")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		var body map[string]string
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
		require.Equal(t, "Bob", body["name"])
		require.Equal(t, "", body["email"])
	})
}
