//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type rotatedAtListItem struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
	RotatedAt      *string `json:"rotatedAt"`
}

type rotatedAtListResp struct {
	Sessions   []rotatedAtListItem `json:"sessions"`
	NextCursor string              `json:"nextCursor"`
}

type rotatedAtGetResp struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
	RotatedAt      *string `json:"rotatedAt"`
}

func TestUS1_SessionRotatedAt(t *testing.T) {
	env := setupSessionTestEnv(t)
	clientID := uuid.New().String()

	env.setMockAdminActiveClient([]string{"reader", "writer"})
	secret := env.provisionCredential(t, clientID)

	sessionA := env.createSession(t, clientID, secret)

	windowStart := time.Now().UTC().Add(-time.Hour)
	windowEnd := time.Now().UTC().Add(time.Hour)
	query := fmt.Sprintf("?start=%s&end=%s&client_id=%s",
		windowStart.Format(time.RFC3339),
		windowEnd.Format(time.RFC3339),
		clientID,
	)

	listRespA := env.listSessionsWithRotatedAt(t, query)
	var itemA *rotatedAtListItem
	for i := range listRespA.Sessions {
		if listRespA.Sessions[i].SessionID == sessionA.SessionID {
			itemA = &listRespA.Sessions[i]
			break
		}
	}
	require.NotNil(t, itemA, "session A should appear in list")
	assert.Nil(t, itemA.RotatedAt, "initial session should have null rotatedAt")

	sessionBResp := env.postJSON(t, "/v1/sessions", map[string]string{
		"clientId":             clientID,
		"secret":               secret,
		"rotatesFromSessionId": sessionA.SessionID,
	})
	require.Equal(t, http.StatusCreated, sessionBResp.StatusCode)
	sessionB := decodeSessionBody[sessionCreateResp](t, sessionBResp)

	respBList := env.listSessionsWithRotatedAt(t, query)
	var itemB *rotatedAtListItem
	for i := range respBList.Sessions {
		if respBList.Sessions[i].SessionID == sessionB.SessionID {
			itemB = &respBList.Sessions[i]
			break
		}
	}
	require.NotNil(t, itemB, "session B should appear in list")
	require.NotNil(t, itemB.RotatedAt, "rotation successor should have rotatedAt")
	assert.Equal(t, itemB.CreatedAt, *itemB.RotatedAt)

	time.Sleep(1100 * time.Millisecond)

	_, _ = env.validateToken(t, sessionB.Token)

	respBAfterValidate := env.listSessionsWithRotatedAt(t, query)
	for i := range respBAfterValidate.Sessions {
		if respBAfterValidate.Sessions[i].SessionID == sessionB.SessionID {
			itemB = &respBAfterValidate.Sessions[i]
			break
		}
	}
	require.NotNil(t, itemB)
	require.NotNil(t, itemB.RotatedAt)
	assert.NotEqual(t, itemB.LastActivityAt, *itemB.RotatedAt,
		"rotatedAt must remain distinct from lastActivityAt after validate")

	getResp := env.getHTTP(t, fmt.Sprintf("/v1/sessions/%s", sessionB.SessionID))
	require.Equal(t, http.StatusOK, getResp.StatusCode)
	gotB := decodeSessionBody[rotatedAtGetResp](t, getResp)
	require.NotNil(t, gotB.RotatedAt)
	assert.Equal(t, *itemB.RotatedAt, *gotB.RotatedAt,
		"GET /v1/sessions/{id} must return the same rotatedAt as the list read")
}

func (e *sessionTestEnv) listSessionsWithRotatedAt(t *testing.T, query string) rotatedAtListResp {
	t.Helper()
	resp := e.listSessionsRaw(t, query)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decodeSessionBody[rotatedAtListResp](t, resp)
}
