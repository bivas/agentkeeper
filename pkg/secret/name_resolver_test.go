package secret

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resolveDir(t *testing.T, dir string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	return resolved
}

func TestExplicitMapResolver_MappedName(t *testing.T) {
	baseDir := t.TempDir()
	resolved := resolveDir(t, baseDir)
	mappings := map[string]string{
		"db-password": "db-password.secret",
	}
	r, err := newExplicitMapResolver(baseDir, mappings)
	require.NoError(t, err)

	path, err := r.Resolve("db-password")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "db-password.secret"), path)
}

func TestExplicitMapResolver_UnmappedName(t *testing.T) {
	baseDir := t.TempDir()
	mappings := map[string]string{
		"db-password": "db-password.secret",
	}
	r, err := newExplicitMapResolver(baseDir, mappings)
	require.NoError(t, err)

	_, err = r.Resolve("unknown-secret")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestExplicitMapResolver_MappedPathOutsideBaseDir(t *testing.T) {
	baseDir := t.TempDir()
	mappings := map[string]string{
		"escape": "../../../etc/passwd",
	}
	_, err := newExplicitMapResolver(baseDir, mappings)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPathTraversal))
}

func TestExplicitMapResolver_NestedMapping(t *testing.T) {
	baseDir := t.TempDir()
	resolved := resolveDir(t, baseDir)
	mappings := map[string]string{
		"payments/db-password": "payments/db-password.secret",
	}
	r, err := newExplicitMapResolver(baseDir, mappings)
	require.NoError(t, err)

	path, err := r.Resolve("payments/db-password")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "payments/db-password.secret"), path)
}

func TestExplicitMapResolver_SymlinkEscape(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()

	err := os.Symlink(outsideDir, filepath.Join(baseDir, "escape-target"))
	require.NoError(t, err)

	mappings := map[string]string{
		"sneaky": "escape-target",
	}
	r, err := newExplicitMapResolver(baseDir, mappings)
	require.NoError(t, err)

	_, err = r.Resolve("sneaky")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPathTraversal))
}

func TestExplicitMapResolver_EvalSymlinksFailure(t *testing.T) {
	mappings := map[string]string{
		"db-password": "db-password.secret",
	}
	_, err := newExplicitMapResolver("/nonexistent/base/dir", mappings)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrBaseDirInaccessible))
}

func TestConventionResolver_SimpleName(t *testing.T) {
	baseDir := t.TempDir()
	resolved := resolveDir(t, baseDir)
	r, err := newConventionResolver(baseDir)
	require.NoError(t, err)

	path, err := r.Resolve("db-password")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "db-password"), path)
}

func TestConventionResolver_NestedName(t *testing.T) {
	baseDir := t.TempDir()
	resolved := resolveDir(t, baseDir)
	err := os.MkdirAll(filepath.Join(baseDir, "a", "b"), 0o700)
	require.NoError(t, err)

	r, err := newConventionResolver(baseDir)
	require.NoError(t, err)

	path, err := r.Resolve("a/b/c")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "a", "b", "c"), path)
}

func TestConventionResolver_SymlinkEscape(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()

	err := os.Symlink(outsideDir, filepath.Join(baseDir, "escape"))
	require.NoError(t, err)

	r, err := newConventionResolver(baseDir)
	require.NoError(t, err)

	_, err = r.Resolve("escape")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrPathTraversal))
}

func TestConventionResolver_ContainmentPass(t *testing.T) {
	baseDir := t.TempDir()
	resolved := resolveDir(t, baseDir)
	secretFile := filepath.Join(baseDir, "my-secret")
	err := os.WriteFile(secretFile, []byte("data"), 0o600)
	require.NoError(t, err)

	r, err := newConventionResolver(baseDir)
	require.NoError(t, err)

	path, err := r.Resolve("my-secret")
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(resolved, "my-secret"), path)
}

func TestIsContained(t *testing.T) {
	assert.True(t, isContained("/base", "/base/child"))
	assert.True(t, isContained("/base", "/base/a/b/c"))
	assert.False(t, isContained("/base", "/other/child"))
	assert.False(t, isContained("/base", "/base/../other"))
	assert.True(t, isContained("/base", "/base"))
}
