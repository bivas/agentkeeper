package http

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func TestEncodeDecodeCursor_RoundTrip(t *testing.T) {
	createdAt := time.Date(2026, 6, 1, 10, 0, 0, 123456789, time.UTC)
	id := uuid.MustParse("f6c0a1b2-c3d4-4e5f-a6b7-c8d9e0f1a2b3")

	original := domain.ClientCursor{CreatedAt: createdAt, ID: id}
	token := encodeCursor(original)

	decoded, err := decodeCursor(token)
	require.NoError(t, err)
	assert.Equal(t, original.CreatedAt.UTC(), decoded.CreatedAt.UTC())
	assert.Equal(t, original.ID, decoded.ID)
}

func TestDecodeCursor_Empty(t *testing.T) {
	_, err := decodeCursor("")
	assert.Error(t, err)
}

func TestDecodeCursor_InvalidBase64(t *testing.T) {
	_, err := decodeCursor("!!!not-base64!!!")
	assert.Error(t, err)
}

func TestDecodeCursor_InvalidJSON(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString([]byte("{not json"))
	_, err := decodeCursor(token)
	assert.Error(t, err)
}

func TestDecodeCursor_MissingField(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString([]byte(`{"c":"2026-06-01T10:00:00Z"}`))
	_, err := decodeCursor(token)
	assert.Error(t, err)

	token = base64.RawURLEncoding.EncodeToString([]byte(`{"i":"f6c0a1b2-c3d4-4e5f-a6b7-c8d9e0f1a2b3"}`))
	_, err = decodeCursor(token)
	assert.Error(t, err)
}

func TestDecodeCursor_BadTimestamp(t *testing.T) {
	payload, err := json.Marshal(map[string]string{
		"c": "not-a-time",
		"i": uuid.New().String(),
	})
	require.NoError(t, err)
	token := base64.RawURLEncoding.EncodeToString(payload)
	_, err = decodeCursor(token)
	assert.Error(t, err)
}

func TestDecodeCursor_BadUUID(t *testing.T) {
	payload, err := json.Marshal(map[string]string{
		"c": time.Now().UTC().Format(time.RFC3339Nano),
		"i": "not-a-uuid",
	})
	require.NoError(t, err)
	token := base64.RawURLEncoding.EncodeToString(payload)
	_, err = decodeCursor(token)
	assert.Error(t, err)
}
