package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validAPIKey() *APIKey {
	now := time.Now().UTC()
	return &APIKey{
		ID:        uuid.New(),
		ClientID:  uuid.New(),
		KeyHash:   strings.Repeat("ab", 32),
		KeyPrefix: "abcdef01",
		Status:    APIKeyStatusActive,
		CreatedAt: now,
	}
}

func TestAPIKey_Validate_Valid(t *testing.T) {
	k := validAPIKey()
	assert.NoError(t, k.Validate())
}

func TestAPIKey_Validate_Valid_WithExpiry(t *testing.T) {
	k := validAPIKey()
	exp := k.CreatedAt.Add(24 * time.Hour)
	k.ExpiresAt = &exp
	assert.NoError(t, k.Validate())
}

func TestAPIKey_Validate_ClientID_Zero(t *testing.T) {
	k := validAPIKey()
	k.ClientID = uuid.Nil

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "clientId", ve.Fields[0].Field)
}

func TestAPIKey_Validate_KeyHash_WrongLength(t *testing.T) {
	k := validAPIKey()
	k.KeyHash = "abcdef"

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "keyHash", ve.Fields[0].Field)
	assert.Contains(t, ve.Fields[0].Message, "64 hex")
}

func TestAPIKey_Validate_KeyHash_InvalidChars(t *testing.T) {
	k := validAPIKey()
	k.KeyHash = strings.Repeat("GG", 32)

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "keyHash", ve.Fields[0].Field)
}

func TestAPIKey_Validate_KeyPrefix_WrongLength(t *testing.T) {
	k := validAPIKey()
	k.KeyPrefix = "abc"

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "keyPrefix", ve.Fields[0].Field)
	assert.Contains(t, ve.Fields[0].Message, "8 characters")
}

func TestAPIKey_Validate_InvalidStatus(t *testing.T) {
	k := validAPIKey()
	k.Status = "invalid"

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "status", ve.Fields[0].Field)
}

func TestAPIKey_Validate_ExpiresAtBeforeCreatedAt(t *testing.T) {
	k := validAPIKey()
	exp := k.CreatedAt.Add(-time.Hour)
	k.ExpiresAt = &exp

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "expiresAt", ve.Fields[0].Field)
}

func TestAPIKey_Validate_ExpiresAtEqualCreatedAt(t *testing.T) {
	k := validAPIKey()
	exp := k.CreatedAt
	k.ExpiresAt = &exp

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "expiresAt", ve.Fields[0].Field)
}

func TestAPIKey_Validate_MultipleErrors(t *testing.T) {
	k := &APIKey{
		KeyHash:   "short",
		KeyPrefix: "ab",
		Status:    "bad",
	}

	err := k.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.GreaterOrEqual(t, len(ve.Fields), 4)
}

func TestIsValidAPIKeyStatus(t *testing.T) {
	assert.True(t, IsValidAPIKeyStatus(APIKeyStatusActive))
	assert.True(t, IsValidAPIKeyStatus(APIKeyStatusRevoked))
	assert.False(t, IsValidAPIKeyStatus("unknown"))
	assert.False(t, IsValidAPIKeyStatus(""))
}
