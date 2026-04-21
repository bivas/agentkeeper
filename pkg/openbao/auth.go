package openbao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/bivas/agentkeeper/pkg/jwtissuer"
	api "github.com/openbao/openbao/api/v2"
)

// errEmptyClientToken is returned when an auth method yields a non-nil
// SecretAuth whose ClientToken is the empty string. Wrapping this
// sentinel lets callers (NewProvider, retryReauth, regression tests)
// distinguish "login accepted the request but produced no usable token"
// from a transport or protocol error via errors.Is, so we never
// silently fall through to client.SetToken(""). (Phase 15 / R1-new /
// plan.md Theme 43 / T184)
var errEmptyClientToken = errors.New("empty client token returned by auth method")

// errLookupSelfEmpty is returned by tokenAuth.Login when the
// /auth/token/lookup-self response body is syntactically valid but
// contains no usable data (nil *api.Secret, nil Secret.Data, etc.).
// Today tokenAuth.Login silently synthesises a SecretAuth{Renewable:
// false, LeaseDuration: 0} from that empty shell, which is
// indistinguishable downstream from "the token really is non-renewable
// with zero TTL". Failing loudly via this sentinel restores the
// protocol invariant that Login only reports success when OpenBao has
// positively confirmed the token. (Phase 15 / R2-new / plan.md
// Theme 44 point 1 / T189)
var errLookupSelfEmpty = errors.New("lookup-self returned empty payload")

// errLookupSelfTokenMismatch is returned by tokenAuth.Login when the
// `id` field in the lookup-self response is neither byte-equal to,
// nor a literal string prefix of, the caller-supplied token. OpenBao
// / Vault deployments are permitted to return a truncated literal
// prefix of the caller-supplied token as `id`, so Login accepts that
// branch (see the authoritative check at `pkg/openbao/auth.go:193`).
// A genuine mismatch signals client-pool confusion or a compromised
// token path and MUST NOT be silently accepted. (Theme 44.2 / T189)
var errLookupSelfTokenMismatch = errors.New("lookup-self id does not match supplied token")

// errLookupSelfMissingAccessor is returned by tokenAuth.Login when the
// lookup-self payload is otherwise well-formed but carries an empty
// `accessor`. Every real OpenBao token has an accessor; an empty value
// signals either a malformed payload or a proxy/fake response we must
// not trust. (plan.md Theme 44 point 3 / T189)
var errLookupSelfMissingAccessor = errors.New("lookup-self response missing accessor")

// errLookupSelfMissingTTL is returned by tokenAuth.Login when the
// lookup-self payload omits the `ttl` key entirely. Previously a
// missing key silently produced LeaseDuration=0, which the lifecycle
// manager interprets as "token is not renewable"; combined with
// Renewable=false (also defaulted from a missing key) a partial or
// spoofed payload could silently disable token renewal and let the
// broker drift into an unauthenticated state. Require the key to be
// present and treat absence as a login failure, identical in shape to
// errLookupSelfMissingAccessor. (Codex Round-1 P2 finding —
// pkg/openbao/auth.go:365 / AGE-388)
var errLookupSelfMissingTTL = errors.New("lookup-self response missing ttl")

// AuthMethod abstracts the authentication strategy for OpenBao.
type AuthMethod interface {
	// Login authenticates to OpenBao and returns the auth secret containing
	// the client token.
	Login(ctx context.Context, client *api.Client) (*api.Secret, error)

	// Name returns the auth method identifier for logging and metrics.
	Name() string
}

// jwtAuth authenticates to OpenBao using a locally-signed JWT.
//
// Under FR-090 the `sub` claim is derived per-login as
// "<issuer>/<role>"; the issuer is held by-reference so we can read its
// configured issuer name via IssuerName() without duplicating state.
// `role` is forwarded verbatim to OpenBao's /auth/<mount>/login endpoint
// and also interpolated into the derived subject.
type jwtAuth struct {
	issuer    *jwtissuer.Issuer
	mountPath string
	role      string
}

func (a *jwtAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error) {
	// FR-090 derived subject: "<issuer>/<role>". The issuer exposes its
	// configured name via IssuerName so the derivation lives entirely
	// in the auth layer (plan §Per-FR Decisions — FR-090, R10.1 H2).
	subject := fmt.Sprintf("%s/%s", a.issuer.IssuerName(), a.role)

	token, err := a.issuer.Issue(subject)
	if err != nil {
		return nil, fmt.Errorf("openbao: jwt auth: issuing token: %w", err)
	}

	loginPath := path.Join("auth", a.mountPath, "login")
	secret, err := client.Logical().WriteWithContext(ctx, loginPath, map[string]interface{}{
		"jwt":  token,
		"role": a.role,
	})
	if err != nil {
		return nil, fmt.Errorf("openbao: jwt auth: login: %w", err)
	}
	if secret == nil || secret.Auth == nil {
		return nil, fmt.Errorf("openbao: jwt auth: empty auth response")
	}
	if secret.Auth.ClientToken == "" {
		return nil, fmt.Errorf("openbao: jwt auth: %w: role=%q", errEmptyClientToken, a.role)
	}
	return secret, nil
}

func (a *jwtAuth) Name() string { return "jwt" }

// Close releases the underlying JWT issuer, zeroing any HMAC material it
// holds. It is safe to call multiple times (T069 / FR-019).
func (a *jwtAuth) Close() error {
	if a.issuer == nil {
		return nil
	}
	return a.issuer.Close()
}

// appRoleAuth authenticates to OpenBao using AppRole credentials from files.
type appRoleAuth struct {
	roleIDFile   string
	secretIDFile string
	mountPath    string
}

func (a *appRoleAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error) {
	roleID, err := readTrimmedFile(a.roleIDFile)
	if err != nil {
		return nil, fmt.Errorf("openbao: approle auth: reading role-id: %w", err)
	}
	secretID, err := readTrimmedFile(a.secretIDFile)
	if err != nil {
		return nil, fmt.Errorf("openbao: approle auth: reading secret-id: %w", err)
	}

	loginPath := path.Join("auth", a.mountPath, "login")
	secret, err := client.Logical().WriteWithContext(ctx, loginPath, map[string]interface{}{
		"role_id":   roleID,
		"secret_id": secretID,
	})
	if err != nil {
		return nil, fmt.Errorf("openbao: approle auth: login: %w", err)
	}
	if secret == nil || secret.Auth == nil {
		return nil, fmt.Errorf("openbao: approle auth: empty auth response")
	}
	if secret.Auth.ClientToken == "" {
		// L3: do not interpolate role_id — it is credential material,
		// not a config identifier. Aligns with jwtAuth.Login (emits
		// only role=%q, a config identifier) and tokenAuth.Login
		// (never interpolates the token value).
		return nil, fmt.Errorf("openbao: approle auth: %w", errEmptyClientToken)
	}
	return secret, nil
}

func (a *appRoleAuth) Name() string { return "approle" }

// tokenAuth authenticates using a static token read from a file.
type tokenAuth struct {
	tokenFile string
}

func (a *tokenAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error) {
	token, err := readTrimmedFile(a.tokenFile)
	if err != nil {
		return nil, fmt.Errorf("openbao: token auth: reading token: %w", err)
	}

	cloned, err := client.Clone()
	if err != nil {
		return nil, fmt.Errorf("openbao: token auth: cloning client: %w", err)
	}
	cloned.SetToken(token)

	secret, err := cloned.Auth().Token().LookupSelfWithContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("openbao: token auth: lookup-self: %w", err)
	}

	// Phase 15 / R2-new / plan.md Theme 44: positive lookup-self proof.
	//
	// The prior implementation would silently synthesise a SecretAuth
	// with a non-renewable, zero-TTL fallback whenever the lookup-self
	// payload was absent or partial. Downstream, the
	// TokenLifecycleManager interprets a non-renewable auth as "don't
	// start a renew watcher", so a degraded or spoofed lookup-self
	// response would permanently disable token renewal without any
	// signal. We now require the lookup to positively confirm the
	// token (1) exists, (2) matches the caller-supplied string —
	// accepting the byte-equal case, or a literal string prefix
	// relationship in which the server-returned `id` is a literal
	// prefix of the caller-supplied token (authoritative check at
	// `pkg/openbao/auth.go:193`) — and (3) has an accessor, then
	// populates SecretAuth from the live data. See T192 structural
	// sanity check (pinned by Post-R5-v2 Gate item 12).
	if secret == nil || secret.Data == nil {
		requestID := ""
		if secret != nil {
			requestID = secret.RequestID
		}
		return nil, fmt.Errorf("openbao: token auth: %w: request_id=%s", errLookupSelfEmpty, requestID)
	}

	// AGE-402 / Codex R2 P1: emptiness MUST be checked post-trim. A
	// whitespace-only server-returned `id` (e.g. "   ") passes the
	// pre-trim `id == ""` check, then collapses to an empty `trimID`
	// under TrimSpace. Because `strings.HasPrefix(x, "")` is always
	// true, the downstream prefix-tolerance branch would then accept
	// any caller-supplied token as a "match" and synthesise a
	// validated SecretAuth from a malformed/spoofed payload. We
	// therefore compute trimID first and reject an empty trimID as
	// errLookupSelfEmpty, leaving the subsequent literal/prefix check
	// to operate exclusively on a non-empty trimmed server id.
	id := ifaceString(secret.Data, "id")
	trimID := strings.TrimSpace(id)
	if trimID == "" {
		return nil, fmt.Errorf("openbao: token auth: %w: id field missing or empty", errLookupSelfEmpty)
	}
	trimToken := strings.TrimSpace(token)
	if trimID != trimToken && !strings.HasPrefix(trimToken, trimID) {
		return nil, fmt.Errorf("openbao: token auth: %w", errLookupSelfTokenMismatch)
	}

	accessor := ifaceString(secret.Data, "accessor")
	if accessor == "" {
		return nil, fmt.Errorf("openbao: token auth: %w", errLookupSelfMissingAccessor)
	}

	if _, ok := secret.Data["ttl"]; !ok {
		return nil, fmt.Errorf("openbao: token auth: %w", errLookupSelfMissingTTL)
	}
	ttl, err := ifaceInt(secret.Data, "ttl")
	if err != nil {
		return nil, fmt.Errorf("openbao: token auth: parsing ttl: %w", err)
	}
	renewable := ifaceBool(secret.Data, "renewable")

	return &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   token,
			Accessor:      accessor,
			LeaseDuration: ttl,
			Renewable:     renewable,
		},
	}, nil
}

func (a *tokenAuth) Name() string { return "token" }

// NewAuthMethod creates an AuthMethod based on the auth configuration.
// The accepted method names are kept in sync with supportedAuthMethods via
// the AuthConfig.validate path so additions can never diverge (ME10).
//
// FR-090: the shared `auth.mount_path` key is retired; each method
// owns its own MountPath under the nested schema, with per-method
// defaults ("jwt" / "approle") applied when the field is empty.
func NewAuthMethod(cfg AuthConfig) (AuthMethod, error) {
	if !isSupportedAuthMethod(cfg.Method) {
		return nil, fmt.Errorf("openbao: unsupported auth method %q", cfg.Method)
	}
	switch cfg.Method {
	case "jwt":
		mountPath := cfg.JWT.MountPath
		if mountPath == "" {
			mountPath = "jwt"
		}
		issuerCfg := jwtissuer.Config{
			Algorithm: cfg.JWT.Algorithm,
			Issuer:    cfg.JWT.Issuer,
			Audience:  cfg.JWT.Audience,
			TTL:       cfg.JWT.TTL,
		}
		iss, err := jwtissuer.NewIssuer(cfg.JWT.KeyFile, issuerCfg)
		if err != nil {
			return nil, fmt.Errorf("openbao: creating jwt issuer: %w", err)
		}
		return &jwtAuth{issuer: iss, mountPath: mountPath, role: cfg.JWT.Role}, nil

	case "approle":
		mountPath := cfg.AppRole.MountPath
		if mountPath == "" {
			mountPath = "approle"
		}
		return &appRoleAuth{
			roleIDFile:   cfg.AppRole.RoleIDFile,
			secretIDFile: cfg.AppRole.SecretIDFile,
			mountPath:    mountPath,
		}, nil

	case "token":
		return &tokenAuth{tokenFile: cfg.Token.TokenFile}, nil
	}
	return nil, fmt.Errorf("openbao: unsupported auth method %q", cfg.Method)
}

func readTrimmedFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	// CWE-316 defense-in-depth — NOT a complete credential-lifetime
	// guarantee (R5 Code Reviewer AGE-322 / L3 / T169).
	//
	// What `defer zeroBytes(data)` does: on function return, it overwrites
	// the []byte file-read buffer with zeros before that backing array is
	// handed back to Go's allocator free pool. That narrows the window in
	// which a later allocation on the same arena could read a stale copy
	// of the credential bytes.
	//
	// What it does NOT do: the `strings.TrimSpace(string(data))` on the
	// next line performs a *separate* allocation in Go's string heap
	// (strings are immutable in Go — the conversion copies). Callers
	// (today: the OpenBao SDK's AppRole/token login inputs) retain that
	// string for the duration of the authenticated request, and it
	// becomes GC-reclaimable only once the last live reference drops.
	// Go gives us no portable primitive to zero a string's backing
	// storage, so the returned secret's in-memory lifetime is bounded by
	// GC, not by this defer.
	//
	// The string return type is load-bearing: the OpenBao SDK's AppRole
	// and token auth methods accept `string`; changing the signature
	// would force a fork of an SDK surface we do not own. The defer still
	// pays for itself by shrinking the exposure of the raw file buffer,
	// which is the part we *can* control.
	defer zeroBytes(data)
	s := strings.TrimSpace(string(data))
	if s == "" {
		return "", fmt.Errorf("file %q is empty", path)
	}
	return s, nil
}

// zeroBytes overwrites the slice in place with zeros. Used by
// readTrimmedFile to scrub the raw file-read buffer before it is released
// to Go's allocator free pool — a CWE-316 defense-in-depth step that
// reduces (but does not eliminate) post-use credential exposure. See the
// readTrimmedFile comment for the exact scope and limits of this
// guarantee, in particular the separate immutable `string` allocation we
// cannot zero from here.
//
// Kept local to this package (rather than imported from jwtissuer) so
// pkg/openbao does not take a cross-package dependency on an unexported
// memory-hygiene helper.
func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// ifaceString extracts a string field from the untyped `map[string]interface{}`
// that the OpenBao Go SDK produces when it decodes a lookup-self payload.
// Returns "" if the key is absent or the value is not a string — callers
// are expected to validate non-emptiness. (Phase 15 / T190)
func ifaceString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok {
		return ""
	}
	s, _ := v.(string)
	return s
}

// ifaceInt extracts an integer field from the untyped lookup-self payload,
// tolerating the three numeric shapes the SDK may return depending on
// json.Decoder configuration: `float64` (default), `int64`, and
// `json.Number` (when UseNumber() is enabled). Returns 0 with no error
// when the key is absent so callers can treat "not set" as the zero
// value; returns an error only when the key is present but decodes to
// an unsupported type. (Phase 15 / T190)
func ifaceInt(m map[string]interface{}, key string) (int, error) {
	if m == nil {
		return 0, nil
	}
	v, ok := m[key]
	if !ok {
		return 0, nil
	}
	return parseTTL(v)
}

// ifaceBool extracts a boolean field from the untyped lookup-self payload.
// Returns false if the key is absent or the value is not a bool — callers
// that need to distinguish "absent" from "present and false" should read
// the map directly. (Phase 15 / T190)
func ifaceBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

// parseTTL accepts the TTL value shapes OpenBao's SDK returns
// (float64 from encoding/json, int from typed structs, json.Number when
// UseNumber() is enabled) and normalizes them to int seconds. It returns
// an error rather than silently falling back to 0 so misbehaving upstreams
// surface promptly during login.
func parseTTL(v interface{}) (int, error) {
	switch n := v.(type) {
	case float64:
		return int(n), nil
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, fmt.Errorf("unparseable json.Number %q: %w", n.String(), err)
		}
		return int(i), nil
	default:
		return 0, fmt.Errorf("unsupported ttl type %T", v)
	}
}
