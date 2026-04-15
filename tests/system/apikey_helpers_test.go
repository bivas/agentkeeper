//go:build system

package system

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// --- API Key HTTP helper functions ---

type createAPIKeyResp struct {
	ID        string  `json:"id"`
	ClientID  string  `json:"client_id"`
	Key       string  `json:"key"`
	KeyPrefix string  `json:"key_prefix"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt *string `json:"expires_at,omitempty"`
}

type apiKeyListItem struct {
	ID              string  `json:"id"`
	ClientID        string  `json:"client_id"`
	KeyPrefix       string  `json:"key_prefix"`
	Status          string  `json:"status"`
	CreatedAt       string  `json:"created_at"`
	ExpiresAt       *string `json:"expires_at,omitempty"`
	LastValidatedAt *string `json:"last_validated_at,omitempty"`
}

type listAPIKeysResp struct {
	Keys []apiKeyListItem `json:"keys"`
}

type resolveAPIKeyResp struct {
	ClientID     string `json:"client_id"`
	ClientStatus string `json:"client_status"`
	KeyID        string `json:"key_id"`
	KeyPrefix    string `json:"key_prefix"`
}

type apiKeyErrorResp struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func sessionCreateAPIKey(t *testing.T, sessionURL, clientID string) createAPIKeyResp {
	t.Helper()
	return sessionCreateAPIKeyWithExpiry(t, sessionURL, clientID, nil)
}

func sessionCreateAPIKeyWithExpiry(t *testing.T, sessionURL, clientID string, expiresAt *string) createAPIKeyResp {
	t.Helper()
	reqBody := map[string]interface{}{"client_id": clientID}
	if expiresAt != nil {
		reqBody["expires_at"] = *expiresAt
	}
	body, _ := json.Marshal(reqBody)
	resp, err := http.Post(sessionURL+"/v1/api-keys", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "POST /v1/api-keys failed: %d", resp.StatusCode)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result createAPIKeyResp
	require.NoError(t, json.Unmarshal(raw, &result))
	return result
}

func sessionCreateAPIKeyExpectStatus(t *testing.T, sessionURL, clientID string, expectedStatus int) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"client_id": clientID})
	resp, err := http.Post(sessionURL+"/v1/api-keys", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	require.Equal(t, expectedStatus, resp.StatusCode)
	return resp
}

func sessionListAPIKeys(t *testing.T, sessionURL, clientID string) listAPIKeysResp {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/v1/api-keys?client_id=%s", sessionURL, clientID))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result listAPIKeysResp
	require.NoError(t, json.Unmarshal(raw, &result))
	return result
}

func sessionRevokeAPIKey(t *testing.T, sessionURL, keyID string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete,
		fmt.Sprintf("%s/v1/api-keys/%s", sessionURL, keyID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func sessionRevokeAPIKeyExpectStatus(t *testing.T, sessionURL, keyID string, expectedStatus int) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete,
		fmt.Sprintf("%s/v1/api-keys/%s", sessionURL, keyID), nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, expectedStatus, resp.StatusCode)
	return resp
}

func sessionResolveAPIKey(t *testing.T, sessionURL, rawKey string) resolveAPIKeyResp {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"key": rawKey})
	resp, err := http.Post(sessionURL+"/v1/api-keys/resolve", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result resolveAPIKeyResp
	require.NoError(t, json.Unmarshal(raw, &result))
	return result
}

func sessionResolveAPIKeyExpectStatus(t *testing.T, sessionURL, rawKey string, expectedStatus int) *http.Response {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"key": rawKey})
	resp, err := http.Post(sessionURL+"/v1/api-keys/resolve", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	require.Equal(t, expectedStatus, resp.StatusCode)
	return resp
}

func decodeAPIKeyError(t *testing.T, resp *http.Response) apiKeyErrorResp {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	var result apiKeyErrorResp
	require.NoError(t, json.Unmarshal(raw, &result))
	return result
}

type adminPathRuleListResp struct {
	PathRules []struct {
		ID string `json:"id"`
	} `json:"pathRules"`
}

func adminRevokeAllPathRules(t *testing.T, adminURL, clientID string) {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/v1/clients/%s/path-rules", adminURL, clientID))
	require.NoError(t, err)
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if len(raw) == 0 {
		return
	}
	var list adminPathRuleListResp
	if err := json.Unmarshal(raw, &list); err != nil {
		return
	}

	for _, rule := range list.PathRules {
		adminRevokePathRule(t, adminURL, clientID, rule.ID)
	}
}
