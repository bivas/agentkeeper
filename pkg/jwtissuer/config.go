// Package jwtissuer provides in-process JWT signing for OpenBao auth bootstrap.
//
// Supported algorithms: RS256, ES256, HS256.
// PEM key bytes are zeroed after parsing to minimize exposure in memory.
package jwtissuer

import (
	"errors"
	"fmt"
	"time"
)

// Config holds the JWT issuer configuration.
//
// FR-090 removes the Subject field: the `sub` claim is no longer
// configured at issuer-construction time because the auth layer
// derives it per-login as "<issuer>/<role>" (see
// contracts/jwt-issuer.md §Payload and contracts/auth-method.md
// §Login flow). Callers that want to set a custom subject must do
// so via Issue's explicit `subject` argument.
type Config struct {
	Algorithm string        // "RS256" (default), "ES256", "HS256"
	Issuer    string        // JWT `iss` claim (default "agentkeeper-broker")
	Audience  string        // JWT `aud` claim (required)
	TTL       time.Duration // Token validity (default 5m)
}

// DefaultAlgorithm is the algorithm Validate falls back to when none is
// specified. Kept as exported symbols so other packages can cross-check
// the default in tests without redefining the string.
const (
	DefaultAlgorithm = "RS256"
	DefaultIssuer    = "agentkeeper-broker"
	DefaultTTL       = 5 * time.Minute
)

// Validate checks that the Config is complete and self-consistent. It also
// fills in the documented defaults for Algorithm, Issuer, and TTL when
// those fields are the zero value, so callers constructing a Config
// directly (outside of viper) see the same behavior (ME9 / V5).
func (c *Config) Validate() error {
	if c.Algorithm == "" {
		c.Algorithm = DefaultAlgorithm
	}
	switch c.Algorithm {
	case "RS256", "ES256", "HS256":
	default:
		return fmt.Errorf("jwtissuer: unsupported algorithm %q", c.Algorithm)
	}
	if c.Issuer == "" {
		c.Issuer = DefaultIssuer
	}
	if c.Audience == "" {
		return errors.New("jwtissuer: audience is required")
	}
	if c.TTL == 0 {
		c.TTL = DefaultTTL
	}
	if c.TTL <= 0 {
		return errors.New("jwtissuer: ttl must be positive")
	}
	return nil
}
