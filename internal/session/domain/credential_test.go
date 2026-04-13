package domain

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validCredential() *ClientCredential {
	return &ClientCredential{
		ID:         uuid.New(),
		ClientID:   uuid.New(),
		SecretHash: "$2a$10$somebcrypthashvalue",
		Status:     CredentialStatusActive,
	}
}

func TestClientCredential_Validate_Valid(t *testing.T) {
	c := validCredential()
	assert.NoError(t, c.Validate())
}

func TestClientCredential_Validate_ClientID_Zero(t *testing.T) {
	c := validCredential()
	c.ClientID = uuid.Nil

	err := c.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "clientId", ve.Fields[0].Field)
}

func TestClientCredential_Validate_SecretHash_Empty(t *testing.T) {
	c := validCredential()
	c.SecretHash = ""

	err := c.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Len(t, ve.Fields, 1)
	assert.Equal(t, "secretHash", ve.Fields[0].Field)
}

func TestClientCredential_Validate_InvalidStatus(t *testing.T) {
	c := validCredential()
	c.Status = "invalid"

	err := c.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "status", ve.Fields[0].Field)
}

func TestClientCredential_Validate_MultipleErrors(t *testing.T) {
	c := &ClientCredential{
		Status: "bad",
	}

	err := c.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.GreaterOrEqual(t, len(ve.Fields), 3)
}

func TestIsValidCredentialStatus(t *testing.T) {
	assert.True(t, IsValidCredentialStatus(CredentialStatusActive))
	assert.True(t, IsValidCredentialStatus(CredentialStatusRevoked))
	assert.False(t, IsValidCredentialStatus("unknown"))
	assert.False(t, IsValidCredentialStatus(""))
}
