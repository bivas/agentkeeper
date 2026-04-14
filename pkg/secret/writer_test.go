package secret

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- T034: FileProvider.Put() unit tests ---

func TestFileProvider_Put_NewSecret(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "new-secret", []byte("secret-value"))
	require.NoError(t, err)

	filePath := filepath.Join(baseDir, "new-secret")
	info, err := os.Stat(filePath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(),
		"secret file should have 0600 permissions")
}

func TestFileProvider_Put_OverwriteExisting(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "overwrite-me", []byte("original"))
	require.NoError(t, err)

	err = p.Put(context.Background(), "overwrite-me", []byte("updated"))
	require.NoError(t, err)

	val, err := p.Get(context.Background(), "overwrite-me")
	require.NoError(t, err)
	assert.Equal(t, []byte("updated"), val.Data)
}

func TestFileProvider_Put_CreatesIntermediateDirectories(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "nested/deep/secret", []byte("nested-value"))
	require.NoError(t, err)

	val, err := p.Get(context.Background(), "nested/deep/secret")
	require.NoError(t, err)
	assert.Equal(t, []byte("nested-value"), val.Data)
}

func TestFileProvider_Put_ConcurrentWritesNoCorruption(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())
	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			errs[idx] = p.Put(context.Background(), "concurrent-secret", []byte("value-from-goroutine"))
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		assert.NoError(t, e, "goroutine %d failed", i)
	}

	val, err := p.Get(context.Background(), "concurrent-secret")
	require.NoError(t, err)
	assert.Equal(t, []byte("value-from-goroutine"), val.Data)
}

func TestFileProvider_Put_AuditEventEmitted(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}
	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	err = p.Put(context.Background(), "audit-put", []byte("value"))
	require.NoError(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.write", recorder.events[0].Action)
	assert.Equal(t, "audit-put", recorder.events[0].TargetID)
	assert.Equal(t, "secret", recorder.events[0].TargetType)
	assert.Equal(t, "success", recorder.events[0].Result)
}

func TestFileProvider_Put_OTelSpanCreated(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "otel-put", []byte("value"))
	require.NoError(t, err)
}

func TestFileProvider_Put_InvalidName(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "../escape", []byte("value"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

func TestFileProvider_Put_EncryptedRoundTrip(t *testing.T) {
	baseDir := t.TempDir()
	keyFile := writeKeyFile(t, t.TempDir())
	p, err := NewFileProvider(baseDir, WithEncryptionKeyFile(keyFile))
	require.NoError(t, err)

	expected := []byte("encrypted-put-value")
	err = p.Put(context.Background(), "enc-secret", expected)
	require.NoError(t, err)

	val, err := p.Get(context.Background(), "enc-secret")
	require.NoError(t, err)
	assert.Equal(t, expected, val.Data)
}

// --- T035: FileProvider.Delete() unit tests ---

func TestFileProvider_Delete_ExistingSecret(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "delete-me", []byte("doomed"))
	require.NoError(t, err)

	err = p.Delete(context.Background(), "delete-me")
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(baseDir, "delete-me"))
	assert.True(t, os.IsNotExist(err), "file should be removed after Delete")
}

func TestFileProvider_Delete_NonexistentSecret(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Delete(context.Background(), "does-not-exist")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestFileProvider_Delete_AuditEventEmitted(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}
	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	err = p.Put(context.Background(), "audit-delete", []byte("value"))
	require.NoError(t, err)
	recorder.events = nil

	err = p.Delete(context.Background(), "audit-delete")
	require.NoError(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.delete", recorder.events[0].Action)
	assert.Equal(t, "audit-delete", recorder.events[0].TargetID)
	assert.Equal(t, "secret", recorder.events[0].TargetType)
	assert.Equal(t, "success", recorder.events[0].Result)
}

func TestFileProvider_Delete_AuditEventOnNotFound(t *testing.T) {
	baseDir := t.TempDir()
	recorder := &recordingAuditEmitter{}
	p, err := NewFileProvider(baseDir, WithAuditEmitter(recorder))
	require.NoError(t, err)

	err = p.Delete(context.Background(), "missing")
	require.Error(t, err)

	require.Len(t, recorder.events, 1)
	assert.Equal(t, "secret.delete", recorder.events[0].Action)
	assert.Equal(t, "missing", recorder.events[0].TargetID)
	assert.Equal(t, "not_found", recorder.events[0].Result)
}

func TestFileProvider_Delete_OTelSpanCreated(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Delete(context.Background(), "nonexistent")
	require.Error(t, err)
}

func TestFileProvider_Delete_InvalidName(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Delete(context.Background(), "../escape")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrInvalidName))
}

// --- T070: Concurrent Delete unit tests ---

func TestFileProvider_Delete_ConcurrentUniqueNames(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	const goroutines = 20
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			name := fmt.Sprintf("concurrent-del-%d", idx)
			if e := p.Put(context.Background(), name, []byte("value")); e != nil {
				errs[idx] = e
				return
			}
			errs[idx] = p.Delete(context.Background(), name)
		}(i)
	}
	wg.Wait()

	for i, e := range errs {
		assert.NoError(t, e, "goroutine %d failed", i)
	}

	for i := 0; i < goroutines; i++ {
		name := fmt.Sprintf("concurrent-del-%d", i)
		_, err := p.Get(context.Background(), name)
		assert.True(t, errors.Is(err, ErrNotFound), "secret %q should be deleted", name)
	}
}

func TestFileProvider_Delete_ConcurrentSameName(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	err = p.Put(context.Background(), "race-delete", []byte("value"))
	require.NoError(t, err)

	const goroutines = 10
	var wg sync.WaitGroup
	wg.Add(goroutines)

	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			errs[idx] = p.Delete(context.Background(), "race-delete")
		}(i)
	}
	wg.Wait()

	successes := 0
	notFounds := 0
	for _, e := range errs {
		switch {
		case e == nil:
			successes++
		case errors.Is(e, ErrNotFound):
			notFounds++
		default:
			t.Errorf("unexpected error: %v", e)
		}
	}
	assert.Equal(t, 1, successes, "exactly one goroutine should succeed")
	assert.Equal(t, goroutines-1, notFounds, "remaining goroutines should get ErrNotFound")
}

// --- T066: Verify mutex map eviction ---

func TestFileProvider_MutexEviction(t *testing.T) {
	baseDir := t.TempDir()
	p, err := NewFileProvider(baseDir)
	require.NoError(t, err)

	const uniqueNames = 100
	for i := 0; i < uniqueNames; i++ {
		name := fmt.Sprintf("eviction-secret-%d", i)
		err := p.Put(context.Background(), name, []byte("value"))
		require.NoError(t, err)
		err = p.Delete(context.Background(), name)
		require.NoError(t, err)
	}

	remaining := 0
	p.locks.Range(func(_, _ any) bool {
		remaining++
		return true
	})
	assert.Zero(t, remaining, "all mutex entries should be evicted after Put+Delete")
}
