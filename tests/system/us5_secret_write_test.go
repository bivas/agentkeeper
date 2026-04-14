//go:build system

package system

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/secret"
)

func TestUS5_PutAndGetRoundTrip(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	expected := []byte("my-super-secret-password")
	err := provider.Put(context.Background(), "db-password", expected)
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "db-password")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestUS5_PutOverwriteAndGet(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	err := provider.Put(context.Background(), "api-key", []byte("original-key"))
	require.NoError(t, err)

	err = provider.Put(context.Background(), "api-key", []byte("rotated-key"))
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "api-key")
	require.NoError(t, err)
	assert.Equal(t, []byte("rotated-key"), val.Data)
}

func TestUS5_DeleteThenGetNotFound(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	err := provider.Put(context.Background(), "temp-secret", []byte("temporary"))
	require.NoError(t, err)

	err = provider.Delete(context.Background(), "temp-secret")
	require.NoError(t, err)

	_, err = provider.Get(context.Background(), "temp-secret")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrNotFound))
}

func TestUS5_DeleteNonexistent(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	err := provider.Delete(context.Background(), "ghost-secret")
	require.Error(t, err)
	assert.True(t, errors.Is(err, secret.ErrNotFound))
}

func TestUS5_ConcurrentPutNoCorruption(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	const goroutines = 30
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			errs[idx] = provider.Put(context.Background(), "race-secret", []byte("concurrent-value"))
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		assert.NoError(t, e, "goroutine %d should not fail", i)
	}

	val, err := provider.Get(context.Background(), "race-secret")
	require.NoError(t, err)
	assert.Equal(t, []byte("concurrent-value"), val.Data,
		"final value should be consistent after concurrent writes")
}

func TestUS5_WriteAndDeleteAuditEvents(t *testing.T) {
	env := newSecretTestEnv(t)
	recorder := &recordingEmitter{}
	provider := env.newEncryptedProvider(t, secret.WithAuditEmitter(recorder))

	err := provider.Put(context.Background(), "audit-secret", []byte("audit-value"))
	require.NoError(t, err)

	err = provider.Delete(context.Background(), "audit-secret")
	require.NoError(t, err)

	require.GreaterOrEqual(t, len(recorder.events), 2,
		"expected at least write and delete audit events")

	var writeEvent, deleteEvent *secret.AuditEvent
	for i := range recorder.events {
		switch recorder.events[i].Action {
		case "secret.write":
			writeEvent = &recorder.events[i]
		case "secret.delete":
			deleteEvent = &recorder.events[i]
		}
	}

	require.NotNil(t, writeEvent, "expected secret.write audit event")
	assert.Equal(t, "audit-secret", writeEvent.TargetID)
	assert.Equal(t, "secret", writeEvent.TargetType)
	assert.Equal(t, "success", writeEvent.Result)
	assert.Equal(t, "file", writeEvent.Metadata["provider"])
	assert.Equal(t, "file", writeEvent.ActorID)

	require.NotNil(t, deleteEvent, "expected secret.delete audit event")
	assert.Equal(t, "audit-secret", deleteEvent.TargetID)
	assert.Equal(t, "secret", deleteEvent.TargetType)
	assert.Equal(t, "success", deleteEvent.Result)
	assert.Equal(t, "file", deleteEvent.Metadata["provider"])
	assert.Equal(t, "file", deleteEvent.ActorID)
}

func TestUS5_PutNestedPath(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newEncryptedProvider(t)

	expected := []byte("nested-secret-value")
	err := provider.Put(context.Background(), "services/payments/db-password", expected)
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "services/payments/db-password")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

func TestUS5_PutBase64ModeRoundTrip(t *testing.T) {
	env := newSecretTestEnv(t)
	provider := env.newBase64Provider(t)

	expected := []byte("base64-mode-value")
	err := provider.Put(context.Background(), "dev-secret", expected)
	require.NoError(t, err)

	val, err := provider.Get(context.Background(), "dev-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}
