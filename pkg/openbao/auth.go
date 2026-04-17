package openbao

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/bivas/agentkeeper/pkg/jwtissuer"
	api "github.com/openbao/openbao/api/v2"
)

// AuthMethod abstracts the authentication strategy for OpenBao.
type AuthMethod interface {
	// Login authenticates to OpenBao and returns the auth secret containing
	// the client token.
	Login(ctx context.Context, client *api.Client) (*api.Secret, error)

	// Name returns the auth method identifier for logging and metrics.
	Name() string
}

// jwtAuth authenticates to OpenBao using a locally-signed JWT.
type jwtAuth struct {
	issuer    *jwtissuer.Issuer
	mountPath string
	role      string
}

func (a *jwtAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error) {
	token, err := a.issuer.Issue()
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

	ttl := 0
	renewable := false
	if secret != nil && secret.Data != nil {
		if v, ok := secret.Data["ttl"]; ok {
			parsed, err := parseTTL(v)
			if err != nil {
				return nil, fmt.Errorf("openbao: token auth: parsing ttl: %w", err)
			}
			ttl = parsed
		}
		if v, ok := secret.Data["renewable"]; ok {
			if b, boolOK := v.(bool); boolOK {
				renewable = b
			}
		}
	}

	return &api.Secret{
		Auth: &api.SecretAuth{
			ClientToken:   token,
			LeaseDuration: ttl,
			Renewable:     renewable,
		},
	}, nil
}

func (a *tokenAuth) Name() string { return "token" }

// NewAuthMethod creates an AuthMethod based on the auth configuration.
// The accepted method names are kept in sync with supportedAuthMethods via
// the AuthConfig.validate path so additions can never diverge (ME10).
func NewAuthMethod(cfg AuthConfig) (AuthMethod, error) {
	if !isSupportedAuthMethod(cfg.Method) {
		return nil, fmt.Errorf("openbao: unsupported auth method %q", cfg.Method)
	}
	mountPath := cfg.MountPath
	switch cfg.Method {
	case "jwt":
		if mountPath == "" {
			mountPath = "jwt"
		}
		issuerCfg := jwtissuer.Config{
			Algorithm: cfg.JWT.Algorithm,
			Issuer:    cfg.JWT.Issuer,
			Subject:   cfg.JWT.Subject,
			Audience:  cfg.JWT.Audience,
			TTL:       cfg.JWT.TTL,
		}
		iss, err := jwtissuer.NewIssuer(cfg.JWT.SigningKeyFile, issuerCfg)
		if err != nil {
			return nil, fmt.Errorf("openbao: creating jwt issuer: %w", err)
		}
		return &jwtAuth{issuer: iss, mountPath: mountPath, role: cfg.JWT.Role}, nil

	case "approle":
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
