package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validSession() *Session {
	now := time.Now().UTC()
	return &Session{
		ID:             uuid.New(),
		ClientID:       uuid.New(),
		TokenHash:      strings.Repeat("ab", 32),
		Status:         SessionStatusActive,
		CreatedAt:      now,
		ExpiresAt:      now.Add(time.Hour),
		LastActivityAt: now,
	}
}

func TestSession_Validate_Valid(t *testing.T) {
	s := validSession()
	assert.NoError(t, s.Validate())
}

func TestSession_Validate_ClientID_Zero(t *testing.T) {
	s := validSession()
	s.ClientID = uuid.Nil

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "clientId", ve.Fields[0].Field)
}

func TestSession_Validate_TokenHash_Empty(t *testing.T) {
	s := validSession()
	s.TokenHash = ""

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "tokenHash", ve.Fields[0].Field)
}

func TestSession_Validate_TokenHash_WrongLength(t *testing.T) {
	s := validSession()
	s.TokenHash = "abcdef"

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "tokenHash", ve.Fields[0].Field)
	assert.Contains(t, ve.Fields[0].Message, "64 hex")
}

func TestSession_Validate_TokenHash_InvalidChars(t *testing.T) {
	s := validSession()
	s.TokenHash = strings.Repeat("GG", 32)

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "tokenHash", ve.Fields[0].Field)
}

func TestSession_Validate_InvalidStatus(t *testing.T) {
	s := validSession()
	s.Status = "invalid"

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "status", ve.Fields[0].Field)
}

func TestSession_Validate_ExpiresAtBeforeCreatedAt(t *testing.T) {
	s := validSession()
	s.ExpiresAt = s.CreatedAt.Add(-time.Hour)

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "expiresAt", ve.Fields[0].Field)
}

func TestSession_Validate_ExpiresAtEqualCreatedAt(t *testing.T) {
	s := validSession()
	s.ExpiresAt = s.CreatedAt

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "expiresAt", ve.Fields[0].Field)
}

func TestSession_Validate_MultipleErrors(t *testing.T) {
	s := &Session{
		Status:    "bad",
		TokenHash: "short",
	}

	err := s.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.GreaterOrEqual(t, len(ve.Fields), 3)
}

func TestSession_RotatedAt_DefaultsNil(t *testing.T) {
	s := validSession()
	assert.Nil(t, s.RotatedAt)
}

func TestSession_Validate_RotatedAtNilPasses(t *testing.T) {
	s := validSession()
	s.RotatedAt = nil
	assert.NoError(t, s.Validate())
}

func TestSession_Validate_RotatedAtNonNilPasses(t *testing.T) {
	s := validSession()
	rotated := s.CreatedAt
	s.RotatedAt = &rotated
	assert.NoError(t, s.Validate())
}

func TestIsValidSessionStatus(t *testing.T) {
	assert.True(t, IsValidSessionStatus(SessionStatusActive))
	assert.True(t, IsValidSessionStatus(SessionStatusExpired))
	assert.True(t, IsValidSessionStatus(SessionStatusRevoked))
	assert.False(t, IsValidSessionStatus("unknown"))
	assert.False(t, IsValidSessionStatus(""))
}
