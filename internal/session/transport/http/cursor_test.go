package http

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func TestEncodeDecodeCursor_RoundTrip(t *testing.T) {
	clientID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	sessionID := uuid.MustParse("a1b2c3d4-e5f6-7890-abcd-ef1234567890")
	createdAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)

	original := &domain.SessionCursor{
		ClientID:  clientID,
		CreatedAt: createdAt,
		ID:        sessionID,
	}

	encoded := encodeCursor(original)
	require.NotEmpty(t, encoded)

	decoded, err := decodeCursor(encoded)
	require.NoError(t, err)
	require.NotNil(t, decoded)
	assert.Equal(t, clientID, decoded.ClientID)
	assert.True(t, createdAt.Equal(decoded.CreatedAt))
	assert.Equal(t, sessionID, decoded.ID)
}

func TestDecodeCursor_NonBase64(t *testing.T) {
	_, err := decodeCursor("not-a-valid-cursor!!!")
	require.Error(t, err)
}

func TestDecodeCursor_NonJSON(t *testing.T) {
	// Valid base64url but not JSON object
	_, err := decodeCursor("dGhpcyBpcyBub3QganNvbg")
	require.Error(t, err)
}

func TestDecodeCursor_WrongShape(t *testing.T) {
	// Valid base64url JSON but missing required fields
	_, err := decodeCursor("eyJjIjoiYWJjIn0")
	require.Error(t, err)

	_, err = decodeCursor("eyJjIjoiYWJjIiwidCI6ImJhZCIsImkiOiJub3QtdXVpZCJ9")
	require.Error(t, err)
}
