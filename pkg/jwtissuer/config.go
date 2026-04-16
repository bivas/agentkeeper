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
type Config struct {
	Algorithm string        // "RS256" (default), "ES256", "HS256"
	Issuer    string        // JWT `iss` claim (default "agentkeeper-broker")
	Subject   string        // JWT `sub` claim (required)
	Audience  string        // JWT `aud` claim (required)
	TTL       time.Duration // Token validity (default 5m)
}

// Validate checks that the Config is complete and self-consistent.
func (c *Config) Validate() error {
	switch c.Algorithm {
	case "RS256", "ES256", "HS256":
	case "":
		return errors.New("jwtissuer: algorithm is required")
	default:
		return fmt.Errorf("jwtissuer: unsupported algorithm %q", c.Algorithm)
	}
	if c.Subject == "" {
		return errors.New("jwtissuer: subject is required")
	}
	if c.Audience == "" {
		return errors.New("jwtissuer: audience is required")
	}
	if c.TTL <= 0 {
		return errors.New("jwtissuer: ttl must be positive")
	}
	return nil
}
