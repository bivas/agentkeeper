//go:build system

package system

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS3_CreateAPIKey_ReturnsPlaintext(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-create-key")

	resp := sessionCreateAPIKey(t, env.sessionURL, clientID)

	require.NotEmpty(t, resp.Key)
	assert.True(t, strings.HasPrefix(resp.Key, "agk_"), "key should start with agk_ prefix")
	assert.NotEmpty(t, resp.ID)
	assert.Equal(t, clientID, resp.ClientID)
	assert.Equal(t, "active", resp.Status)
	assert.NotEmpty(t, resp.KeyPrefix)
	assert.Len(t, resp.KeyPrefix, 8)
	assert.NotEmpty(t, resp.CreatedAt)
}

func TestUS3_ListAPIKeys_MetadataOnly(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-list-keys")

	key1 := sessionCreateAPIKey(t, env.sessionURL, clientID)
	key2 := sessionCreateAPIKey(t, env.sessionURL, clientID)

	list := sessionListAPIKeys(t, env.sessionURL, clientID)
	require.Len(t, list.Keys, 2)

	prefixes := map[string]bool{}
	for _, k := range list.Keys {
		prefixes[k.KeyPrefix] = true
		assert.NotEmpty(t, k.ID)
		assert.Equal(t, clientID, k.ClientID)
		assert.Equal(t, "active", k.Status)
	}
	assert.True(t, prefixes[key1.KeyPrefix])
	assert.True(t, prefixes[key2.KeyPrefix])
}

func TestUS3_ResolveAPIKey_ReturnsClient(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-resolve-key")

	created := sessionCreateAPIKey(t, env.sessionURL, clientID)

	resolved := sessionResolveAPIKey(t, env.sessionURL, created.Key)

	assert.Equal(t, clientID, resolved.ClientID)
	assert.Equal(t, "active", resolved.ClientStatus)
	assert.Equal(t, created.ID, resolved.KeyID)
	assert.Equal(t, created.KeyPrefix, resolved.KeyPrefix)
}

func TestUS3_RevokeAPIKey_NoLongerResolves(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-revoke-key")

	created := sessionCreateAPIKey(t, env.sessionURL, clientID)

	_ = sessionResolveAPIKey(t, env.sessionURL, created.Key)

	sessionRevokeAPIKey(t, env.sessionURL, created.ID)

	resp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL, created.Key, 404)
	errResp := decodeAPIKeyError(t, resp)
	assert.Equal(t, "key_not_found", errResp.Error)
}

func TestUS3_RevokeAPIKey_AlreadyRevoked_ReturnsError(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-double-revoke")

	created := sessionCreateAPIKey(t, env.sessionURL, clientID)
	sessionRevokeAPIKey(t, env.sessionURL, created.ID)

	// Implementation: repo WHERE status='active' → ErrKeyNotFound → 404 for already-revoked keys.
	resp := sessionRevokeAPIKeyExpectStatus(t, env.sessionURL, created.ID, 404)
	defer resp.Body.Close()
}

func TestUS3_KeyLimitReached_CreationFails(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-key-limit")

	for i := 0; i < 5; i++ {
		sessionCreateAPIKey(t, env.sessionURL, clientID)
	}

	resp := sessionCreateAPIKeyExpectStatus(t, env.sessionURL, clientID, 409)
	defer resp.Body.Close()
}

func TestUS3_RevokedKeysDontCountAgainstLimit(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-limit-revoked")

	var keys []createAPIKeyResp
	for i := 0; i < 5; i++ {
		keys = append(keys, sessionCreateAPIKey(t, env.sessionURL, clientID))
	}

	sessionRevokeAPIKey(t, env.sessionURL, keys[0].ID)

	_ = sessionCreateAPIKey(t, env.sessionURL, clientID)
}

func TestUS3_OptionalExpiry(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)
	clientID := adminCreateClient(t, env.adminURL, "us3-expiry")

	expiry := "2030-12-31T23:59:59Z"
	resp := sessionCreateAPIKeyWithExpiry(t, env.sessionURL, clientID, &expiry)

	require.NotNil(t, resp.ExpiresAt)
	expected, err := time.Parse(time.RFC3339, expiry)
	require.NoError(t, err)
	actual, err := time.Parse(time.RFC3339, *resp.ExpiresAt)
	require.NoError(t, err)
	assert.True(t, expected.Equal(actual), "expires_at should match: expected %v, got %v", expected, actual)

	list := sessionListAPIKeys(t, env.sessionURL, clientID)
	require.Len(t, list.Keys, 1)
	require.NotNil(t, list.Keys[0].ExpiresAt)
	actualList, err := time.Parse(time.RFC3339, *list.Keys[0].ExpiresAt)
	require.NoError(t, err)
	assert.True(t, expected.Equal(actualList), "listed expires_at should match")
}

func TestUS3_ResolveNonExistentKey_Returns404(t *testing.T) {
	env := setupSessionAPIKeyTestEnv(t)

	resp := sessionResolveAPIKeyExpectStatus(t, env.sessionURL, "agk_0000000000000000000000000000000000000000000000000000000000000000", 404)
	errResp := decodeAPIKeyError(t, resp)
	assert.Equal(t, "key_not_found", errResp.Error)
}
