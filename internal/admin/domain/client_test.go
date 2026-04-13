package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validClient() *Client {
	return &Client{
		ID:          uuid.New(),
		DisplayName: "my-service",
		Status:      ClientStatusActive,
	}
}

func TestClient_Validate_ValidMinimal(t *testing.T) {
	c := validClient()
	assert.NoError(t, c.Validate())
}

func TestClient_Validate_ValidWithMetadata(t *testing.T) {
	c := validClient()
	c.Metadata = map[string]string{"team": "platform", "env": "prod"}
	assert.NoError(t, c.Validate())
}

func TestClient_Validate_EmptyDisplayName(t *testing.T) {
	c := validClient()
	c.DisplayName = ""
	err := c.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "displayName", ve.Fields[0].Field)
}

func TestClient_Validate_DisplayNameTooLong(t *testing.T) {
	c := validClient()
	c.DisplayName = strings.Repeat("a", 257)
	err := c.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestClient_Validate_DisplayNameExactMax(t *testing.T) {
	c := validClient()
	c.DisplayName = strings.Repeat("a", 256)
	assert.NoError(t, c.Validate())
}

func TestClient_Validate_InvalidStatus(t *testing.T) {
	c := validClient()
	c.Status = "unknown"
	err := c.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "status", ve.Fields[0].Field)
}

func TestClient_Validate_AllStatuses(t *testing.T) {
	for _, s := range []ClientStatus{ClientStatusActive, ClientStatusSuspended, ClientStatusDeleted} {
		c := validClient()
		c.Status = s
		assert.NoError(t, c.Validate(), "status %s should be valid", s)
	}
}

func TestClient_Validate_MetadataKeyTooLong(t *testing.T) {
	c := validClient()
	c.Metadata = map[string]string{strings.Repeat("k", 65): "v"}
	err := c.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestClient_Validate_MetadataKeyExactMax(t *testing.T) {
	c := validClient()
	c.Metadata = map[string]string{strings.Repeat("k", 64): "v"}
	assert.NoError(t, c.Validate())
}

func TestClient_Validate_MetadataValueTooLong(t *testing.T) {
	c := validClient()
	c.Metadata = map[string]string{"key": strings.Repeat("v", 1025)}
	err := c.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestClient_Validate_MetadataValueExactMax(t *testing.T) {
	c := validClient()
	c.Metadata = map[string]string{"key": strings.Repeat("v", 1024)}
	assert.NoError(t, c.Validate())
}

func TestClient_Validate_MultipleErrors(t *testing.T) {
	c := &Client{
		DisplayName: "",
		Status:      "bad",
	}
	err := c.Validate()
	require.Error(t, err)
	ve := err.(*ValidationError)
	assert.Len(t, ve.Fields, 2, "should report both displayName and status errors")
}

func TestIsValidClientStatus(t *testing.T) {
	assert.True(t, IsValidClientStatus(ClientStatusActive))
	assert.True(t, IsValidClientStatus(ClientStatusSuspended))
	assert.True(t, IsValidClientStatus(ClientStatusDeleted))
	assert.False(t, IsValidClientStatus("invalid"))
	assert.False(t, IsValidClientStatus(""))
}
