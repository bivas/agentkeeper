package cache

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func sampleRules(clientID uuid.UUID) []domain.PathRule {
	return []domain.PathRule{
		{
			ID:          uuid.New(),
			ClientID:    clientID,
			Pattern:     "payments/db-password",
			PatternType: domain.PatternTypeExact,
			Effect:      "allow",
		},
		{
			ID:          uuid.New(),
			ClientID:    clientID,
			Pattern:     "payments/*",
			PatternType: domain.PatternTypePrefixWildcard,
			Effect:      "allow",
		},
	}
}

func TestAuthorizationCache_SetAndGet(t *testing.T) {
	cache := New(30 * time.Second)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	cache.Set(clientID, rules)

	got, ok := cache.Get(clientID)
	require.True(t, ok, "expected cache hit")
	assert.Equal(t, rules, got)
}

func TestAuthorizationCache_Miss(t *testing.T) {
	cache := New(30 * time.Second)

	got, ok := cache.Get(uuid.New())
	assert.False(t, ok, "expected cache miss")
	assert.Nil(t, got)
}

func TestAuthorizationCache_TTLExpiry(t *testing.T) {
	cache := New(50 * time.Millisecond)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	cache.Set(clientID, rules)

	got, ok := cache.Get(clientID)
	require.True(t, ok, "expected cache hit before TTL")
	assert.Equal(t, rules, got)

	time.Sleep(80 * time.Millisecond)

	got, ok = cache.Get(clientID)
	assert.False(t, ok, "expected cache miss after TTL")
	assert.Nil(t, got)
}

func TestAuthorizationCache_ExplicitInvalidation(t *testing.T) {
	cache := New(30 * time.Second)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	cache.Set(clientID, rules)
	cache.Invalidate(clientID)

	got, ok := cache.Get(clientID)
	assert.False(t, ok, "expected cache miss after invalidation")
	assert.Nil(t, got)
}

func TestAuthorizationCache_InvalidateNonExistent(t *testing.T) {
	cache := New(30 * time.Second)
	cache.Invalidate(uuid.New())
}

func TestAuthorizationCache_OverwriteEntry(t *testing.T) {
	cache := New(30 * time.Second)
	clientID := uuid.New()

	rules1 := sampleRules(clientID)
	cache.Set(clientID, rules1)

	rules2 := []domain.PathRule{
		{
			ID:          uuid.New(),
			ClientID:    clientID,
			Pattern:     "secrets/*",
			PatternType: domain.PatternTypePrefixWildcard,
			Effect:      "allow",
		},
	}
	cache.Set(clientID, rules2)

	got, ok := cache.Get(clientID)
	require.True(t, ok)
	assert.Equal(t, rules2, got)
}

func TestAuthorizationCache_MultipleClients(t *testing.T) {
	cache := New(30 * time.Second)
	client1 := uuid.New()
	client2 := uuid.New()

	rules1 := sampleRules(client1)
	rules2 := []domain.PathRule{{
		ID:       uuid.New(),
		ClientID: client2,
		Pattern:  "other/*",
		Effect:   "allow",
	}}

	cache.Set(client1, rules1)
	cache.Set(client2, rules2)

	got1, ok := cache.Get(client1)
	require.True(t, ok)
	assert.Equal(t, rules1, got1)

	got2, ok := cache.Get(client2)
	require.True(t, ok)
	assert.Equal(t, rules2, got2)

	cache.Invalidate(client1)

	_, ok = cache.Get(client1)
	assert.False(t, ok, "client1 should be invalidated")

	got2, ok = cache.Get(client2)
	require.True(t, ok, "client2 should still be cached")
	assert.Equal(t, rules2, got2)
}

func TestAuthorizationCache_ConcurrentReadWrite(t *testing.T) {
	cache := New(30 * time.Second)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	var wg sync.WaitGroup
	const goroutines = 50

	for i := range goroutines {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			if n%3 == 0 {
				cache.Set(clientID, rules)
			} else if n%3 == 1 {
				cache.Get(clientID)
			} else {
				cache.Invalidate(clientID)
			}
		}(i)
	}

	wg.Wait()
}

func TestAuthorizationCache_LazyEviction(t *testing.T) {
	cache := New(50 * time.Millisecond)
	client1 := uuid.New()
	client2 := uuid.New()

	cache.Set(client1, sampleRules(client1))
	cache.Set(client2, sampleRules(client2))

	time.Sleep(80 * time.Millisecond)

	_, ok := cache.Get(client1)
	assert.False(t, ok, "expired entry should be evicted on read")

	_, ok = cache.Get(client2)
	assert.False(t, ok, "expired entry should be evicted on read")
}
