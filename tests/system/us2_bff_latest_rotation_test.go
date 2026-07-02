//go:build system

package system

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sessionCreateRotationSuccessor(t *testing.T, sessionURL, clientID, secret, rotatesFrom string) sessionCreateResp {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"clientId":             clientID,
		"secret":               secret,
		"rotatesFromSessionId": rotatesFrom,
	})
	require.NoError(t, err)
	resp, err := http.Post(sessionURL+"/v1/sessions", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode, "rotation create failed: %d", resp.StatusCode)
	return decodeSessionBody[sessionCreateResp](t, resp)
}

func sessionValidateToken(t *testing.T, sessionURL, token string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"token": token})
	require.NoError(t, err)
	resp, err := http.Post(sessionURL+"/v1/sessions/validate", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func listDownstreamSessions(t *testing.T, sessionURL, clientID string) rotatedAtListResp {
	t.Helper()
	now := time.Now().UTC()
	q := fmt.Sprintf("?start=%s&end=%s&client_id=%s",
		now.Add(-time.Hour).Format(time.RFC3339),
		now.Add(time.Hour).Format(time.RFC3339),
		clientID,
	)
	resp, err := http.Get(sessionURL + "/v1/sessions" + q)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decodeSessionBody[rotatedAtListResp](t, resp)
}

func TestUS2_BFFLatestRotationAt(t *testing.T) {
	env := setupBFFGroupedSessionsEnv(t)

	client := env.clients["alpha-svc"]
	clientID := client.ID
	_, secret := sessionProvisionCredentials(t, env.sessionURL, clientID)

	sessionA := sessionCreateSessionFull(t, env.sessionURL, clientID, secret)
	time.Sleep(1100 * time.Millisecond)
	sessionB := sessionCreateRotationSuccessor(t, env.sessionURL, clientID, secret, sessionA.SessionID)
	time.Sleep(1100 * time.Millisecond)
	sessionC := sessionCreateRotationSuccessor(t, env.sessionURL, clientID, secret, sessionB.SessionID)
	require.NotEmpty(t, sessionC.SessionID)

	time.Sleep(1100 * time.Millisecond)
	sessionValidateToken(t, env.sessionURL, sessionB.Token)

	downstream := listDownstreamSessions(t, env.sessionURL, clientID)
	var rotatedAtValues []time.Time
	for _, s := range downstream.Sessions {
		if s.RotatedAt != nil {
			parsed, err := time.Parse(time.RFC3339, *s.RotatedAt)
			require.NoError(t, err)
			rotatedAtValues = append(rotatedAtValues, parsed)
		}
	}
	require.GreaterOrEqual(t, len(rotatedAtValues), 2, "need at least two rotation-successor sessions")

	maxRotatedAt := rotatedAtValues[0]
	for _, v := range rotatedAtValues[1:] {
		if v.After(maxRotatedAt) {
			maxRotatedAt = v
		}
	}

	now := time.Now().UTC().Truncate(time.Second)
	windowQuery := fmt.Sprintf("?start=%s&end=%s",
		now.Add(-48*time.Hour).Format(time.RFC3339),
		now.Add(time.Hour).Format(time.RFC3339),
	)

	auditBefore := snapshotAuditJSONL(t, env.auditDirs)
	page := env.getGroupedSessions(t, windowQuery+fmt.Sprintf("&client_id=%s", clientID))
	auditAfter := snapshotAuditJSONL(t, env.auditDirs)

	require.Len(t, page.Groups, 1)
	group := page.Groups[0]

	assert.Equal(t, clientID, group.ClientID)
	assert.Equal(t, "alpha-svc", group.ClientName)
	assert.GreaterOrEqual(t, group.SessionCount, 3)
	assert.Equal(t, maxRotatedAt.UTC().Format(time.RFC3339), group.LatestRotationAt,
		"latestRotationAt must equal max(rotatedAt) across the client's sessions")
	groupLatestRotation, err := time.Parse(time.RFC3339, group.LatestRotationAt)
	require.NoError(t, err)
	groupLatestActivity, err := time.Parse(time.RFC3339, group.LatestActivityAt)
	require.NoError(t, err)
	assert.True(t, groupLatestRotation.Before(groupLatestActivity),
		"latestRotationAt must not be the activity proxy")
	assert.NotEmpty(t, group.EarliestCreatedAt)
	assert.NotEmpty(t, group.LatestExpiresAt)
	assert.NotEmpty(t, group.LatestActivityAt)
	assert.Equal(t, auditBefore, auditAfter, "grouped read must not emit audit events")
}

func sessionCreateSessionFull(t *testing.T, sessionURL, clientID, secret string) sessionCreateResp {
	t.Helper()
	body, err := json.Marshal(map[string]string{"clientId": clientID, "secret": secret})
	require.NoError(t, err)
	resp, err := http.Post(sessionURL+"/v1/sessions", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	return decodeSessionBody[sessionCreateResp](t, resp)
}
