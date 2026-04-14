package secret

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateName_ValidNames(t *testing.T) {
	valid := []string{
		"db-password",
		"payments/db-password",
		"a/b/c",
		"my.secret",
		"my_secret",
		"a",
		"ABC",
		"a1b2c3",
		"deep/nested/path/to/secret",
		"with-dashes-and_underscores.and.dots",
		strings.Repeat("x", maxNameLength),
	}
	for _, name := range valid {
		t.Run(name, func(t *testing.T) {
			err := ValidateName(name)
			assert.NoError(t, err, "expected valid name %q to pass", name)
		})
	}
}

func TestValidateName_Empty(t *testing.T) {
	err := ValidateName("")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestValidateName_TooLong(t *testing.T) {
	err := ValidateName(strings.Repeat("x", maxNameLength+1))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestValidateName_BoundaryLength(t *testing.T) {
	err := ValidateName(strings.Repeat("a", maxNameLength))
	assert.NoError(t, err, "name at max length should be valid")

	err = ValidateName("a")
	assert.NoError(t, err, "single-char name should be valid")
}

func TestValidateName_TraversalDoubleDot(t *testing.T) {
	cases := []string{
		"..",
		"../secret",
		"path/../secret",
		"path/to/../../secret",
		"secret/..",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			err := ValidateName(name)
			require.Error(t, err)
			assert.True(t, errors.Is(err, ErrInvalidName))
		})
	}
}

func TestValidateName_LeadingSlash(t *testing.T) {
	err := ValidateName("/leading")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestValidateName_TrailingSlash(t *testing.T) {
	err := ValidateName("trailing/")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestValidateName_ConsecutiveSlashes(t *testing.T) {
	err := ValidateName("path//to//secret")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestValidateName_InvalidChars(t *testing.T) {
	invalid := []string{
		"secret name",
		"secret\ttab",
		"secret\nnewline",
		"secret@special",
		"secret#hash",
		"secret$dollar",
		"secret%percent",
		"secret*star",
		"secret!bang",
		"secret?question",
		"secret=equals",
		"secret+plus",
		"secret{brace}",
		"secret[bracket]",
		"secret(paren)",
		"secret`backtick",
		"secret~tilde",
		"secret|pipe",
		"secret\\backslash",
		"secret:colon",
		"secret;semicolon",
		"secret\"quote",
		"secret'apostrophe",
		"secret<angle>",
		"secret,comma",
	}
	for _, name := range invalid {
		t.Run(name, func(t *testing.T) {
			err := ValidateName(name)
			require.Error(t, err, "expected invalid name %q to fail", name)
			assert.True(t, errors.Is(err, ErrInvalidName))
		})
	}
}

func TestValidateName_SingleDotAllowed(t *testing.T) {
	assert.NoError(t, ValidateName("path/to/.hidden"))
	assert.NoError(t, ValidateName(".env"))
	assert.NoError(t, ValidateName("my.secret.key"))
}
