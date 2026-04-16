//go:build system

package system

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
)

func newJWTAuthProvider(t *testing.T, env *openbaoTestEnv, keyFile, algorithm, role, audience string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				SigningKeyFile: keyFile,
				Algorithm:      algorithm,
				Issuer:         "agentkeeper-broker",
				Subject:        "secret-broker-test",
				Audience:       audience,
				TTL:            5 * time.Minute,
				Role:           role,
			},
		},
	}
	provider, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })
	return provider
}

func TestUS2_OpenBao_JWTAuth_RS256(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	kp := generateRSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM:  string(kp.PublicPEM),
		RoleName:      "test-role",
		BoundAud:      "openbao",
		TokenPolicies: []string{"default"},
	})

	env.seedKVv2Secret(t, "jwt-test/secret", map[string]interface{}{
		"api_key": "jwt-rs256-value",
	})

	provider := newJWTAuthProvider(t, env, keyFile, "RS256", "test-role", "openbao")

	sv, err := provider.Get(context.Background(), "jwt-test/secret")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "jwt-rs256-value", data["api_key"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS2_OpenBao_JWTAuth_ES256(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	kp := generateECDSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "ecdsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM:  string(kp.PublicPEM),
		RoleName:      "ecdsa-role",
		BoundAud:      "openbao",
		TokenPolicies: []string{"default"},
	})

	env.seedKVv2Secret(t, "jwt-test/ecdsa", map[string]interface{}{
		"token": "jwt-es256-value",
	})

	provider := newJWTAuthProvider(t, env, keyFile, "ES256", "ecdsa-role", "openbao")

	sv, err := provider.Get(context.Background(), "jwt-test/ecdsa")
	require.NoError(t, err)

	data := parseSecretData(t, sv.Data)
	assert.Equal(t, "jwt-es256-value", data["token"])
	verifySecretMetadata(t, sv.Metadata)
}

func TestUS2_OpenBao_JWTAuth_ProviderName(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	kp := generateRSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM: string(kp.PublicPEM),
		RoleName:     "name-role",
		BoundAud:     "openbao",
	})

	provider := newJWTAuthProvider(t, env, keyFile, "RS256", "name-role", "openbao")
	assert.Equal(t, "openbao", provider.Name())
}

func TestUS2_OpenBao_JWTAuth_WrongKey_Rejected(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	configKP := generateRSAKeyPair(t)
	wrongKP := generateRSAKeyPair(t)
	wrongKeyFile := writeKeyFile(t, wrongKP.PrivatePEM, "wrong-rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM: string(configKP.PublicPEM),
		RoleName:     "wrong-key-role",
		BoundAud:     "openbao",
	})

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				SigningKeyFile: wrongKeyFile,
				Algorithm:      "RS256",
				Issuer:         "agentkeeper-broker",
				Subject:        "secret-broker-test",
				Audience:       "openbao",
				TTL:            5 * time.Minute,
				Role:           "wrong-key-role",
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when JWT signing key does not match OpenBao's configured public key")
}

func TestUS2_OpenBao_JWTAuth_WrongAudience_Rejected(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	kp := generateRSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM: string(kp.PublicPEM),
		RoleName:     "aud-role",
		BoundAud:     "openbao",
	})

	cfg := openbao.Config{
		Address:   env.address,
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				SigningKeyFile: keyFile,
				Algorithm:      "RS256",
				Issuer:         "agentkeeper-broker",
				Subject:        "secret-broker-test",
				Audience:       "wrong-audience",
				TTL:            5 * time.Minute,
				Role:           "aud-role",
			},
		},
	}

	_, err := openbao.NewProvider(cfg, openbao.WithLogger(env.logger))
	require.Error(t, err, "provider creation should fail when JWT audience does not match OpenBao role's bound_audiences")
}

func TestUS2_OpenBao_JWTAuth_MultipleSecrets(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	kp := generateRSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		PublicKeyPEM: string(kp.PublicPEM),
		RoleName:     "multi-role",
		BoundAud:     "openbao",
	})

	env.seedKVv2Secret(t, "jwt-multi/first", map[string]interface{}{
		"value": "first-secret",
	})
	env.seedKVv2Secret(t, "jwt-multi/second", map[string]interface{}{
		"value": "second-secret",
	})

	provider := newJWTAuthProvider(t, env, keyFile, "RS256", "multi-role", "openbao")

	sv1, err := provider.Get(context.Background(), "jwt-multi/first")
	require.NoError(t, err)
	data1 := parseSecretData(t, sv1.Data)
	assert.Equal(t, "first-secret", data1["value"])

	sv2, err := provider.Get(context.Background(), "jwt-multi/second")
	require.NoError(t, err)
	data2 := parseSecretData(t, sv2.Data)
	assert.Equal(t, "second-secret", data2["value"])
}
