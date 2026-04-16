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
