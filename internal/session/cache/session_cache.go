// Package cache provides an optional in-process write-through cache for
// session validation lookups with configurable TTL and per-client invalidation.
package cache

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// SessionCache is a map-based in-process cache with RWMutex, configurable TTL,
// per-client invalidation, and lazy eviction on read.
type SessionCache struct {
	mu          sync.RWMutex
	entries     map[string]*domain.CacheEntry // keyed by tokenHash
	ttl         time.Duration
	disabled    bool
	cacheHits   metric.Int64Counter
	cacheMisses metric.Int64Counter
}

// New creates a SessionCache. When disabled is true, all operations are no-ops
// and Get always returns a miss. Metrics are optional: a nil meter or failed
// instrument creation leaves counters nil.
func New(ttl time.Duration, disabled bool, meter metric.Meter) *SessionCache {
	c := &SessionCache{
		entries:  make(map[string]*domain.CacheEntry),
		ttl:      ttl,
		disabled: disabled,
	}
	if meter == nil {
		return c
	}
	var err error
	c.cacheHits, err = meter.Int64Counter("session_cache_hits_total",
		metric.WithDescription("Total session validation cache hits"),
	)
	if err != nil {
		c.cacheHits = nil
	}
	c.cacheMisses, err = meter.Int64Counter("session_cache_misses_total",
		metric.WithDescription("Total session validation cache misses"),
	)
	if err != nil {
		c.cacheMisses = nil
	}
	return c
}

// Get returns a cached validation entry for tokenHash and whether it was a hit.
// Expired entries are removed lazily and reported as misses.
func (c *SessionCache) Get(tokenHash string) (*domain.CacheEntry, bool) {
	if c == nil || c.disabled {
		return nil, false
	}

	ctx := context.Background()

	c.mu.RLock()
	entry, ok := c.entries[tokenHash]
	c.mu.RUnlock()

	if !ok {
		if c.cacheMisses != nil {
			c.cacheMisses.Add(ctx, 1)
		}
		return nil, false
	}

	if time.Since(entry.LoadedAt) > c.ttl {
		c.mu.Lock()
		current, exists := c.entries[tokenHash]
		if exists && current.LoadedAt.Equal(entry.LoadedAt) {
			delete(c.entries, tokenHash)
		}
		c.mu.Unlock()
		if c.cacheMisses != nil {
			c.cacheMisses.Add(ctx, 1)
		}
		return nil, false
	}

	if c.cacheHits != nil {
		c.cacheHits.Add(ctx, 1)
	}
	return entry, true
}

// Store inserts or replaces the cache entry keyed by entry.TokenHash.
func (c *SessionCache) Store(entry *domain.CacheEntry) {
	if c == nil || c.disabled {
		return
	}
	c.mu.Lock()
	c.entries[entry.TokenHash] = entry
	c.mu.Unlock()
}

// InvalidateByClient removes all entries belonging to clientID.
func (c *SessionCache) InvalidateByClient(clientID uuid.UUID) {
	if c == nil || c.disabled {
		return
	}
	c.mu.Lock()
	for k, e := range c.entries {
		if e.ClientID == clientID {
			delete(c.entries, k)
		}
	}
	c.mu.Unlock()
}

// Noop returns a SessionCache in disabled mode (all ops are no-ops).
func Noop() *SessionCache {
	return New(0, true, nil)
}
