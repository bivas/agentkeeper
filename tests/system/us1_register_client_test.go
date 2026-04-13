//go:build system

package system

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS1_RegisterClient_CreateAndRetrieve(t *testing.T) {
	env := setupAdminTestEnv(t)

	resp := env.postJSON(t, "/v1/clients", map[string]interface{}{
		"displayName": "secret-bot-alpha",
		"metadata": map[string]string{
			"team":        "platform",
			"environment": "production",
		},
	})
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	created := decodeBody[adminClientResp](t, resp)
	assert.NotEmpty(t, created.ID)
	assert.Equal(t, "secret-bot-alpha", created.DisplayName)
	assert.Equal(t, "active", created.Status)
	assert.Equal(t, "platform", created.Metadata["team"])
	assert.Equal(t, "production", created.Metadata["environment"])
	assert.NotEmpty(t, created.CreatedAt)
	assert.NotEmpty(t, created.UpdatedAt)

	resp = env.get(t, "/v1/clients/"+created.ID)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	profile := decodeBody[adminProfileResp](t, resp)
	assert.Equal(t, created.ID, profile.ID)
	assert.Equal(t, "secret-bot-alpha", profile.DisplayName)
	assert.Equal(t, "active", profile.Status)
	assert.Equal(t, "platform", profile.Metadata["team"])

	events := env.auditEvents(t)
	evt := findAuditEvent(events, "client.create", created.ID)
	require.NotNil(t, evt, "expected client.create audit event")
	assert.Equal(t, "success", evt.Result.Status)
	assert.Equal(t, "client", evt.Target.Type)
}

func TestUS1_RegisterClient_DuplicateNameReturns409(t *testing.T) {
	env := setupAdminTestEnv(t)

	_ = createTestClient(t, env, "duplicate-bot")

	resp := env.postJSON(t, "/v1/clients", map[string]interface{}{
		"displayName": "duplicate-bot",
	})
	require.Equal(t, http.StatusConflict, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "conflict", errResp.Error)
}

func TestUS1_RegisterClient_EmptyNameReturns400(t *testing.T) {
	env := setupAdminTestEnv(t)

	resp := env.postJSON(t, "/v1/clients", map[string]interface{}{
		"displayName": "",
	})
	require.Equal(t, http.StatusBadRequest, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "validation_failed", errResp.Error)
}

// T108: Sending >1MB JSON payload returns 413.
func TestUS1_RegisterClient_OversizedBody_Returns413(t *testing.T) {
	env := setupAdminTestEnv(t)

	oversizedName := strings.Repeat("a", 1<<20+1)
	body := []byte(`{"displayName":"` + oversizedName + `"}`)

	resp, err := http.Post(env.baseURL+"/v1/clients", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)

	errResp := decodeBody[adminErrorResp](t, resp)
	assert.Equal(t, "request_too_large", errResp.Error)
}
