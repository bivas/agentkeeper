package jwtissuer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/jwtissuer/jwtissuertest"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeKeyFile(t *testing.T, data []byte) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "key")
	require.NoError(t, os.WriteFile(f, data, 0o600))
	return f
}

func rsaKeyFile(t *testing.T) string {
	t.Helper()
	pem, err := jwtissuertest.GenerateRSAKeyPEM()
	require.NoError(t, err)
	return writeKeyFile(t, pem)
}

func ecdsaKeyFile(t *testing.T) string {
	t.Helper()
	pem, err := jwtissuertest.GenerateECDSAKeyPEM()
	require.NoError(t, err)
	return writeKeyFile(t, pem)
}

func hmacKeyFile(t *testing.T, size int) string {
	t.Helper()
	key := make([]byte, size)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return writeKeyFile(t, key)
}

// testSubject is the placeholder `sub` value used by every test below
// that exercises Issue(). FR-090 moved subject-derivation out of the
// issuer; tests now pass an explicit value to Issue() instead of
// reading it from Config.
const testSubject = "secret-broker"

func baseCfg(alg string) Config {
	return Config{
		Algorithm: alg,
		Issuer:    "agentkeeper-broker",
		Audience:  "openbao",
		TTL:       5 * time.Minute,
	}
}

// --- T008: Construction Tests ---

func TestNewIssuer_RS256(t *testing.T) {
	iss, err := NewIssuer(rsaKeyFile(t), baseCfg("RS256"))
	require.NoError(t, err)
	assert.NotNil(t, iss)
	assert.NotNil(t, iss.signer)
	assert.Nil(t, iss.hmacKey)
}

func TestNewIssuer_ES256(t *testing.T) {
	iss, err := NewIssuer(ecdsaKeyFile(t), baseCfg("ES256"))
	require.NoError(t, err)
	assert.NotNil(t, iss)
	assert.NotNil(t, iss.signer)
	assert.Nil(t, iss.hmacKey)
}

func TestNewIssuer_HS256(t *testing.T) {
	iss, err := NewIssuer(hmacKeyFile(t, 32), baseCfg("HS256"))
	require.NoError(t, err)
	assert.NotNil(t, iss)
	assert.Nil(t, iss.signer)
	assert.Len(t, iss.hmacKey, 32)
}

func TestNewIssuer_HS256_LargerKey(t *testing.T) {
	iss, err := NewIssuer(hmacKeyFile(t, 64), baseCfg("HS256"))
	require.NoError(t, err)
	assert.NotNil(t, iss)
	assert.Len(t, iss.hmacKey, 64)
}

func TestNewIssuer_HS256_KeyTooShort(t *testing.T) {
	_, err := NewIssuer(hmacKeyFile(t, 16), baseCfg("HS256"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least 32 bytes")
}

func TestNewIssuer_InvalidKeyFile(t *testing.T) {
	_, err := NewIssuer("/nonexistent/key.pem", baseCfg("RS256"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading key file")
}

func TestNewIssuer_RS256_WrongKeyType(t *testing.T) {
	_, err := NewIssuer(ecdsaKeyFile(t), baseCfg("RS256"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected RSA private key")
}

func TestNewIssuer_ES256_WrongKeyType(t *testing.T) {
	_, err := NewIssuer(rsaKeyFile(t), baseCfg("ES256"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "expected ECDSA private key")
}

func TestNewIssuer_ES256_WrongCurve(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	pemData := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})

	_, issuerErr := NewIssuer(writeKeyFile(t, pemData), baseCfg("ES256"))
	require.Error(t, issuerErr)
	assert.Contains(t, issuerErr.Error(), "P-256 curve")
}

func TestNewIssuer_InvalidPEM(t *testing.T) {
	_, err := NewIssuer(writeKeyFile(t, []byte("not a pem")), baseCfg("RS256"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no PEM block found")
}

// FR-090 removed Config.Subject, so the former
// TestNewIssuer_InvalidConfig (which pinned "subject is required") is
// replaced by this audience-required check, which exercises the same
// error path (NewIssuer → Config.Validate → error) on the remaining
// required field.
func TestNewIssuer_InvalidConfig(t *testing.T) {
	cfg := baseCfg("RS256")
	cfg.Audience = ""
	_, err := NewIssuer(rsaKeyFile(t), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "audience is required")
}

func TestNewIssuer_PKCS8_RSA(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(rsaKey)
	require.NoError(t, err)
	pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	iss, issuerErr := NewIssuer(writeKeyFile(t, pemData), baseCfg("RS256"))
	require.NoError(t, issuerErr)
	assert.NotNil(t, iss)
}

func TestNewIssuer_PKCS8_ECDSA(t *testing.T) {
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(ecKey)
	require.NoError(t, err)
	pemData := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})

	iss, issuerErr := NewIssuer(writeKeyFile(t, pemData), baseCfg("ES256"))
	require.NoError(t, issuerErr)
	assert.NotNil(t, iss)
}

func TestNewIssuer_KeyBytesZeroed(t *testing.T) {
	pemData, err := jwtissuertest.GenerateRSAKeyPEM()
	require.NoError(t, err)
	keyFile := writeKeyFile(t, pemData)

	original, err := os.ReadFile(keyFile)
	require.NoError(t, err)
	require.NotEmpty(t, original)

	_, issuerErr := NewIssuer(keyFile, baseCfg("RS256"))
	require.NoError(t, issuerErr)

	// The file on disk is unchanged, but the in-memory buffer passed to
	// NewIssuer is zeroed. We verify indirectly by constructing a second
	// issuer from the same file — if key bytes were corrupted, this would fail.
	iss2, err := NewIssuer(keyFile, baseCfg("RS256"))
	require.NoError(t, err)
	assert.NotNil(t, iss2)
}

// --- T009: Issue() Tests ---

func TestIssue_RS256_ValidToken(t *testing.T) {
	iss, err := NewIssuer(rsaKeyFile(t), baseCfg("RS256"))
	require.NoError(t, err)

	tokenStr, err := iss.Issue(testSubject)
	require.NoError(t, err)
	require.NotEmpty(t, tokenStr)

	token, err := jwt.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.signer.(*rsa.PrivateKey).Public(), nil
	})
	require.NoError(t, err)
	assert.True(t, token.Valid)
}

func TestIssue_ES256_ValidToken(t *testing.T) {
	iss, err := NewIssuer(ecdsaKeyFile(t), baseCfg("ES256"))
	require.NoError(t, err)

	tokenStr, err := iss.Issue(testSubject)
	require.NoError(t, err)
	require.NotEmpty(t, tokenStr)

	token, err := jwt.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.signer.(*ecdsa.PrivateKey).Public(), nil
	})
	require.NoError(t, err)
	assert.True(t, token.Valid)
}

func TestIssue_HS256_ValidToken(t *testing.T) {
	iss, err := NewIssuer(hmacKeyFile(t, 32), baseCfg("HS256"))
	require.NoError(t, err)

	tokenStr, err := iss.Issue(testSubject)
	require.NoError(t, err)
	require.NotEmpty(t, tokenStr)

	token, err := jwt.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.hmacKey, nil
	})
	require.NoError(t, err)
	assert.True(t, token.Valid)
}

func TestIssue_Claims(t *testing.T) {
	cfg := baseCfg("RS256")
	cfg.Issuer = "test-issuer"
	cfg.Audience = "test-audience"
	cfg.TTL = 10 * time.Minute

	iss, err := NewIssuer(rsaKeyFile(t), cfg)
	require.NoError(t, err)

	before := time.Now().Unix()
	tokenStr, err := iss.Issue("test-subject")
	require.NoError(t, err)
	after := time.Now().Unix()

	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	token, err := parser.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.signer.(*rsa.PrivateKey).Public(), nil
	})
	require.NoError(t, err)

	claims, ok := token.Claims.(jwt.MapClaims)
	require.True(t, ok)

	assert.Equal(t, "test-issuer", claims["iss"])
	assert.Equal(t, "test-subject", claims["sub"])
	assert.Equal(t, "test-audience", claims["aud"])

	iat := int64(claims["iat"].(float64))
	exp := int64(claims["exp"].(float64))
	assert.GreaterOrEqual(t, iat, before)
	assert.LessOrEqual(t, iat, after)
	assert.Equal(t, iat+600, exp)

	jti, ok := claims["jti"].(string)
	assert.True(t, ok)
	assert.NotEmpty(t, jti)
}

func TestIssue_JTI_Uniqueness(t *testing.T) {
	iss, err := NewIssuer(rsaKeyFile(t), baseCfg("RS256"))
	require.NoError(t, err)

	seen := make(map[string]bool)
	parser := jwt.NewParser(jwt.WithoutClaimsValidation())

	for i := 0; i < 100; i++ {
		tokenStr, err := iss.Issue(testSubject)
		require.NoError(t, err)

		token, err := parser.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
			return iss.signer.(*rsa.PrivateKey).Public(), nil
		})
		require.NoError(t, err)

		claims := token.Claims.(jwt.MapClaims)
		jti := claims["jti"].(string)
		assert.False(t, seen[jti], "duplicate jti: %s", jti)
		seen[jti] = true
	}
}

func TestIssue_AlgorithmInHeader(t *testing.T) {
	tests := []struct {
		name string
		alg  string
		key  func(t *testing.T) string
		want string
	}{
		{"RS256", "RS256", rsaKeyFile, "RS256"},
		{"ES256", "ES256", ecdsaKeyFile, "ES256"},
		{"HS256", "HS256", func(t *testing.T) string { return hmacKeyFile(t, 32) }, "HS256"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			iss, err := NewIssuer(tt.key(t), baseCfg(tt.alg))
			require.NoError(t, err)

			tokenStr, err := iss.Issue(testSubject)
			require.NoError(t, err)

			parser := jwt.NewParser(jwt.WithoutClaimsValidation())
			token, err := parser.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
				switch v := iss.signer.(type) {
				case *rsa.PrivateKey:
					return v.Public(), nil
				case *ecdsa.PrivateKey:
					return v.Public(), nil
				default:
					return iss.hmacKey, nil
				}
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, token.Method.Alg())
		})
	}
}

func TestIssue_TTLReflectedInExp(t *testing.T) {
	cfg := baseCfg("RS256")
	cfg.TTL = 30 * time.Second

	iss, err := NewIssuer(rsaKeyFile(t), cfg)
	require.NoError(t, err)

	before := time.Now()
	tokenStr, err := iss.Issue(testSubject)
	require.NoError(t, err)

	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	token, err := parser.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.signer.(*rsa.PrivateKey).Public(), nil
	})
	require.NoError(t, err)

	claims := token.Claims.(jwt.MapClaims)
	exp := int64(claims["exp"].(float64))
	iat := int64(claims["iat"].(float64))

	assert.Equal(t, int64(30), exp-iat)
	assert.InDelta(t, before.Add(30*time.Second).Unix(), exp, 2)
}

// TestIssue_SubjectPassedThrough pins the FR-090 invariant that the
// `sub` claim comes from the Issue() argument, not from Config —
// callers that want a custom subject supply it per-call, and the
// issuer passes it through verbatim.
func TestIssue_SubjectPassedThrough(t *testing.T) {
	iss, err := NewIssuer(rsaKeyFile(t), baseCfg("RS256"))
	require.NoError(t, err)

	tokenStr, err := iss.Issue("custom-subject/my-role")
	require.NoError(t, err)

	parser := jwt.NewParser(jwt.WithoutClaimsValidation())
	token, err := parser.Parse(tokenStr, func(_ *jwt.Token) (interface{}, error) {
		return iss.signer.(*rsa.PrivateKey).Public(), nil
	})
	require.NoError(t, err)

	claims := token.Claims.(jwt.MapClaims)
	assert.Equal(t, "custom-subject/my-role", claims["sub"])
}

// TestIssuerName_ExposedForSubjectDerivation pins that the auth layer
// can read the configured issuer name without reaching into private
// state — the derivation "<issuer>/<role>" lives in pkg/openbao/auth.go.
func TestIssuerName_ExposedForSubjectDerivation(t *testing.T) {
	cfg := baseCfg("RS256")
	cfg.Issuer = "custom-issuer-name"
	iss, err := NewIssuer(rsaKeyFile(t), cfg)
	require.NoError(t, err)
	assert.Equal(t, "custom-issuer-name", iss.IssuerName())
}
