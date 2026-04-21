package jwtissuer

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validIssuerConfig() Config {
	return Config{
		Algorithm: "RS256",
		Issuer:    "agentkeeper-broker",
		Audience:  "openbao",
		TTL:       5 * time.Minute,
	}
}

func TestConfig_Validate_Valid(t *testing.T) {
	cfg := validIssuerConfig()
	require.NoError(t, cfg.Validate())
}

func TestConfig_Validate_AllAlgorithms(t *testing.T) {
	for _, alg := range []string{"RS256", "ES256", "HS256"} {
		t.Run(alg, func(t *testing.T) {
			cfg := validIssuerConfig()
			cfg.Algorithm = alg
			require.NoError(t, cfg.Validate())
		})
	}
}

func TestConfig_Validate_EmptyAlgorithm_DefaultsToRS256(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.Algorithm = ""
	require.NoError(t, cfg.Validate())
	assert.Equal(t, DefaultAlgorithm, cfg.Algorithm,
		"Validate should apply the documented RS256 default when Algorithm is empty")
}

func TestConfig_Validate_UnsupportedAlgorithm(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.Algorithm = "PS256"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported algorithm")
}

// FR-090 retired Config.Subject — the `sub` claim is derived per-call
// in Issue(subject) by the auth layer. The former
// TestConfig_Validate_MissingSubject is intentionally removed; the
// equivalent guarantee now lives in pkg/openbao/auth_test.go where
// the auth layer's subject derivation is tested end-to-end.

func TestConfig_Validate_MissingAudience(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.Audience = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "audience is required")
}

func TestConfig_Validate_ZeroTTL_DefaultsTo5m(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.TTL = 0
	require.NoError(t, cfg.Validate())
	assert.Equal(t, DefaultTTL, cfg.TTL,
		"Validate should apply the documented 5m default when TTL is zero")
}

func TestConfig_Validate_NegativeTTL(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.TTL = -1 * time.Second
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ttl must be positive")
}

func TestConfig_Validate_EmptyIssuerDefaults(t *testing.T) {
	cfg := validIssuerConfig()
	cfg.Issuer = ""
	require.NoError(t, cfg.Validate())
	assert.Equal(t, DefaultIssuer, cfg.Issuer,
		"Validate should apply the documented agentkeeper-broker default when Issuer is empty")
}
