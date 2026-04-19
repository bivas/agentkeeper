//go:build system

package system

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/openbao"
)

func newJWTAuthProvider(t *testing.T, env *openbaoTestEnv, keyFile, algorithm, role, audience string) *openbao.Provider {
	t.Helper()
	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				KeyFile:   keyFile,
				Algorithm: algorithm,
				Issuer:    "agentkeeper-broker",
				Audience:  audience,
				TTL:       5 * time.Minute,
				Role:      role,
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
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				KeyFile:   wrongKeyFile,
				Algorithm: "RS256",
				Issuer:    "agentkeeper-broker",
				Audience:  "openbao",
				TTL:       5 * time.Minute,
				Role:      "wrong-key-role",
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
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				KeyFile:   keyFile,
				Algorithm: "RS256",
				Issuer:    "agentkeeper-broker",
				Audience:  "wrong-audience",
				TTL:       5 * time.Minute,
				Role:      "aud-role",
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

// TestUS2_OpenBao_JWTAuth_DerivedSubjectClaim (Phase 17c / T290 / FR-090)
// pins the end-to-end JWT login-body contract at the provider layer:
// against a real Testcontainers-hosted OpenBao, the auth layer MUST
// emit a login request whose outbound body carries a signed JWT with
//
//   - sub == "<auth.jwt.issuer>/<auth.jwt.role>" (FR-090 derived form;
//     no configurable subject),
//   - aud == the configured auth.jwt.audience,
//   - iss == the configured auth.jwt.issuer,
//
// AND a top-level body `role` parameter that matches auth.jwt.role
// verbatim. The coverage is scoped to the provider-only user journey
// (no broker HTTP stack in the loop) so a claim-derivation regression
// fails here before the broker-boundary test at
// TestUS2_OpenBaoBroker_JWTAuth_Claims_E2E flags it downstream.
//
// A recording RoundTripper captures the outbound /auth/<mount>/login
// body; parsing the JWT without signature verification is sufficient
// because the assertion set is scoped to the broker-issued claims —
// OpenBao's own signature check already gates login acceptance end to
// end (NewProvider returns error if the server rejects).
func TestUS2_OpenBao_JWTAuth_DerivedSubjectClaim(t *testing.T) {
	env := newOpenBaoTestEnv(t)

	const (
		jwtMount = "jwt"
		issuer   = "agentkeeper-broker"
		role     = "us2-derived-sub"
		audience = "openbao"
	)
	expectedSubject := issuer + "/" + role

	kp := generateRSAKeyPair(t)
	keyFile := writeKeyFile(t, kp.PrivatePEM, "rsa-private.pem")

	env.enableJWTAuth(t, jwtAuthOpts{
		MountPath:    jwtMount,
		PublicKeyPEM: string(kp.PublicPEM),
		RoleName:     role,
		BoundAud:     audience,
	})

	recorder := &jwtLoginRecorder{mountPath: jwtMount, next: http.DefaultTransport}
	httpClient := &http.Client{Transport: recorder, Timeout: 10 * time.Second}

	cfg := openbao.Config{
		Address: env.address,
		KV: openbao.KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: openbao.AuthConfig{
			Method: "jwt",
			JWT: openbao.JWTAuthConfig{
				MountPath: jwtMount,
				KeyFile:   keyFile,
				Algorithm: "RS256",
				Issuer:    issuer,
				Audience:  audience,
				TTL:       5 * time.Minute,
				Role:      role,
			},
		},
	}

	provider, err := openbao.NewProvider(cfg,
		openbao.WithLogger(env.logger),
		openbao.WithHTTPClient(httpClient),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close() })

	jwts := recorder.capturedJWTs()
	require.NotEmpty(t, jwts,
		"recorder must capture at least one jwt login body; seen=%v", recorder.seenRequests())
	loginRoles := recorder.capturedLoginRoles()
	require.Len(t, loginRoles, len(jwts),
		"every captured login MUST also carry a `role` body parameter")

	for i, raw := range jwts {
		assert.Equal(t, role, loginRoles[i],
			"login body %d: `role` parameter must equal configured AuthConfig.JWT.Role", i)

		parsed, _, perr := jwt.NewParser(jwt.WithoutClaimsValidation()).ParseUnverified(
			raw, jwt.MapClaims{},
		)
		require.NoError(t, perr, "jwt %d must be parseable", i)
		claims, ok := parsed.Claims.(jwt.MapClaims)
		require.True(t, ok, "jwt %d must carry MapClaims", i)

		assert.Equal(t, issuer, claims["iss"],
			"jwt %d: iss MUST equal configured auth.jwt.issuer", i)
		assert.Equal(t, expectedSubject, claims["sub"],
			"jwt %d: FR-090 sub MUST be derived as \"<issuer>/<role>\" byte-for-byte", i)

		switch aud := claims["aud"].(type) {
		case string:
			assert.Equal(t, audience, aud,
				"jwt %d: aud (string form) must equal configured auth.jwt.audience", i)
		case []interface{}:
			found := false
			for _, v := range aud {
				if s, _ := v.(string); s == audience {
					found = true
				}
			}
			assert.True(t, found,
				"jwt %d: aud array must contain configured auth.jwt.audience (%q)", i, audience)
		default:
			t.Fatalf("jwt %d: unexpected aud claim type %T", i, claims["aud"])
		}
	}
}
