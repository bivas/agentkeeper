package openbao

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/jwtissuer/jwtissuertest"
	"github.com/golang-jwt/jwt/v5"
	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// jsonNumber returns a json.Number for parseTTL test inputs without forcing
// callers to import encoding/json at each call site.
func jsonNumber(s string) json.Number { return json.Number(s) }

func writeFile(t *testing.T, content string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(f, []byte(content), 0o600))
	return f
}

func rsaKeyFileForAuth(t *testing.T) string {
	t.Helper()
	pem, err := jwtissuertest.GenerateRSAKeyPEM()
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
			KeyFile:   rsaKeyFileForAuth(t),
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
		},
	}

	am, err := NewAuthMethod(cfg)
	require.NoError(t, err)
	assert.Equal(t, "jwt", am.Name())
}

func TestNewAuthMethod_JWT_CustomMountPath(t *testing.T) {
	cfg := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			MountPath: "custom-jwt",
			KeyFile:   rsaKeyFileForAuth(t),
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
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
			KeyFile:   rsaKeyFileForAuth(t),
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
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
			KeyFile:   hmacKeyFileForAuth(t),
			Algorithm: "HS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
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
			KeyFile:   "/nonexistent/key.pem",
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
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
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			MountPath:    "custom-approle",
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

// --- T062 / T072: parseTTL coverage for every shape OpenBao's SDK returns ---

func TestParseTTL_Float64(t *testing.T) {
	v, err := parseTTL(float64(3600))
	require.NoError(t, err)
	assert.Equal(t, 3600, v)
}

func TestParseTTL_Int(t *testing.T) {
	v, err := parseTTL(int(42))
	require.NoError(t, err)
	assert.Equal(t, 42, v)
}

func TestParseTTL_Int64(t *testing.T) {
	v, err := parseTTL(int64(99))
	require.NoError(t, err)
	assert.Equal(t, 99, v)
}

func TestParseTTL_JSONNumber(t *testing.T) {
	v, err := parseTTL(jsonNumber("123"))
	require.NoError(t, err)
	assert.Equal(t, 123, v)
}

func TestParseTTL_JSONNumber_Unparseable(t *testing.T) {
	_, err := parseTTL(jsonNumber("not-a-number"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unparseable json.Number")
}

func TestParseTTL_ZeroValue(t *testing.T) {
	v, err := parseTTL(int(0))
	require.NoError(t, err)
	assert.Equal(t, 0, v)
}

func TestParseTTL_UnsupportedType(t *testing.T) {
	_, err := parseTTL("10s")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported ttl type")
}

// --- T057: AuthMethod.Login() happy-path coverage against a mock OpenBao ---

func TestJWTAuth_Login_HappyPath(t *testing.T) {
	var gotBody []byte
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/v1/auth/jwt/login") {
			gotBody, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"request_id": "r",
				"auth": {"client_token":"t","lease_duration":60,"renewable":true}
			}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	cfgAuth := AuthConfig{
		Method: "jwt",
		JWT: JWTAuthConfig{
			KeyFile:   rsaKeyFileForAuth(t),
			Algorithm: "RS256",
			Issuer:    "agentkeeper-broker",
			Audience:  "openbao",
			TTL:       5 * time.Minute,
			Role:      "broker",
		},
	}
	am, err := NewAuthMethod(cfgAuth)
	require.NoError(t, err)
	defer func() {
		if c, ok := am.(io.Closer); ok {
			_ = c.Close()
		}
	}()

	secret, err := am.Login(context.Background(), client)
	require.NoError(t, err)
	require.NotNil(t, secret)
	require.NotNil(t, secret.Auth)
	assert.Equal(t, "t", secret.Auth.ClientToken)
	assert.Contains(t, string(gotBody), `"role":"broker"`)
	assert.Contains(t, string(gotBody), `"jwt":`)

	// Phase 17c / T292: pin the FR-090 derived-subject contract at the
	// unit layer — the outbound /auth/<mount>/login body MUST carry a
	// signed JWT whose `sub` == "<issuer>/<role>" byte-for-byte, with
	// `aud` and `iss` matching the configured AuthConfig. This locks the
	// claim shape independently of any integration-level coverage in
	// tests/system/us2_openbao_jwt_test.go so a refactor that changes
	// claim derivation fails at the cheapest test tier first.
	var loginBody struct {
		JWT  string `json:"jwt"`
		Role string `json:"role"`
	}
	require.NoError(t, json.Unmarshal(gotBody, &loginBody))
	require.NotEmpty(t, loginBody.JWT, "login body must carry a signed jwt")
	assert.Equal(t, "broker", loginBody.Role,
		"login body `role` must match configured AuthConfig.JWT.Role verbatim")

	parsed, _, err := jwt.NewParser(jwt.WithoutClaimsValidation()).ParseUnverified(
		loginBody.JWT, jwt.MapClaims{},
	)
	require.NoError(t, err, "captured jwt must be parseable")
	claims, ok := parsed.Claims.(jwt.MapClaims)
	require.True(t, ok, "captured jwt must carry MapClaims")

	assert.Equal(t, "agentkeeper-broker/broker", claims["sub"],
		"FR-090: sub MUST be derived as \"<issuer>/<role>\" byte-for-byte")
	assert.Equal(t, "agentkeeper-broker", claims["iss"],
		"iss must equal configured AuthConfig.JWT.Issuer")
	switch aud := claims["aud"].(type) {
	case string:
		assert.Equal(t, "openbao", aud,
			"aud (string form) must equal configured AuthConfig.JWT.Audience")
	case []interface{}:
		found := false
		for _, v := range aud {
			if s, _ := v.(string); s == "openbao" {
				found = true
			}
		}
		assert.True(t, found,
			"aud array must contain configured AuthConfig.JWT.Audience (%q)", "openbao")
	default:
		t.Fatalf("unexpected aud claim type %T", claims["aud"])
	}
}

func TestAppRoleAuth_Login_HappyPath_TrimsCreds(t *testing.T) {
	var gotBody []byte
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/v1/auth/approle/login") {
			gotBody, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"auth":{"client_token":"t","lease_duration":60,"renewable":true}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   writeFile(t, "  role-id-value\n"),
			SecretIDFile: writeFile(t, "secret-id-value\n  "),
		},
	})
	require.NoError(t, err)

	secret, err := am.Login(context.Background(), client)
	require.NoError(t, err)
	assert.Equal(t, "t", secret.Auth.ClientToken)
	assert.Contains(t, string(gotBody), `"role_id":"role-id-value"`)
	assert.Contains(t, string(gotBody), `"secret_id":"secret-id-value"`)
}

func TestAppRoleAuth_Login_MissingRoleIDFile(t *testing.T) {
	client, err := api.NewClient(api.DefaultConfig())
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "approle",
		AppRole: AppRoleAuthConfig{
			RoleIDFile:   "/nonexistent/role-id",
			SecretIDFile: writeFile(t, "secret-id"),
		},
	})
	require.NoError(t, err)

	_, err = am.Login(context.Background(), client)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "role-id")
}

func TestTokenAuth_Login_HappyPath_WithRenewableTTL(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/auth/token/lookup-self") {
			w.Header().Set("Content-Type", "application/json")
			// Phase 15 / T190: lookup-self must include id + accessor for the
			// positive-proof gate (R2-new / Theme 44) to accept the response.
			_, _ = w.Write([]byte(`{"data":{"id":"s.token-value","accessor":"acc-123","ttl":3600,"renewable":true}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "token",
		Token:  TokenAuthConfig{TokenFile: writeFile(t, "s.token-value")},
	})
	require.NoError(t, err)

	secret, err := am.Login(context.Background(), client)
	require.NoError(t, err)
	assert.Equal(t, "s.token-value", secret.Auth.ClientToken)
	assert.Equal(t, "acc-123", secret.Auth.Accessor)
	assert.Equal(t, 3600, secret.Auth.LeaseDuration)
	assert.True(t, secret.Auth.Renewable)
}

func TestTokenAuth_Login_UnparseableTTL_Errors(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/auth/token/lookup-self") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":"s.token-value","accessor":"acc-123","ttl":"not-a-number"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ts := httptest.NewServer(handler)
	defer ts.Close()

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "token",
		Token:  TokenAuthConfig{TokenFile: writeFile(t, "s.token-value")},
	})
	require.NoError(t, err)

	_, err = am.Login(context.Background(), client)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing ttl")
}

func TestTokenAuth_Login_MissingTokenFile(t *testing.T) {
	client, err := api.NewClient(api.DefaultConfig())
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "token",
		Token:  TokenAuthConfig{TokenFile: "/nonexistent/token"},
	})
	require.NoError(t, err)

	_, err = am.Login(context.Background(), client)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading token")
}

// tokenLookupServer is a shared helper for the T191 regression tests. It
// spins up an httptest server that responds to /v1/auth/token/lookup-self
// with the supplied raw JSON body (status 200) and returns 404 for any
// other path. Centralising the plumbing keeps each table entry focused on
// the payload shape that exercises one specific failure mode from
// plan.md Theme 44 (R2-new). (Phase 15 / T191)
func tokenLookupServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1/auth/token/lookup-self") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts
}

// tokenLoginForTest wires a tokenAuth against the supplied httptest server
// and returns the Login result plus the resolved *api.Secret so each T191
// regression test can assert on both the typed sentinel and (for the
// happy-path test) the populated fields. (Phase 15 / T191)
func tokenLoginForTest(t *testing.T, ts *httptest.Server, token string) (*api.Secret, error) {
	t.Helper()

	cfg := api.DefaultConfig()
	cfg.Address = ts.URL
	cfg.MaxRetries = 0
	client, err := api.NewClient(cfg)
	require.NoError(t, err)

	am, err := NewAuthMethod(AuthConfig{
		Method: "token",
		Token:  TokenAuthConfig{TokenFile: writeFile(t, token)},
	})
	require.NoError(t, err)

	return am.Login(context.Background(), client)
}

// TestTokenAuth_Login_RejectsEmptyLookupPayload pins the first leg of
// R2-new / plan.md Theme 44 point 1: when /v1/auth/token/lookup-self
// returns HTTP 200 with a `data: null` body, tokenAuth.Login must refuse
// to synthesise a SecretAuth and instead surface errLookupSelfEmpty so
// callers can distinguish "lookup accepted the request but produced no
// usable data" from a transport error. Prior to T190 this payload was
// silently downgraded to Renewable: false, LeaseDuration: 0. (Phase 15 / T191)
func TestTokenAuth_Login_RejectsEmptyLookupPayload(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":null}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.Error(t, err)
	assert.Nil(t, secret)
	assert.ErrorIs(t, err, errLookupSelfEmpty)
}

// TestTokenAuth_Login_RejectsTokenMismatch pins plan.md Theme 44 point 2:
// when the lookup-self payload returns an `id` that is neither byte-equal
// to the caller-supplied token nor a literal string prefix of it (the
// tolerance branch OpenBao / Vault deployments rely on when they return
// a truncated literal prefix as `id`), tokenAuth.Login must fail with
// errLookupSelfTokenMismatch rather than trust the response. A genuine
// mismatch signals client-pool confusion or a compromised-token path
// and MUST NOT silently succeed. (Phase 15 / T191 / R5-v3 F2)
func TestTokenAuth_Login_RejectsTokenMismatch(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":{"id":"totally-different-token","accessor":"acc-1","ttl":60,"renewable":true}}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.Error(t, err)
	assert.Nil(t, secret)
	assert.ErrorIs(t, err, errLookupSelfTokenMismatch)
}

// TestTokenAuth_Login_RejectsWhitespaceOnlyID pins the Codex Round-2 P1
// finding (AGE-402) on pkg/openbao/auth.go:220: when a well-formed
// lookup-self payload returns an `id` that is all-whitespace (e.g.
// "   "), tokenAuth.Login MUST surface errLookupSelfEmpty rather than
// treat the post-trim empty `trimID` as a valid prefix of the
// caller-supplied token. The prior pre-trim `id == ""` check passed
// whitespace-only ids through, and `strings.HasPrefix(trimToken, "")`
// is always true — so a malformed/spoofed server response could
// silently produce a "validated" SecretAuth. This test pins the
// canonical invariant: literal or prefix match MUST be computed
// against a non-empty trimmed server id. (Phase 15 / R2-new / plan.md
// Theme 44 / T192)
func TestTokenAuth_Login_RejectsWhitespaceOnlyID(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":{"id":"   ","accessor":"acc-ws","ttl":60,"renewable":true}}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.Error(t, err)
	assert.Nil(t, secret)
	assert.ErrorIs(t, err, errLookupSelfEmpty)
	assert.NotErrorIs(t, err, errLookupSelfTokenMismatch,
		"whitespace-only id must classify as empty, not mismatch — the post-trim empty trimID would otherwise bypass the prefix check")
}

// TestTokenAuth_Login_RejectsMissingAccessor pins plan.md Theme 44
// point 3: every real OpenBao token has an accessor, so a well-formed
// lookup-self payload that matches the supplied token but carries an
// empty `accessor` field is either malformed or the response of a proxy
// we must not trust. tokenAuth.Login must surface
// errLookupSelfMissingAccessor in that case. (Phase 15 / T191)
func TestTokenAuth_Login_RejectsMissingAccessor(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":{"id":"s.token-value","accessor":"","ttl":60,"renewable":true}}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.Error(t, err)
	assert.Nil(t, secret)
	assert.ErrorIs(t, err, errLookupSelfMissingAccessor)
}

// TestTokenAuth_Login_RejectsMissingTTL pins the Codex Round-1 P2
// finding (AGE-388) on pkg/openbao/auth.go: when a well-formed
// lookup-self payload matches the supplied token and carries an
// accessor but omits the `ttl` key entirely, tokenAuth.Login MUST
// surface errLookupSelfMissingTTL rather than synthesise a zero-lease
// secret. Without this check, ifaceInt treats a missing key as
// (0, nil) and Login returns Renewable:_, LeaseDuration:0 — the
// TokenLifecycleManager then refuses to start a renew watcher
// (`Renewable && LeaseDuration > 0`) and the broker drifts silently
// into an unauthenticated state once the static token expires. A
// partial or spoofed payload must fail loudly so operators see the
// protocol violation at login time, not hours later via 403s.
func TestTokenAuth_Login_RejectsMissingTTL(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":{"id":"s.token-value","accessor":"acc-no-ttl","renewable":true}}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.Error(t, err)
	assert.Nil(t, secret)
	assert.ErrorIs(t, err, errLookupSelfMissingTTL)
}

// TestTokenAuth_Login_PopulatesSecretAuthFromLookup is the positive-
// path counterpart to the three rejection tests above: when lookup-self
// returns a well-formed payload, tokenAuth.Login MUST propagate the
// real `ttl`, `renewable`, and `accessor` fields into the returned
// *api.Secret.Auth instead of the pre-T190 synthesised
// Renewable: false, LeaseDuration: 0 placeholder. That placeholder used
// to permanently disable the TokenLifecycleManager's renew watcher for
// any degraded lookup; this test ensures the live values win.
// (Phase 15 / T191 / plan.md Theme 44)
func TestTokenAuth_Login_PopulatesSecretAuthFromLookup(t *testing.T) {
	ts := tokenLookupServer(t, `{"data":{"id":"s.token-value","accessor":"acc-abc","ttl":7200,"renewable":true}}`)

	secret, err := tokenLoginForTest(t, ts, "s.token-value")

	require.NoError(t, err)
	require.NotNil(t, secret)
	require.NotNil(t, secret.Auth)
	assert.Equal(t, "s.token-value", secret.Auth.ClientToken)
	assert.Equal(t, "acc-abc", secret.Auth.Accessor)
	assert.Equal(t, 7200, secret.Auth.LeaseDuration)
	assert.True(t, secret.Auth.Renewable)
}

// TestTokenAuth_Login_AcceptsTruncatedIDFromLookup is the R5-v3 / F3
// positive-branch regression test for the tolerance arm of the
// lookup-self token match pinned at `pkg/openbao/auth.go:193`
// (`!strings.HasPrefix(trimToken, trimID)`). OpenBao / Vault deployments
// are permitted to respond to /v1/auth/token/lookup-self with an `id`
// field that is a literal truncated prefix of the caller-supplied
// token (for example, the server acknowledges `s.abc` while the caller
// holds `s.abcdef0123456789`). Before T189 closed the negative leg,
// only mismatched `id` values were covered by a regression; the
// tolerance branch was reachable only by accident. This test pins the
// positive behaviour so a future refactor of the match predicate
// (e.g., tightening it to byte-equal only, or inverting the
// HasPrefix argument order) fails loudly here instead of silently
// locking out every OpenBao deployment that truncates the returned
// `id`. The caller-supplied token — not the truncated server value —
// MUST be the one propagated into SecretAuth.ClientToken so subsequent
// API calls authenticate with the original secret. (R5-v3 / F3 / T196)
func TestTokenAuth_Login_AcceptsTruncatedIDFromLookup(t *testing.T) {
	const (
		fullToken     = "s.abcdef0123456789"
		truncatedID   = "s.abc"
		lookupPayload = `{"data":{"id":"s.abc","accessor":"acc-trunc","ttl":3600,"renewable":true}}`
	)

	ts := tokenLookupServer(t, lookupPayload)

	secret, err := tokenLoginForTest(t, ts, fullToken)

	require.NoError(t, err)
	require.NotNil(t, secret)
	require.NotNil(t, secret.Auth)
	assert.True(t, strings.HasPrefix(fullToken, truncatedID),
		"test setup must exercise the HasPrefix tolerance branch")
	assert.Equal(t, fullToken, secret.Auth.ClientToken,
		"SecretAuth.ClientToken must be the caller-supplied token, "+
			"not the truncated lookup-self id")
	assert.Equal(t, "acc-trunc", secret.Auth.Accessor)
	assert.Equal(t, 3600, secret.Auth.LeaseDuration)
	assert.True(t, secret.Auth.Renewable)
}

// TestAuthMethods_RejectEmptyClientToken is the T188 regression guard for
// R1-new (plan.md Theme 43 point 1). Each Login path whose payload crosses
// the network (jwt, approle) must refuse a protocol-valid response that
// pairs a non-nil SecretAuth with a zero-length ClientToken: handing that
// token to api.Client.SetToken would silently downgrade every subsequent
// request to unauthenticated. The tests pin the typed errEmptyClientToken
// sentinel via errors.Is so callers (NewProvider, retryReauth) and any
// future refactor keep the same contract; tokenAuth has its own positive
// lookup-self proof in Phase 15d and is intentionally out of scope here.
func TestAuthMethods_RejectEmptyClientToken(t *testing.T) {
	cases := []struct {
		name       string
		loginPath  string
		buildAuth  func(t *testing.T) AuthConfig
		wantSubstr string
	}{
		{
			name:      "jwt",
			loginPath: "/v1/auth/jwt/login",
			buildAuth: func(t *testing.T) AuthConfig {
				return AuthConfig{
					Method: "jwt",
					JWT: JWTAuthConfig{
						KeyFile:   rsaKeyFileForAuth(t),
						Algorithm: "RS256",
						Issuer:    "agentkeeper-broker",
						Audience:  "openbao",
						TTL:       5 * time.Minute,
						Role:      "broker",
					},
				}
			},
			wantSubstr: "jwt auth",
		},
		{
			name:      "approle",
			loginPath: "/v1/auth/approle/login",
			buildAuth: func(t *testing.T) AuthConfig {
				return AuthConfig{
					Method: "approle",
					AppRole: AppRoleAuthConfig{
						RoleIDFile:   writeFile(t, "role-id-value"),
						SecretIDFile: writeFile(t, "secret-id-value"),
					},
				}
			},
			wantSubstr: "approle auth",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, tc.loginPath) {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{
						"request_id": "r",
						"auth": {"client_token":"","lease_duration":60,"renewable":true}
					}`))
					return
				}
				w.WriteHeader(http.StatusNotFound)
			})
			ts := httptest.NewServer(handler)
			defer ts.Close()

			cfg := api.DefaultConfig()
			cfg.Address = ts.URL
			cfg.MaxRetries = 0
			client, err := api.NewClient(cfg)
			require.NoError(t, err)

			am, err := NewAuthMethod(tc.buildAuth(t))
			require.NoError(t, err)
			defer func() {
				if c, ok := am.(io.Closer); ok {
					_ = c.Close()
				}
			}()

			secret, err := am.Login(context.Background(), client)
			require.Error(t, err, "Login must refuse an empty client_token")
			require.Nil(t, secret, "no *api.Secret must leak past the guard")
			assert.True(t, errors.Is(err, errEmptyClientToken),
				"error must wrap errEmptyClientToken (got %q)", err)
			assert.Contains(t, err.Error(), tc.wantSubstr,
				"error must identify the auth method in its message")
		})
	}
}
