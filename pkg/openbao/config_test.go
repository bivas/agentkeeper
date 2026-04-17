package openbao

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validConfig() Config {
	return Config{
		Address:   "http://127.0.0.1:8200",
		KVMount:   "secret",
		KVVersion: 2,
		Timeout:   10 * time.Second,
		Auth: AuthConfig{
			Method: "token",
			Token: TokenAuthConfig{
				TokenFile: "/tmp/token",
			},
		},
	}
}

func TestOpenBaoConfig_Validate_ValidToken(t *testing.T) {
	cfg := validConfig()
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_ValidJWT(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Algorithm:      "RS256",
			Role:           "broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
		},
	}
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_ValidAppRole(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   "/tmp/role-id",
			SecretIDFile: "/tmp/secret-id",
		},
	}
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_MissingAddress(t *testing.T) {
	cfg := validConfig()
	cfg.Address = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "address is required")
}

func TestOpenBaoConfig_Validate_MissingKVMount(t *testing.T) {
	cfg := validConfig()
	cfg.KVMount = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kv_mount is required")
}

func TestOpenBaoConfig_Validate_InvalidKVVersion(t *testing.T) {
	cfg := validConfig()
	cfg.KVVersion = 3
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "kv_version must be 1 or 2")
}

func TestOpenBaoConfig_Validate_ZeroTimeout(t *testing.T) {
	cfg := validConfig()
	cfg.Timeout = 0
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timeout must be positive")
}

func TestOpenBaoConfig_Validate_MissingAuthMethod(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.Method = ""
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "auth.method is required")
}

func TestOpenBaoConfig_Validate_UnsupportedAuthMethod(t *testing.T) {
	cfg := validConfig()
	cfg.Auth.Method = "kerberos"
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported auth method")
}

func TestOpenBaoConfig_Validate_JWT_MissingSigningKeyFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			Algorithm: "RS256",
			Role:      "broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "signing_key_file is required")
}

func TestOpenBaoConfig_Validate_JWT_InvalidAlgorithm(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Algorithm:      "PS256",
			Role:           "broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported jwt algorithm")
}

func TestOpenBaoConfig_Validate_JWT_EmptyAlgorithm(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Role:           "broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "algorithm is required")
}

func TestOpenBaoConfig_Validate_JWT_MissingRole(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Algorithm:      "RS256",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role is required")
}

func TestOpenBaoConfig_Validate_JWT_MissingAudience(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Algorithm:      "RS256",
			Role:           "broker",
			TTL:            5 * time.Minute,
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "audience is required")
}

func TestOpenBaoConfig_Validate_JWT_ZeroTTL(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/tmp/key.pem",
			Algorithm:      "RS256",
			Role:           "broker",
			Audience:       "openbao",
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ttl must be positive")
}

func TestOpenBaoConfig_Validate_AppRole_MissingRoleIDFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			SecretIDFile: "/tmp/secret-id",
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role_id_file is required")
}

func TestOpenBaoConfig_Validate_AppRole_MissingSecretIDFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile: "/tmp/role-id",
		},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "secret_id_file is required")
}

func TestOpenBaoConfig_Validate_Token_MissingTokenFile(t *testing.T) {
	cfg := validConfig()
	cfg.Auth = AuthConfig{
		Method: "token",
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "token_file is required")
}

func TestOpenBaoConfig_Validate_KVVersion1(t *testing.T) {
	cfg := validConfig()
	cfg.KVVersion = 1
	require.NoError(t, cfg.Validate())
}

func TestOpenBaoConfig_Validate_AllAlgorithms(t *testing.T) {
	for _, alg := range []string{"RS256", "ES256", "HS256"} {
		t.Run(alg, func(t *testing.T) {
			cfg := validConfig()
			cfg.Auth = AuthConfig{
				Method: "jwt",
				JWT: JWTAuthConfig{
					SigningKeyFile: "/tmp/key.pem",
					Algorithm:      alg,
					Role:           "broker",
					Audience:       "openbao",
					TTL:            5 * time.Minute,
				},
			}
			require.NoError(t, cfg.Validate())
		})
	}
}

// --- T138: Config.Validate now routes through validatePathPrefix (R4-M1).
// Empty prefix remains valid ("no prefix" mode); any other malformed
// value must fail closed at startup rather than surface only on the
// first Get/Set call. ---

func TestConfig_Validate_AcceptsEmptyPathPrefix(t *testing.T) {
	cfg := validConfig()
	cfg.PathPrefix = ""
	require.NoError(t, cfg.Validate(), "empty path_prefix must remain valid (no-prefix mode)")
}

func TestConfig_Validate_AcceptsGoodPathPrefix(t *testing.T) {
	cfg := validConfig()
	cfg.PathPrefix = "team/prod"
	require.NoError(t, cfg.Validate())
}

func TestConfig_Validate_RejectsBadPathPrefix(t *testing.T) {
	cases := []struct {
		name     string
		prefix   string
		contains string
	}{
		{"leading_slash", "/agentkeeper", "must not start with '/'"},
		{"trailing_slash", "agentkeeper/", "must not end with '/'"},
		{"double_slash", "team//prod", "must not contain '//'"},
		{"parent_traversal", "team/..", "must not contain '..' segment"},
		{"mid_traversal", "team/../prod", "must not contain '..' segment"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			cfg.PathPrefix = tc.prefix
			err := cfg.Validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.contains)
		})
	}
}
