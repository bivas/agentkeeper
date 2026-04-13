package cache

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func mustNew(ttl time.Duration, maxSize int) *AuthorizationCache {
	c, err := New(ttl, maxSize, noop.Meter{})
	if err != nil {
		panic("mustNew: " + err.Error())
	}
	return c
}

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
	cache := mustNew(30*time.Second, 0)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	cache.Set(clientID, rules)

	got, ok := cache.Get(clientID)
	require.True(t, ok, "expected cache hit")
	assert.Equal(t, rules, got)
}

func TestAuthorizationCache_Miss(t *testing.T) {
	cache := mustNew(30*time.Second, 0)

	got, ok := cache.Get(uuid.New())
	assert.False(t, ok, "expected cache miss")
	assert.Nil(t, got)
}

func TestAuthorizationCache_TTLExpiry(t *testing.T) {
	cache := mustNew(50*time.Millisecond, 0)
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
	cache := mustNew(30*time.Second, 0)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	cache.Set(clientID, rules)
	cache.Invalidate(clientID)

	got, ok := cache.Get(clientID)
	assert.False(t, ok, "expected cache miss after invalidation")
	assert.Nil(t, got)
}

func TestAuthorizationCache_InvalidateNonExistent(_ *testing.T) {
	cache := mustNew(30*time.Second, 0)
	cache.Invalidate(uuid.New())
}

func TestAuthorizationCache_OverwriteEntry(t *testing.T) {
	cache := mustNew(30*time.Second, 0)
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
	cache := mustNew(30*time.Second, 0)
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

func TestAuthorizationCache_ConcurrentReadWrite(_ *testing.T) {
	cache := mustNew(30*time.Second, 0)
	clientID := uuid.New()
	rules := sampleRules(clientID)

	var wg sync.WaitGroup
	const goroutines = 50

	for i := range goroutines {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			switch n % 3 {
			case 0:
				cache.Set(clientID, rules)
			case 1:
				cache.Get(clientID)
			default:
				cache.Invalidate(clientID)
			}
		}(i)
	}

	wg.Wait()
}

func TestAuthorizationCache_MaxSize_SweepOnCapacity(t *testing.T) {
	c := mustNew(1*time.Second, 2)
	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	c.Set(id1, sampleRules(id1))
	c.Set(id2, sampleRules(id2))

	// Cache is at capacity (2). Make id1 expired.
	c.mu.Lock()
	e := c.entries[id1]
	e.expiresAt = time.Now().Add(-1 * time.Second)
	c.entries[id1] = e
	c.mu.Unlock()

	// Set id3 should trigger sweep, evict expired id1, then succeed
	c.Set(id3, sampleRules(id3))

	c.mu.RLock()
	assert.LessOrEqual(t, len(c.entries), 2, "cache must not exceed maxSize")
	c.mu.RUnlock()

	_, ok := c.Get(id1)
	assert.False(t, ok, "expired entry should have been swept")

	_, ok = c.Get(id2)
	assert.True(t, ok, "non-expired entry should remain")

	_, ok = c.Get(id3)
	assert.True(t, ok, "new entry should be present")
}

func TestAuthorizationCache_DoesNotGrowBeyondMaxSize(t *testing.T) {
	maxSize := 3
	c := mustNew(50*time.Millisecond, maxSize)

	for i := range 10 {
		id := uuid.New()
		c.Set(id, sampleRules(id))
		if i >= maxSize {
			// Wait for TTL to expire so sweep can reclaim entries
			time.Sleep(60 * time.Millisecond)
		}
	}

	c.mu.RLock()
	size := len(c.entries)
	c.mu.RUnlock()

	assert.LessOrEqual(t, size, maxSize, "cache must not exceed maxSize")
}

func TestAuthorizationCache_Sweep_RemovesAllExpired(t *testing.T) {
	c := mustNew(50*time.Millisecond, 100)
	ids := make([]uuid.UUID, 5)
	for i := range ids {
		ids[i] = uuid.New()
		c.Set(ids[i], sampleRules(ids[i]))
	}

	time.Sleep(80 * time.Millisecond)

	// Add one fresh entry
	freshID := uuid.New()
	c.Set(freshID, sampleRules(freshID))

	c.Sweep()

	c.mu.RLock()
	assert.Equal(t, 1, len(c.entries), "only the fresh entry should remain after sweep")
	c.mu.RUnlock()

	_, ok := c.Get(freshID)
	assert.True(t, ok, "fresh entry should survive sweep")
}

// --- T145: Hard cap enforcement ---

func TestAuthorizationCache_HardCap_AllFresh_RejectsNew(t *testing.T) {
	c := mustNew(30*time.Second, 2)
	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	c.Set(id1, sampleRules(id1))
	c.Set(id2, sampleRules(id2))

	// Both entries are fresh; cache is at capacity
	c.Set(id3, sampleRules(id3))

	// id3 should NOT be inserted (reject-on-full hard cap)
	_, ok := c.Get(id3)
	assert.False(t, ok, "new entry should be rejected when cache is full with all fresh entries")

	assert.Equal(t, 2, c.Len(), "cache size should remain at maxSize")
}

func TestAuthorizationCache_HardCap_WithExpired_SweepsThenInserts(t *testing.T) {
	c := mustNew(1*time.Second, 2)
	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	c.Set(id1, sampleRules(id1))
	c.Set(id2, sampleRules(id2))

	// Expire id1
	c.mu.Lock()
	e := c.entries[id1]
	e.expiresAt = time.Now().Add(-1 * time.Second)
	c.entries[id1] = e
	c.mu.Unlock()

	c.Set(id3, sampleRules(id3))

	_, ok := c.Get(id3)
	assert.True(t, ok, "new entry should be inserted after sweeping expired entries")

	_, ok = c.Get(id1)
	assert.False(t, ok, "expired entry should have been swept")

	assert.LessOrEqual(t, c.Len(), 2, "cache must not exceed maxSize")
}

func TestAuthorizationCache_HardCap_ExistingKeyUpdate_Succeeds(t *testing.T) {
	c := mustNew(30*time.Second, 2)
	id1 := uuid.New()
	id2 := uuid.New()

	c.Set(id1, sampleRules(id1))
	c.Set(id2, sampleRules(id2))

	newRules := []domain.PathRule{{
		ID:       uuid.New(),
		ClientID: id1,
		Pattern:  "updated/*",
		Effect:   "allow",
	}}
	c.Set(id1, newRules)

	got, ok := c.Get(id1)
	require.True(t, ok, "existing key update should succeed at capacity")
	assert.Equal(t, newRules, got)
	assert.Equal(t, 2, c.Len(), "cache size should remain at maxSize")
}

func TestAuthorizationCache_Len(t *testing.T) {
	c := mustNew(30*time.Second, 0)
	assert.Equal(t, 0, c.Len())

	id1 := uuid.New()
	c.Set(id1, sampleRules(id1))
	assert.Equal(t, 1, c.Len())

	id2 := uuid.New()
	c.Set(id2, sampleRules(id2))
	assert.Equal(t, 2, c.Len())

	c.Invalidate(id1)
	assert.Equal(t, 1, c.Len())
}

// --- T174: Cache rejection telemetry ---

func TestAuthorizationCache_HardCap_AllFresh_IncrementsRejectionCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	c, err := New(30*time.Second, 2, meter)
	require.NoError(t, err)

	id1 := uuid.New()
	id2 := uuid.New()
	id3 := uuid.New()

	c.Set(id1, sampleRules(id1))
	c.Set(id2, sampleRules(id2))

	// Both entries fresh; cache at capacity — this should be rejected
	c.Set(id3, sampleRules(id3))

	_, ok := c.Get(id3)
	assert.False(t, ok, "new entry should be rejected when cache is full with all fresh entries")

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCacheRejectionSum(rm)
	assert.Equal(t, int64(1), val, "rejection counter should be incremented")
}

func TestAuthorizationCache_BelowCapacity_NoRejectionCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	c, err := New(30*time.Second, 5, meter)
	require.NoError(t, err)

	id1 := uuid.New()
	c.Set(id1, sampleRules(id1))

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCacheRejectionSum(rm)
	assert.Equal(t, int64(0), val, "rejection counter should NOT be incremented when below capacity")
}

func findCacheRejectionSum(rm metricdata.ResourceMetrics) int64 {
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "admin_authz_cache_rejections_total" {
				if sum, ok := m.Data.(metricdata.Sum[int64]); ok {
					var total int64
					for _, dp := range sum.DataPoints {
						total += dp.Value
					}
					return total
				}
			}
		}
	}
	return 0
}

func TestAuthorizationCache_LazyEviction(t *testing.T) {
	cache := mustNew(50*time.Millisecond, 0)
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
