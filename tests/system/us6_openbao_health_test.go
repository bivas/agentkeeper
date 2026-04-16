//go:build system

package system

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUS6_Health_HealthyServer(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "health-test",
	})

	provider := newTokenAuthProvider(t, env, 2, "secret", "")

	hs := provider.Health()
	assert.True(t, hs.Healthy)
	assert.Empty(t, hs.Reason)
}

func TestUS6_Health_SealedThenRecovered(t *testing.T) {
	env := newOpenBaoNonDevTestEnv(t)

	env.seedKVv2Secret(t, "db/password", map[string]interface{}{
		"password": "health-test",
	})

	provider := newTokenAuthProvider(t, env.openbaoTestEnv, 2, "secret", "")

	hs := provider.Health()
	require.True(t, hs.Healthy, "expected healthy before seal")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, env.client.Sys().SealWithContext(ctx))

	hs = provider.Health()
	assert.False(t, hs.Healthy, "expected unhealthy after seal")
	assert.Equal(t, "server sealed", hs.Reason)

	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	_, err := env.client.Sys().UnsealWithContext(ctx2, env.unsealKey)
	require.NoError(t, err)

	waitForOpenBao(t, env.client)

	hs = provider.Health()
	assert.True(t, hs.Healthy, "expected healthy after unseal")
	assert.Empty(t, hs.Reason)
}
