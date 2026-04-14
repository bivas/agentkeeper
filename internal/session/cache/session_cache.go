// Package cache provides an optional in-process write-through cache for
// session validation lookups with configurable TTL and per-client invalidation.
package cache

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// SessionCache is a map-based in-process cache with RWMutex, configurable TTL,
// per-client invalidation, and lazy eviction on read.
type SessionCache struct {
	mu       sync.RWMutex
	entries  map[string]*domain.CacheEntry // keyed by tokenHash
	ttl      time.Duration
	disabled bool
}

// New creates a SessionCache. When disabled is true, all operations are no-ops
// and Get always returns a miss.
func New(ttl time.Duration, disabled bool) *SessionCache {
	return &SessionCache{
		entries:  make(map[string]*domain.CacheEntry),
		ttl:      ttl,
		disabled: disabled,
	}
}

func (c *SessionCache) Get(tokenHash string) (*domain.CacheEntry, bool) {
	if c.disabled {
		return nil, false
	}

	c.mu.RLock()
	entry, ok := c.entries[tokenHash]
	c.mu.RUnlock()

	if !ok {
		return nil, false
	}

	if time.Since(entry.LoadedAt) > c.ttl {
		c.mu.Lock()
		delete(c.entries, tokenHash)
		c.mu.Unlock()
		return nil, false
	}

	return entry, true
}

func (c *SessionCache) Store(entry *domain.CacheEntry) {
	if c.disabled {
		return
	}
	c.mu.Lock()
	c.entries[entry.TokenHash] = entry
	c.mu.Unlock()
}

func (c *SessionCache) InvalidateByClient(clientID uuid.UUID) {
	if c.disabled {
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
	return New(0, true)
}
