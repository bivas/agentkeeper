package cache

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func newEntry(tokenHash string, clientID uuid.UUID, status domain.SessionStatus, expiresAt time.Time) *domain.CacheEntry {
	return &domain.CacheEntry{
		TokenHash: tokenHash,
		SessionID: uuid.New(),
		ClientID:  clientID,
		Roles:     []string{"reader"},
		Status:    status,
		ExpiresAt: expiresAt,
		LoadedAt:  time.Now().UTC(),
	}
}

func TestSessionCache_StoreAndRetrieve(t *testing.T) {
	c := New(5*time.Minute, false, nil)
	clientID := uuid.New()
	entry := newEntry("abc123", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))

	c.Store(entry)

	got, ok := c.Get("abc123")
	require.True(t, ok)
	assert.Equal(t, entry.SessionID, got.SessionID)
	assert.Equal(t, clientID, got.ClientID)
	assert.Equal(t, domain.SessionStatusActive, got.Status)
}

func TestSessionCache_GetMiss(t *testing.T) {
	c := New(5*time.Minute, false, nil)

	got, ok := c.Get("nonexistent")
	assert.False(t, ok)
	assert.Nil(t, got)
}

func TestSessionCache_TTLExpiry_LazyEviction(t *testing.T) {
	c := New(50*time.Millisecond, false, nil)
	clientID := uuid.New()
	entry := newEntry("expire-me", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))

	c.Store(entry)

	got, ok := c.Get("expire-me")
	require.True(t, ok)
	assert.NotNil(t, got)

	time.Sleep(100 * time.Millisecond)

	got, ok = c.Get("expire-me")
	assert.False(t, ok, "entry should be evicted after TTL")
	assert.Nil(t, got)
}

func TestSessionCache_InvalidateByClient(t *testing.T) {
	c := New(5*time.Minute, false, nil)
	clientID := uuid.New()
	otherClientID := uuid.New()

	entry1 := newEntry("tok1", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))
	entry2 := newEntry("tok2", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))
	entry3 := newEntry("tok3", otherClientID, domain.SessionStatusActive, time.Now().Add(time.Hour))

	c.Store(entry1)
	c.Store(entry2)
	c.Store(entry3)

	c.InvalidateByClient(clientID)

	_, ok1 := c.Get("tok1")
	_, ok2 := c.Get("tok2")
	_, ok3 := c.Get("tok3")
	assert.False(t, ok1, "client entries should be evicted")
	assert.False(t, ok2, "client entries should be evicted")
	assert.True(t, ok3, "other client entry should remain")
}

func TestSessionCache_DisabledMode_Passthrough(t *testing.T) {
	c := New(5*time.Minute, true, nil)
	clientID := uuid.New()
	entry := newEntry("disabled-tok", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))

	c.Store(entry)

	got, ok := c.Get("disabled-tok")
	assert.False(t, ok, "disabled cache always returns miss")
	assert.Nil(t, got)
}

func TestSessionCache_DisabledMode_InvalidateIsNoop(_ *testing.T) {
	c := New(5*time.Minute, true, nil)
	c.InvalidateByClient(uuid.New())
}

// T074: Concurrent regression test for Store-during-eviction TOCTOU race.
// Goroutine A calls Get with an expired entry (triggers eviction path).
// Goroutine B calls Store with a fresh entry for the same tokenHash between
// RUnlock and Lock. The fresh entry must NOT be deleted.
func TestSessionCache_StoreDuringEviction_RaceCondition(t *testing.T) {
	const tokenHash = "race-tok"
	clientID := uuid.New()

	for i := 0; i < 100; i++ {
		c := New(50*time.Millisecond, false, nil)

		staleEntry := &domain.CacheEntry{
			TokenHash: tokenHash,
			SessionID: uuid.New(),
			ClientID:  clientID,
			Roles:     []string{"reader"},
			Status:    domain.SessionStatusActive,
			ExpiresAt: time.Now().Add(time.Hour),
			LoadedAt:  time.Now().Add(-time.Second),
		}
		c.Store(staleEntry)

		time.Sleep(60 * time.Millisecond)

		freshEntry := &domain.CacheEntry{
			TokenHash: tokenHash,
			SessionID: uuid.New(),
			ClientID:  clientID,
			Roles:     []string{"writer"},
			Status:    domain.SessionStatusActive,
			ExpiresAt: time.Now().Add(time.Hour),
			LoadedAt:  time.Now(),
		}

		var wg sync.WaitGroup
		wg.Add(2)

		go func() {
			defer wg.Done()
			c.Get(tokenHash)
		}()
		go func() {
			defer wg.Done()
			c.Store(freshEntry)
		}()

		wg.Wait()

		got, ok := c.Get(tokenHash)
		if ok {
			assert.Equal(t, freshEntry.SessionID, got.SessionID,
				"iteration %d: fresh entry must survive eviction of stale entry", i)
		}
	}
}

func TestSessionCache_OverwriteExistingEntry(t *testing.T) {
	c := New(5*time.Minute, false, nil)
	clientID := uuid.New()

	entry1 := newEntry("overwrite-tok", clientID, domain.SessionStatusActive, time.Now().Add(time.Hour))
	c.Store(entry1)

	entry2 := newEntry("overwrite-tok", clientID, domain.SessionStatusRevoked, time.Now().Add(time.Hour))
	entry2.SessionID = entry1.SessionID
	c.Store(entry2)

	got, ok := c.Get("overwrite-tok")
	require.True(t, ok)
	assert.Equal(t, domain.SessionStatusRevoked, got.Status)
}
