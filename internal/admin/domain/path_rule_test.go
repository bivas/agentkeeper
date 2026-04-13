package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validPathRule() *PathRule {
	return &PathRule{
		ID:       uuid.New(),
		ClientID: uuid.New(),
		Pattern:  "payments/db-password",
		Effect:   "allow",
	}
}

func TestPathRule_Validate_ValidExact(t *testing.T) {
	pr := validPathRule()
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_ValidWildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/*"
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_ValidNestedWildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "services/payments/secrets/*"
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_EmptyPattern(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = ""
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "pattern", ve.Fields[0].Field)
}

func TestPathRule_Validate_PatternTooLong(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = strings.Repeat("a", 513)
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestPathRule_Validate_PatternExactMax(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = strings.Repeat("a", 512)
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_InvalidCharacters(t *testing.T) {
	cases := []string{"path with spaces", "path?query", "path#hash", "path@at", "path!bang"}
	for _, p := range cases {
		pr := validPathRule()
		pr.Pattern = p
		err := pr.Validate()
		require.Error(t, err, "pattern %q should be invalid", p)
		assert.True(t, IsValidationError(err))
	}
}

func TestPathRule_Validate_WildcardNotLast(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/*/secrets"
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestPathRule_Validate_WildcardNotAfterSlash(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments*"
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestPathRule_Validate_JustWildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "*"
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
}

func TestPathRule_Validate_ValidPatterns(t *testing.T) {
	patterns := []string{
		"secrets/db-password",
		"team-a/secrets/*",
		"a.b.c/d-e_f",
		"foo/bar/baz",
	}
	for _, p := range patterns {
		pr := validPathRule()
		pr.Pattern = p
		assert.NoError(t, pr.Validate(), "pattern %q should be valid", p)
	}
}

func TestDerivePatternType(t *testing.T) {
	tests := []struct {
		pattern  string
		expected PatternType
	}{
		{"payments/db-password", PatternTypeExact},
		{"payments/*", PatternTypePrefixWildcard},
		{"services/payments/secrets/*", PatternTypePrefixWildcard},
		{"single", PatternTypeExact},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.expected, DerivePatternType(tt.pattern), "pattern=%q", tt.pattern)
	}
}
