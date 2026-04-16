package openbao

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/jwtissuer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(f, []byte(content), 0o600))
	return f
}

func rsaKeyFileForAuth(t *testing.T) string {
	t.Helper()
	pem, err := jwtissuer.GenerateRSAKeyPEM()
	require.NoError(t, err)
	f := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(f, pem, 0o600))
	return f
}

func hmacKeyFileForAuth(t *testing.T) string {
	t.Helper()
	key := make([]byte, 32)
	_, err := rand.Read(key)
	require.NoError(t, err)
	f := filepath.Join(t.TempDir(), "hmac.key")
	require.NoError(t, os.WriteFile(f, key, 0o600))
	return f
}

// --- T013: AuthMethod Construction and Name Tests ---

func TestNewAuthMethod_JWT(t *testing.T) {
	cfg := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: rsaKeyFileForAuth(t),
			Algorithm:      "RS256",
			Issuer:         "agentkeeper-broker",
			Subject:        "secret-broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
			Role:           "broker",
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	assert.Equal(t, "jwt", am.Name())
}

func TestNewAuthMethod_JWT_CustomMountPath(t *testing.T) {
	cfg := AuthConfig{
		Method:    "jwt",
		MountPath: "custom-jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: rsaKeyFileForAuth(t),
			Algorithm:      "RS256",
			Issuer:         "agentkeeper-broker",
			Subject:        "secret-broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
			Role:           "broker",
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	ja, ok := am.(*jwtAuth)
	require.True(t, ok)
	assert.Equal(t, "custom-jwt", ja.mountPath)
}

func TestNewAuthMethod_JWT_DefaultMountPath(t *testing.T) {
	cfg := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: rsaKeyFileForAuth(t),
			Algorithm:      "RS256",
			Issuer:         "agentkeeper-broker",
			Subject:        "secret-broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
			Role:           "broker",
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	ja, ok := am.(*jwtAuth)
	require.True(t, ok)
	assert.Equal(t, "jwt", ja.mountPath)
}

func TestNewAuthMethod_JWT_HS256(t *testing.T) {
	cfg := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: hmacKeyFileForAuth(t),
			Algorithm:      "HS256",
			Issuer:         "agentkeeper-broker",
			Subject:        "secret-broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
			Role:           "broker",
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	assert.Equal(t, "jwt", am.Name())
}

func TestNewAuthMethod_JWT_InvalidKeyFile(t *testing.T) {
	cfg := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			SigningKeyFile: "/nonexistent/key.pem",
			Algorithm:      "RS256",
			Issuer:         "agentkeeper-broker",
			Subject:        "secret-broker",
			Audience:       "openbao",
			TTL:            5 * time.Minute,
			Role:           "broker",
		},
	}

	_, err := NewAuthMethod(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "creating jwt issuer")
}

func TestNewAuthMethod_AppRole(t *testing.T) {
	cfg := AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   writeFile(t, "test-role-id"),
			SecretIDFile: writeFile(t, "test-secret-id"),
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	assert.Equal(t, "approle", am.Name())
}

func TestNewAuthMethod_AppRole_DefaultMountPath(t *testing.T) {
	cfg := AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   writeFile(t, "test-role-id"),
			SecretIDFile: writeFile(t, "test-secret-id"),
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	ar, ok := am.(*appRoleAuth)
	require.True(t, ok)
	assert.Equal(t, "approle", ar.mountPath)
}

func TestNewAuthMethod_AppRole_CustomMountPath(t *testing.T) {
	cfg := AuthConfig{
		Method:    "approle",
		MountPath: "custom-approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   writeFile(t, "test-role-id"),
			SecretIDFile: writeFile(t, "test-secret-id"),
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	ar, ok := am.(*appRoleAuth)
	require.True(t, ok)
	assert.Equal(t, "custom-approle", ar.mountPath)
}

func TestNewAuthMethod_Token(t *testing.T) {
	cfg := AuthConfig{
		Method: "token",
		Token: TokenAuthConfig{
			TokenFile: writeFile(t, "s.test-token"),
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	assert.Equal(t, "token", am.Name())
}

func TestNewAuthMethod_Token_StoresPath(t *testing.T) {
	tokenFile := writeFile(t, "s.test-token")
	cfg := AuthConfig{
		Method: "token",
		Token: TokenAuthConfig{
			TokenFile: tokenFile,
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	ta, ok := am.(*tokenAuth)
	require.True(t, ok)
	assert.Equal(t, tokenFile, ta.tokenFile)
}

func TestNewAuthMethod_Unsupported(t *testing.T) {
	cfg := AuthConfig{Method: "kerberos"}

	_, err := NewAuthMethod(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported auth method")
}

func TestNewAuthMethod_EmptyMethod(t *testing.T) {
	cfg := AuthConfig{Method: ""}

	_, err := NewAuthMethod(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported auth method")
}

// --- readTrimmedFile Tests ---

func TestReadTrimmedFile_Normal(t *testing.T) {
	f := writeFile(t, "test-value")
	val, err := readTrimmedFile(f)
	require.NoError(t, err)
	assert.Equal(t, "test-value", val)
}

func TestReadTrimmedFile_TrimsWhitespace(t *testing.T) {
	f := writeFile(t, "  test-value  \n")
	val, err := readTrimmedFile(f)
	require.NoError(t, err)
	assert.Equal(t, "test-value", val)
}

func TestReadTrimmedFile_Empty(t *testing.T) {
	f := writeFile(t, "")
	_, err := readTrimmedFile(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty")
}

func TestReadTrimmedFile_WhitespaceOnly(t *testing.T) {
	f := writeFile(t, "   \n  ")
	_, err := readTrimmedFile(f)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty")
}

func TestReadTrimmedFile_NotFound(t *testing.T) {
	_, err := readTrimmedFile("/nonexistent/file")
	require.Error(t, err)
}
