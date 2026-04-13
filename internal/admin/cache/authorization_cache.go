// Package cache provides in-memory caching for authorization data.
package cache

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type cacheEntry struct {
	rules     []domain.PathRule
	expiresAt time.Time
}

// AuthorizationCache stores path rules per client with a configurable TTL.
// It is safe for concurrent use. When maxSize > 0, Set sweeps expired entries
// upon reaching capacity to keep the cache bounded.
type AuthorizationCache struct {
	mu            sync.RWMutex
	entries       map[uuid.UUID]cacheEntry
	ttl           time.Duration
	maxSize       int
	rejectCounter metric.Int64Counter
}

// New creates an AuthorizationCache with the given TTL, maximum number of
// entries, and OTel meter. A maxSize of 0 means unlimited.
func New(ttl time.Duration, maxSize int, meter metric.Meter) (*AuthorizationCache, error) {
	rejectCounter, err := meter.Int64Counter("admin_authz_cache_rejections_total",
		metric.WithDescription("Authorization cache entries rejected due to hard cap"),
	)
	if err != nil {
		return nil, fmt.Errorf("create cache rejections counter: %w", err)
	}
	return &AuthorizationCache{
		entries:       make(map[uuid.UUID]cacheEntry),
		ttl:           ttl,
		maxSize:       maxSize,
		rejectCounter: rejectCounter,
	}, nil
}

// Get retrieves cached path rules for a client. Returns (nil, false) on miss or
// expiry. Expired entries are lazily evicted on read.
func (c *AuthorizationCache) Get(clientID uuid.UUID) ([]domain.PathRule, bool) {
	c.mu.RLock()
	entry, ok := c.entries[clientID]
	c.mu.RUnlock()

	if !ok {
		return nil, false
	}

	if time.Now().After(entry.expiresAt) {
		c.mu.Lock()
		if e, exists := c.entries[clientID]; exists && time.Now().After(e.expiresAt) {
			delete(c.entries, clientID)
		}
		c.mu.Unlock()
		return nil, false
	}

	return entry.rules, true
}

// Set stores path rules for a client, replacing any existing entry.
// If the cache is at maxSize capacity, expired entries are swept first.
// If still at capacity after sweep and the key is new, the entry is rejected
// (hard cap enforcement).
func (c *AuthorizationCache) Set(clientID uuid.UUID, rules []domain.PathRule) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.maxSize > 0 && len(c.entries) >= c.maxSize {
		if _, exists := c.entries[clientID]; !exists {
			c.sweepExpiredLocked()
			if len(c.entries) >= c.maxSize {
				c.rejectCounter.Add(context.Background(), 1)
				return
			}
		}
	}
	c.entries[clientID] = cacheEntry{
		rules:     rules,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// Len returns the current number of entries in the cache.
func (c *AuthorizationCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// Invalidate removes the cached entry for a specific client.
func (c *AuthorizationCache) Invalidate(clientID uuid.UUID) {
	c.mu.Lock()
	delete(c.entries, clientID)
	c.mu.Unlock()
}

// Sweep removes all expired entries from the cache.
func (c *AuthorizationCache) Sweep() {
	c.mu.Lock()
	c.sweepExpiredLocked()
	c.mu.Unlock()
}

// sweepExpiredLocked removes all expired entries. Caller must hold c.mu.
func (c *AuthorizationCache) sweepExpiredLocked() {
	now := time.Now()
	for id, entry := range c.entries {
		if now.After(entry.expiresAt) {
			delete(c.entries, id)
		}
	}
}
