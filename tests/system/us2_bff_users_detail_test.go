//go:build system

package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
)

type bffClientDetailResp struct {
	Client                   bffClientCore      `json:"client"`
	Roles                    []bffRoleRef       `json:"roles"`
	PathRules                []bffPathRule      `json:"pathRules"`
	ApiKeys                  []bffApiKeySummary `json:"apiKeys"`
	ActiveSessionCount       int                `json:"activeSessionCount"`
	ActiveSessionCountCapped bool               `json:"activeSessionCountCapped"`
}

type bffClientCore struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

type bffRoleRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type bffPathRule struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

type bffApiKeySummary struct {
	ID        string `json:"id"`
	ClientID  string `json:"clientId"`
	KeyPrefix string `json:"keyPrefix"`
	Status    string `json:"status"`
	CreatedAt string `json:"createdAt"`
}

// TestUS2_BFFUsersDetail verifies composite client detail, empty-client case,
// and fail-closed partial upstream failure (SC-005, R6/R8).
func TestUS2_BFFUsersDetail(t *testing.T) {
	env := setupBFFUsersTestEnv(t)

	t.Run("composite with roles path rule api key and sessions", func(t *testing.T) {
		client := createBFFUsersTestClient(t, env, "bff-detail-full")

		resp := env.postJSONAdmin(t, "/v1/roles", map[string]interface{}{"name": "bff-detail-role"})
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		role := decodeBody[adminRoleResp](t, resp)

		resp = env.postJSONAdmin(t, fmt.Sprintf("/v1/clients/%s/roles", client.ID), map[string]interface{}{
			"roleId":     role.ID,
			"assignedBy": "system-test",
		})
		require.Equal(t, http.StatusOK, resp.StatusCode)

		resp = env.postJSONAdmin(t, fmt.Sprintf("/v1/clients/%s/path-rules", client.ID), map[string]interface{}{
			"pattern":   "secret/bff-detail/*",
			"createdBy": "system-test",
		})
		require.Equal(t, http.StatusCreated, resp.StatusCode)
		pathRule := decodeBody[adminPathRule](t, resp)

		key := sessionCreateAPIKey(t, env.sessionURL, client.ID)
		_, secret := sessionProvisionCredentials(t, env.sessionURL, client.ID)
		sessionCreateSession(t, env.sessionURL, client.ID, secret)
		sessionCreateSession(t, env.sessionURL, client.ID, secret)

		beforeAudit := env.auditEventCount(t)
		detail := getBFFClientDetail(t, env, client.ID)
		assert.Equal(t, env.auditEventCount(t), beforeAudit, "detail read must not emit audit events")
		assert.Equal(t, client.ID, detail.Client.ID)
		assert.Equal(t, "bff-detail-full", detail.Client.DisplayName)
		require.Len(t, detail.Roles, 1)
		assert.Equal(t, "bff-detail-role", detail.Roles[0].Name)
		require.Len(t, detail.PathRules, 1)
		assert.Equal(t, pathRule.Pattern, detail.PathRules[0].Pattern)
		require.Len(t, detail.ApiKeys, 1)
		assert.Equal(t, key.KeyPrefix, detail.ApiKeys[0].KeyPrefix)
		assert.GreaterOrEqual(t, detail.ActiveSessionCount, 1)
		assert.Equal(t, detail.ActiveSessionCount, countActiveSessionsDirect(t, env, client.ID))
	})

	t.Run("empty client collections and zero sessions", func(t *testing.T) {
		client := createBFFUsersTestClient(t, env, "bff-detail-empty")

		beforeAudit := env.auditEventCount(t)
		detail := getBFFClientDetail(t, env, client.ID)
		assert.Equal(t, env.auditEventCount(t), beforeAudit, "detail read must not emit audit events")
		assert.Equal(t, client.ID, detail.Client.ID)
		assert.Empty(t, detail.Roles)
		assert.Empty(t, detail.PathRules)
		assert.Empty(t, detail.ApiKeys)
		assert.Equal(t, 0, detail.ActiveSessionCount)
		assert.False(t, detail.ActiveSessionCountCapped)
	})

	t.Run("partial failure never returns partial body", func(t *testing.T) {
		akEnv := setupSessionAPIKeyTestEnv(t)
		clientID := adminCreateClient(t, akEnv.adminURL, "bff-detail-partial")

		router := setupBFFUsersRouter(t, akEnv.adminURL, "http://127.0.0.1:1", akEnv.auditDir, identity.DevConfig{Enabled: false}, zap.NewNop())
		srv := httptest.NewServer(router)
		t.Cleanup(srv.Close)

		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/users/"+clientID, nil)
		require.NoError(t, err)
		withOperatorHeaders(req, "Operator", "op@example.com")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

		var errBody struct {
			Error string `json:"error"`
		}
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&errBody))
		assert.Equal(t, "upstream_unavailable", errBody.Error)
	})
}

func countActiveSessionsDirect(t *testing.T, env *bffUsersTestEnv, clientID string) int {
	t.Helper()
	now := time.Now().UTC()
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("status", "active")
	q.Set("start", now.Add(-168*time.Hour).Format(time.RFC3339Nano))
	q.Set("end", now.Format(time.RFC3339Nano))
	q.Set("limit", "50")

	resp, err := http.Get(env.sessionURL + "/v1/sessions?" + q.Encode())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body struct {
		Sessions []json.RawMessage `json:"sessions"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return len(body.Sessions)
}

func getBFFClientDetail(t *testing.T, env *bffUsersTestEnv, clientID string) bffClientDetailResp {
	t.Helper()
	resp := env.getWithOperator(t, "/api/users/"+clientID, "Operator", "op@example.com")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decodeBody[bffClientDetailResp](t, resp)
}
