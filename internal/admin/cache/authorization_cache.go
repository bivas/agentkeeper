// Package cache provides in-memory caching for authorization data.
package cache

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type cacheEntry struct {
	rules     []domain.PathRule
	expiresAt time.Time
}

// AuthorizationCache stores path rules per client with a configurable TTL.
// It is safe for concurrent use.
type AuthorizationCache struct {
	mu      sync.RWMutex
	entries map[uuid.UUID]cacheEntry
	ttl     time.Duration
}

// New creates an AuthorizationCache with the given TTL for each entry.
func New(ttl time.Duration) *AuthorizationCache {
	return &AuthorizationCache{
		entries: make(map[uuid.UUID]cacheEntry),
		ttl:     ttl,
	}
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
func (c *AuthorizationCache) Set(clientID uuid.UUID, rules []domain.PathRule) {
	c.mu.Lock()
	c.entries[clientID] = cacheEntry{
		rules:     rules,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

// Invalidate removes the cached entry for a specific client.
func (c *AuthorizationCache) Invalidate(clientID uuid.UUID) {
	c.mu.Lock()
	delete(c.entries, clientID)
	c.mu.Unlock()
}
