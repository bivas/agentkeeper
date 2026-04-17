// Package openbao implements an OpenBao-backed SecretProvider.
package openbao

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// supportedAuthMethods is the canonical list of auth-method identifiers
// that both AuthConfig.validate and NewAuthMethod accept. Keeping a single
// source avoids divergence (ME10) when new methods are added.
var supportedAuthMethods = []string{"jwt", "approle", "token"}

func isSupportedAuthMethod(method string) bool {
	for _, m := range supportedAuthMethods {
		if m == method {
			return true
		}
	}
	return false
}

// Config is the top-level configuration for the OpenBao secret provider.
type Config struct {
	Address       string        `mapstructure:"address"`
	KVMount       string        `mapstructure:"kv_mount"`
	KVVersion     int           `mapstructure:"kv_version"`
	PathPrefix    string        `mapstructure:"path_prefix"`
	Auth          AuthConfig    `mapstructure:"auth"`
	TLS           TLSConfig     `mapstructure:"tls"`
	Timeout       time.Duration `mapstructure:"timeout"`
	HealthTimeout time.Duration `mapstructure:"health_timeout"`
}

// AuthConfig holds the authentication method selection and per-method settings.
type AuthConfig struct {
	Method    string            `mapstructure:"method"`
	MountPath string            `mapstructure:"mount_path"`
	JWT       JWTAuthConfig     `mapstructure:"jwt"`
	AppRole   AppRoleAuthConfig `mapstructure:"approle"`
	Token     TokenAuthConfig   `mapstructure:"token"`
}

// JWTAuthConfig holds settings for JWT-based authentication to OpenBao.
type JWTAuthConfig struct {
	SigningKeyFile string        `mapstructure:"signing_key_file"`
	Algorithm      string        `mapstructure:"algorithm"`
	Issuer         string        `mapstructure:"issuer"`
	Subject        string        `mapstructure:"subject"`
	Audience       string        `mapstructure:"audience"`
	TTL            time.Duration `mapstructure:"ttl"`
	Role           string        `mapstructure:"role"`
}

// AppRoleAuthConfig holds settings for AppRole-based authentication to OpenBao.
type AppRoleAuthConfig struct {
	RoleIDFile   string `mapstructure:"role_id_file"`
	SecretIDFile string `mapstructure:"secret_id_file"`
}

// TokenAuthConfig holds settings for static token authentication to OpenBao.
type TokenAuthConfig struct {
	TokenFile string `mapstructure:"token_file"`
}

// TLSConfig holds TLS/mTLS settings for the OpenBao client connection.
type TLSConfig struct {
	CACertFile     string `mapstructure:"ca_cert_file"`
	ClientCertFile string `mapstructure:"client_cert_file"`
	ClientKeyFile  string `mapstructure:"client_key_file"`
	SkipVerify     bool   `mapstructure:"skip_verify"`
}

// Validate checks that the OpenBaoConfig is complete and self-consistent.
func (c *Config) Validate() error {
	if c.Address == "" {
		return errors.New("openbao: address is required")
	}
	if c.KVMount == "" {
		return errors.New("openbao: kv_mount is required")
	}
	if c.KVVersion != 1 && c.KVVersion != 2 {
		return fmt.Errorf("openbao: kv_version must be 1 or 2, got %d", c.KVVersion)
	}
	if c.Timeout <= 0 {
		return errors.New("openbao: timeout must be positive")
	}
	if c.HealthTimeout < 0 {
		return errors.New("openbao: health_timeout must be non-negative")
	}
	if c.PathPrefix != "" {
		if err := validatePathPrefix(c.PathPrefix); err != nil {
			return err
		}
	}
	if err := c.TLS.validate(); err != nil {
		return err
	}
	return c.Auth.validate()
}

func (c *AuthConfig) validate() error {
	if c.Method == "" {
		return errors.New("openbao: auth.method is required")
	}
	if !isSupportedAuthMethod(c.Method) {
		return fmt.Errorf("openbao: unsupported auth method %q", c.Method)
	}
	if err := validateMountPath(c.MountPath); err != nil {
		return err
	}
	switch c.Method {
	case "jwt":
		return c.JWT.validate()
	case "approle":
		return c.AppRole.validate()
	case "token":
		return c.Token.validate()
	}
	// Unreachable — isSupportedAuthMethod gated the switch above.
	return fmt.Errorf("openbao: unsupported auth method %q", c.Method)
}

// validateMountPath rejects traversal sequences and absolute paths so the
// configured mount cannot escape the auth namespace (CISO L1 / CWE-22).
// Empty strings are allowed here because each auth method supplies a
// default mount when unset.
func validateMountPath(mountPath string) error {
	if mountPath == "" {
		return nil
	}
	if strings.HasPrefix(mountPath, "/") {
		return fmt.Errorf("openbao: auth.mount_path must not be absolute: %q", mountPath)
	}
	for _, seg := range strings.Split(mountPath, "/") {
		if seg == ".." {
			return fmt.Errorf("openbao: auth.mount_path must not contain '..': %q", mountPath)
		}
	}
	return nil
}

// validate enforces mTLS consistency — if either half of the client-cert
// pair is configured, both must be (ME2).
func (c *TLSConfig) validate() error {
	if (c.ClientCertFile == "") != (c.ClientKeyFile == "") {
		return errors.New("openbao: tls.client_cert_file and tls.client_key_file must both be set or both be empty")
	}
	return nil
}

func (c *JWTAuthConfig) validate() error {
	if c.SigningKeyFile == "" {
		return errors.New("openbao: auth.jwt.signing_key_file is required")
	}
	switch c.Algorithm {
	case "RS256", "ES256", "HS256":
	case "":
		return errors.New("openbao: auth.jwt.algorithm is required")
	default:
		return fmt.Errorf("openbao: unsupported jwt algorithm %q", c.Algorithm)
	}
	if c.Role == "" {
		return errors.New("openbao: auth.jwt.role is required")
	}
	if c.Audience == "" {
		return errors.New("openbao: auth.jwt.audience is required")
	}
	if c.TTL <= 0 {
		return errors.New("openbao: auth.jwt.ttl must be positive")
	}
	return nil
}

func (c *AppRoleAuthConfig) validate() error {
	if c.RoleIDFile == "" {
		return errors.New("openbao: auth.approle.role_id_file is required")
	}
	if c.SecretIDFile == "" {
		return errors.New("openbao: auth.approle.secret_id_file is required")
	}
	return nil
}

func (c *TokenAuthConfig) validate() error {
	if c.TokenFile == "" {
		return errors.New("openbao: auth.token.token_file is required")
	}
	return nil
}
