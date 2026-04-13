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
		ID:          uuid.New(),
		ClientID:    uuid.New(),
		Pattern:     "payments/db-password",
		PatternType: PatternTypeExact,
		Effect:      "allow",
	}
}

func TestPathRule_Validate_ValidExact(t *testing.T) {
	pr := validPathRule()
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_ValidWildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/*"
	pr.PatternType = PatternTypePrefixWildcard
	assert.NoError(t, pr.Validate())
}

func TestPathRule_Validate_ValidNestedWildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "services/payments/secrets/*"
	pr.PatternType = PatternTypePrefixWildcard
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
		pr.PatternType = DerivePatternType(p)
		assert.NoError(t, pr.Validate(), "pattern %q should be valid", p)
	}
}

// T101: PatternType must equal DerivePatternType(Pattern).

func TestPathRule_Validate_PatternTypeMismatch_Exact(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/db-password"
	pr.PatternType = PatternTypePrefixWildcard
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "patternType", ve.Fields[0].Field)
}

func TestPathRule_Validate_PatternTypeMismatch_Wildcard(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/*"
	pr.PatternType = PatternTypeExact
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	assert.Equal(t, "patternType", ve.Fields[0].Field)
}

func TestPathRule_Validate_EmptyPatternType(t *testing.T) {
	pr := validPathRule()
	pr.PatternType = ""
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	found := false
	for _, f := range ve.Fields {
		if f.Field == "patternType" {
			found = true
		}
	}
	assert.True(t, found, "should have patternType error")
}

func TestPathRule_Validate_CorrectPatternType(t *testing.T) {
	pr := validPathRule()
	pr.Pattern = "payments/db-password"
	pr.PatternType = PatternTypeExact
	assert.NoError(t, pr.Validate())

	pr2 := validPathRule()
	pr2.Pattern = "payments/*"
	pr2.PatternType = PatternTypePrefixWildcard
	assert.NoError(t, pr2.Validate())
}

// T101: Effect must be "allow".

func TestPathRule_Validate_EffectNotAllow(t *testing.T) {
	pr := validPathRule()
	pr.Effect = "deny"
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	found := false
	for _, f := range ve.Fields {
		if f.Field == "effect" {
			found = true
		}
	}
	assert.True(t, found, "should have effect error")
}

func TestPathRule_Validate_EmptyEffect(t *testing.T) {
	pr := validPathRule()
	pr.Effect = ""
	err := pr.Validate()
	require.Error(t, err)
	assert.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	found := false
	for _, f := range ve.Fields {
		if f.Field == "effect" {
			found = true
		}
	}
	assert.True(t, found, "should have effect error")
}

func TestPathRule_Validate_EffectAllow(t *testing.T) {
	pr := validPathRule()
	pr.Effect = "allow"
	assert.NoError(t, pr.Validate())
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
