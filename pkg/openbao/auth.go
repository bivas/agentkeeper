package openbao

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

	path := filepath.Join("auth", a.mountPath, "login")
	secret, err := client.Logical().WriteWithContext(ctx, path, map[string]interface{}{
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

	path := filepath.Join("auth", a.mountPath, "login")
	secret, err := client.Logical().WriteWithContext(ctx, path, map[string]interface{}{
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
			switch n := v.(type) {
			case float64:
				ttl = int(n)
			case int:
				ttl = n
			case json.Number:
				if i, err := n.Int64(); err == nil {
					ttl = int(i)
				}
			}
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
func NewAuthMethod(cfg AuthConfig) (AuthMethod, error) {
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

	default:
		return nil, fmt.Errorf("openbao: unsupported auth method %q", cfg.Method)
	}
}

func readTrimmedFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	s := strings.TrimSpace(string(data))
	if s == "" {
		return "", fmt.Errorf("file %q is empty", path)
	}
	return s, nil
}
