package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validRole() *Role {
	return &Role{
		ID:   uuid.New(),
		Name: "reader",
	}
}

func TestRole_Validate_Valid(t *testing.T) {
	r := validRole()
	assert.NoError(t, r.Validate())
}

func TestRole_Validate_EmptyName(t *testing.T) {
	r := validRole()
	r.Name = ""
	err := r.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "name", ve.Fields[0].Field)
	assert.Contains(t, ve.Fields[0].Message, "must not be empty")
}

func TestRole_Validate_NameTooLong(t *testing.T) {
	r := validRole()
	r.Name = strings.Repeat("a", 65)
	err := r.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestRole_Validate_NameExactMax(t *testing.T) {
	r := validRole()
	r.Name = strings.Repeat("a", 64)
	assert.NoError(t, r.Validate())
}

func TestRole_Validate_UppercaseName(t *testing.T) {
	r := validRole()
	r.Name = "Admin"
	err := r.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Contains(t, ve.Fields[0].Message, "lowercase")
}

func TestRole_Validate_MixedCaseName(t *testing.T) {
	r := validRole()
	r.Name = "superAdmin"
	err := r.Validate()
	require.Error(t, err)
}

func TestRole_Validate_ValidNames(t *testing.T) {
	names := []string{"reader", "writer", "admin", "secret-rotator", "my_role", "role123"}
	for _, n := range names {
		r := &Role{ID: uuid.New(), Name: n}
		assert.NoError(t, r.Validate(), "name %q should be valid", n)
	}
}
