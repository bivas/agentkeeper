package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T014: unit tests covering all seed-list validation error codes from
// contracts/seeder-cli.md and contracts/seeds-yaml-schema.md.

func writeSeeds(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "seeds-*.yaml")
	require.NoError(t, err)
	_, err = f.WriteString(content)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	return f.Name()
}

func TestLoadSeeds_EmptySeedList(t *testing.T) {
	path := writeSeeds(t, "seeds: []\n")
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "EMPTY_SEED_LIST")
}

func TestLoadSeeds_NilSeedList(t *testing.T) {
	path := writeSeeds(t, "{}\n")
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "EMPTY_SEED_LIST")
}

func TestLoadSeeds_DuplicatePath(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/example
    value: "hello"
  - path: demo/example
    value: "world"
`)
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "DUPLICATE_PATH")
	assert.Contains(t, err.Error(), "demo/example")
}

func TestLoadSeeds_InvalidPath(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: /invalid/leading-slash
    value: "hello"
`)
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "INVALID_PATH")
}

func TestLoadSeeds_MissingValue(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/example
`)
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "MISSING_VALUE")
}

func TestLoadSeeds_BothValues(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/example
    value: "hello"
    value_base64: "aGVsbG8="
`)
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "BOTH_VALUES")
}

func TestLoadSeeds_InvalidBase64(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/example
    value_base64: "not-valid-base64!!!"
`)
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "INVALID_BASE64")
}

func TestLoadSeeds_ValueTooLarge(t *testing.T) {
	// 65 KiB > 64 KiB limit
	large := strings.Repeat("A", 65*1024)
	path := writeSeeds(t, "seeds:\n  - path: demo/large\n    value: \""+large+"\"\n")
	_, err := LoadSeeds(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "VALUE_TOO_LARGE")
}

func TestLoadSeeds_ValidValuePath(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/example
    value: "hello from the agentkeeper POC demo"
`)
	spec, err := LoadSeeds(path)
	require.NoError(t, err)
	require.Len(t, spec.Seeds, 1)
	assert.Equal(t, "demo/example", spec.Seeds[0].Path)
	assert.Equal(t, "hello from the agentkeeper POC demo", spec.Seeds[0].Value)
}

func TestLoadSeeds_ValidValueBase64Path(t *testing.T) {
	path := writeSeeds(t, `seeds:
  - path: demo/json-example
    value_base64: "eyJ0eXBlIjoiZGVtbyIsInZlcnNpb24iOjF9"
`)
	spec, err := LoadSeeds(path)
	require.NoError(t, err)
	require.Len(t, spec.Seeds, 1)
	assert.Equal(t, "demo/json-example", spec.Seeds[0].Path)
}

func TestLoadSeeds_FileNotFound(t *testing.T) {
	_, err := LoadSeeds(filepath.Join(t.TempDir(), "nonexistent.yaml"))
	require.Error(t, err)
}

func TestLoadSeeds_InvalidYAML(t *testing.T) {
	path := writeSeeds(t, "this: is: not: valid: yaml: {\n")
	_, err := LoadSeeds(path)
	require.Error(t, err)
}
