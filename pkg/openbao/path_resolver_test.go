package openbao

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolvePath_NoPrefix(t *testing.T) {
	resolved, err := ResolvePath("db/password", "")
	require.NoError(t, err)
	assert.Equal(t, "db/password", resolved)
}

func TestResolvePath_WithPrefix(t *testing.T) {
	resolved, err := ResolvePath("db/password", "agentkeeper")
	require.NoError(t, err)
	assert.Equal(t, "agentkeeper/db/password", resolved)
}

func TestResolvePath_NestedPrefix(t *testing.T) {
	resolved, err := ResolvePath("key", "team/prod")
	require.NoError(t, err)
	assert.Equal(t, "team/prod/key", resolved)
}

func TestResolvePath_SimpleName(t *testing.T) {
	resolved, err := ResolvePath("password", "")
	require.NoError(t, err)
	assert.Equal(t, "password", resolved)
}

func TestResolvePath_InvalidName_Empty(t *testing.T) {
	_, err := ResolvePath("", "prefix")
	require.Error(t, err)
}

func TestResolvePath_InvalidName_DotDot(t *testing.T) {
	_, err := ResolvePath("../escape", "")
	require.Error(t, err)
}

func TestResolvePath_InvalidName_LeadingSlash(t *testing.T) {
	_, err := ResolvePath("/absolute", "")
	require.Error(t, err)
}

func TestResolvePath_InvalidName_TrailingSlash(t *testing.T) {
	_, err := ResolvePath("trailing/", "")
	require.Error(t, err)
}

func TestResolvePath_InvalidName_DoubleSlash(t *testing.T) {
	_, err := ResolvePath("a//b", "")
	require.Error(t, err)
}

func TestResolvePath_PrefixTrailingSlash(t *testing.T) {
	_, err := ResolvePath("key", "prefix/")
	require.Error(t, err)
}

// --- T074: Path traversal attempts combined with a non-empty prefix ---

func TestResolvePath_TraversalWithPrefix_Rejected(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"parent_traversal", "../../etc/passwd"},
		{"nested_traversal", "team/../../etc/passwd"},
		{"absolute_leak", "/etc/passwd"},
		{"double_slash", "team//etc/passwd"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolvePath(tc.input, "agentkeeper")
			require.Error(t, err, "prefix=%q name=%q must not resolve", "agentkeeper", tc.input)
		})
	}
}

// --- T138: direct coverage of the extracted validatePathPrefix helper
// (R4-M1). ResolvePath already exercises the integration path via
// TestResolvePath_PrefixTrailingSlash and TestResolvePath_TraversalWith
// Prefix_Rejected; these tests pin the helper's direct contract so a
// future caller that bypasses Config.Validate + ResolvePath still has
// regression coverage.

func TestValidatePathPrefix_HappyPaths(t *testing.T) {
	cases := []string{
		"agentkeeper",
		"team/prod",
		"team/prod/app",
		"a.b",
		"a-b_c",
	}
	for _, prefix := range cases {
		t.Run(prefix, func(t *testing.T) {
			require.NoError(t, validatePathPrefix(prefix))
		})
	}
}

func TestValidatePathPrefix_RejectsBadInputs(t *testing.T) {
	cases := []struct {
		name     string
		prefix   string
		contains string
	}{
		{"empty", "", "must not be empty"},
		{"leading_slash", "/agentkeeper", "must not start with '/'"},
		{"trailing_slash", "agentkeeper/", "must not end with '/'"},
		{"double_slash", "team//prod", "must not contain '//'"},
		{"parent_traversal", "team/..", "must not contain '..' segment"},
		{"mid_traversal", "team/../prod", "must not contain '..' segment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePathPrefix(tc.prefix)
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.contains)
		})
	}
}
