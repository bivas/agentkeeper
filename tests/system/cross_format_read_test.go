//go:build system

package system

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T069: Verify that an encryption-enabled provider can read base64-format files.
// The Get() implementation dispatches on the version byte, not the provider codec.
func TestCrossFormat_EncryptedProviderReadsBase64File(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	expected := []byte("cross-format-secret-value")
	writeBase64SecretFile(t, env.baseDir, "b64-secret", expected)

	val, err := provider.Get(context.Background(), "b64-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data,
		"encrypted provider should decode base64-format files via version byte dispatch")
}
