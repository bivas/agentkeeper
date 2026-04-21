// Package openbao implements an OpenBao-backed SecretProvider.
package openbao

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// defaultRequestTimeout bounds a single OpenBao API call. Formerly the
// `timeout` public-YAML key; promoted to an unexported package constant
// under FR-090 because operators do not need to tune it and any override
// was a historical footgun that masked latency regressions at the
// transport layer rather than surfacing them.
const defaultRequestTimeout = 10 * time.Second

// defaultHealthTimeout is the aggregate budget for one HealthWithContext
// probe. Formerly the `health_timeout` public-YAML key; promoted to an
// unexported package constant under FR-090 for the same reason as
// defaultRequestTimeout. The broker's /healthz aggregator applies its
// own 2s cap so the provider's health budget stays inside it.
const defaultHealthTimeout = 2 * time.Second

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
//
// The schema is the nested post-FR-090 shape documented in
// specs/008-openbao-provider/contracts/broker-config.md §YAML Example.
// The 11-entry legacy flat-key surface (kv_mount, kv_version, path_prefix,
// timeout, health_timeout, auth.mount_path, auth.jwt.signing_key_file,
// auth.jwt.subject, tls.ca_cert_file, tls.client_cert_file,
// tls.client_key_file) is rejected at Load time and never mapped
// back into this struct — see legacyFlatKeys / CheckLegacyFlatKeys.
type Config struct {
	Address   string     `mapstructure:"address"`
	Namespace string     `mapstructure:"namespace"`
	KV        KVConfig   `mapstructure:"kv"`
	Auth      AuthConfig `mapstructure:"auth"`
	TLS       TLSConfig  `mapstructure:"tls"`
}

// KVConfig captures the KV engine mount, version, and shared path prefix.
// Version is a string ("v1" / "v2") rather than an int so the public
// YAML surface stays uniform with the rest of the nested schema and so a
// typo (e.g. `version: 3`) surfaces as a validation error naming the
// acceptable set rather than a strconv parse error on decode.
type KVConfig struct {
	Mount      string `mapstructure:"mount"`
	Version    string `mapstructure:"version"`
	PathPrefix string `mapstructure:"path_prefix"`
}

// AuthConfig holds the authentication method selection and per-method
// settings. Each per-method block owns its own MountPath; there is no
// shared top-level mount_path under FR-090.
type AuthConfig struct {
	Method  string            `mapstructure:"method"`
	JWT     JWTAuthConfig     `mapstructure:"jwt"`
	AppRole AppRoleAuthConfig `mapstructure:"approle"`
	Token   TokenAuthConfig   `mapstructure:"token"`
}

// JWTAuthConfig holds settings for JWT-based authentication to OpenBao.
//
// KeyFile replaces the pre-FR-090 SigningKeyFile name. Audience is
// required; Role is optional with a Viper default of "broker" applied
// at load time (see Load / cmd/secret-broker setDefaults). The JWT `sub`
// claim is NOT configured here — it is derived at issue time by the
// auth layer as "<issuer>/<role>" to eliminate the pre-closure footgun
// where operators could set a Subject that did not match the OpenBao
// role's bound_subject.
type JWTAuthConfig struct {
	MountPath string        `mapstructure:"mount_path"`
	KeyFile   string        `mapstructure:"key_file"`
	Algorithm string        `mapstructure:"algorithm"`
	Issuer    string        `mapstructure:"issuer"`
	Audience  string        `mapstructure:"audience"`
	TTL       time.Duration `mapstructure:"ttl"`
	Role      string        `mapstructure:"role"`
}

// AppRoleAuthConfig holds settings for AppRole-based authentication to
// OpenBao. Each method owns its own MountPath under FR-090.
type AppRoleAuthConfig struct {
	MountPath    string `mapstructure:"mount_path"`
	RoleIDFile   string `mapstructure:"role_id_file"`
	SecretIDFile string `mapstructure:"secret_id_file"`
}

// TokenAuthConfig holds settings for static token authentication.
type TokenAuthConfig struct {
	TokenFile string `mapstructure:"token_file"`
}

// TLSConfig holds TLS/mTLS settings for the OpenBao client connection
// under the nested post-FR-090 schema.
type TLSConfig struct {
	CA         TLSCA     `mapstructure:"ca"`
	Client     TLSClient `mapstructure:"client"`
	SkipVerify bool      `mapstructure:"skip_verify"`
}

// TLSCA holds the PEM-encoded CA bundle used to verify the OpenBao
// server certificate.
type TLSCA struct {
	File string `mapstructure:"file"`
}

// TLSClient holds the PEM-encoded mTLS client cert + key pair.
type TLSClient struct {
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
}

// legacyFlatKeys is the canonical 11-entry deny-list sourced byte-for-byte
// from specs/008-openbao-provider/contracts/broker-config.md §Removed vs.
// Old Schema. Any of these appearing in decoded config — with or without
// a prefix like "provider.openbao." — MUST be rejected at load time per
// FR-090 NO-BACKWARD-COMPAT policy.
var legacyFlatKeys = []string{
	"kv_mount",
	"kv_version",
	"path_prefix",
	"timeout",
	"health_timeout",
	"auth.mount_path",
	"auth.jwt.signing_key_file",
	"auth.jwt.subject",
	"tls.ca_cert_file",
	"tls.client_cert_file",
	"tls.client_key_file",
}

// LegacyFlatKeys returns a copy of the canonical 11-entry deny-list for
// the pre-FR-090 flat config surface. Exposed so the broker-side
// loader in cmd/secret-broker can enforce the same deny-list against
// its provider.openbao subtree without duplicating the list.
func LegacyFlatKeys() []string {
	out := make([]string, len(legacyFlatKeys))
	copy(out, legacyFlatKeys)
	return out
}

// CheckLegacyFlatKeys scans keys (Viper-style dotted paths) for any entry
// in the canonical deny-list, optionally accepting a prefix (e.g.
// "provider.openbao") used by the broker-side loader. The first match
// yields a deterministic error naming the legacy key and pointing
// operators at the contracts migration table.
//
// keys is typically the return of viper.AllKeys(); the scan is O(keys *
// deny-list), fine for config sizes we care about.
func CheckLegacyFlatKeys(keys []string, prefix string) error {
	denied := make(map[string]struct{}, len(legacyFlatKeys))
	for _, k := range legacyFlatKeys {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		denied[full] = struct{}{}
	}
	// Sort a copy so the first-hit error is deterministic across runs and
	// across map iteration orders.
	sorted := make([]string, len(keys))
	copy(sorted, keys)
	sort.Strings(sorted)
	for _, k := range sorted {
		if _, ok := denied[k]; ok {
			return fmt.Errorf(
				"openbao: legacy flat key %q is not supported after FR-090 reshape; "+
					"see specs/008-openbao-provider/contracts/broker-config.md", k)
		}
	}
	return nil
}

// Load parses YAML data describing the openbao provider subtree, rejects
// the legacy flat-key deny-list, decodes strictly into Config (unknown
// keys produce an error), applies the Viper default for auth.jwt.role
// ("broker") when the field is absent from the YAML, and validates.
//
// Load is the single source of truth for pkg/openbao's public YAML
// contract. The broker-side loader in cmd/secret-broker reuses
// CheckLegacyFlatKeys + (*Config).Validate against its own nested
// decoder wiring so the same deny-list is enforced whether the provider
// is constructed directly from YAML (pkg tests) or through the broker
// (production).
func Load(data []byte) (*Config, error) {
	v := viper.New()
	v.SetConfigType("yaml")
	if err := v.ReadConfig(bytes.NewReader(data)); err != nil {
		return nil, fmt.Errorf("openbao: parsing config yaml: %w", err)
	}

	presentKeys := v.AllKeys()
	if err := CheckLegacyFlatKeys(presentKeys, ""); err != nil {
		return nil, err
	}

	var cfg Config
	if err := v.UnmarshalExact(&cfg); err != nil {
		return nil, fmt.Errorf("openbao: decoding config: %w", err)
	}

	// Viper default for the optional auth.jwt.role field: "broker".
	// Applied only when the YAML does not mention the key at all; an
	// explicit `role: ""` must fail closed via Validate() below (R5.2
	// PO-fidelity fix — AGE-343).
	if cfg.Auth.Method == "jwt" && !containsKey(presentKeys, "auth.jwt.role") {
		cfg.Auth.JWT.Role = "broker"
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func containsKey(keys []string, target string) bool {
	for _, k := range keys {
		if k == target {
			return true
		}
	}
	return false
}

// Validate checks that the Config is complete and self-consistent per the
// post-FR-090 schema. Timeout / HealthTimeout are not validated here
// because they are no longer operator-tunable (defaultRequestTimeout /
// defaultHealthTimeout constants cover both).
func (c *Config) Validate() error {
	if c.Address == "" {
		return errors.New("openbao: address is required")
	}
	if c.KV.Mount == "" {
		return errors.New("openbao: kv.mount is required")
	}
	if c.KV.Version != "v1" && c.KV.Version != "v2" {
		return fmt.Errorf("openbao: kv.version must be \"v1\" or \"v2\", got %q", c.KV.Version)
	}
	if c.KV.PathPrefix != "" {
		if err := validatePathPrefix(c.KV.PathPrefix); err != nil {
			return err
		}
	}
	if strings.HasPrefix(strings.ToLower(c.Address), "http://") &&
		(c.TLS.CA.File != "" || c.TLS.Client.CertFile != "" || c.TLS.Client.KeyFile != "") {
		return fmt.Errorf(
			"openbao: address %q must use \"https://\" scheme when any TLS material is configured (ca.file / client.cert_file / client.key_file)",
			c.Address,
		)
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
func validateMountPath(mountPath, field string) error {
	if mountPath == "" {
		return nil
	}
	if strings.HasPrefix(mountPath, "/") {
		return fmt.Errorf("openbao: %s must not be absolute: %q", field, mountPath)
	}
	for _, seg := range strings.Split(mountPath, "/") {
		if seg == ".." {
			return fmt.Errorf("openbao: %s must not contain '..': %q", field, mountPath)
		}
	}
	return nil
}

// validate enforces two TLS invariants:
//   - mTLS consistency — if either half of the client-cert pair is
//     configured, both must be (ME2).
//   - tls.skip_verify=true without a tls.ca.file is rejected so the
//     operator cannot accidentally leave a production deployment with
//     no verification path at all. If they truly want no verification,
//     they must still provide a CA bundle (or explicitly ignore it);
//     the combination of skip_verify=true AND no CA is almost always
//     a config mistake.
func (c *TLSConfig) validate() error {
	if (c.Client.CertFile == "") != (c.Client.KeyFile == "") {
		return errors.New("openbao: tls.client.cert_file and tls.client.key_file must both be set or both be empty")
	}
	if c.SkipVerify && c.CA.File == "" {
		return errors.New("openbao: tls.skip_verify=true requires tls.ca.file to be set")
	}
	return nil
}

// LogStartupAdvisories emits diagnostic INFO-level notices for TLS
// config combinations that are syntactically valid (Validate() passes)
// but operationally ambiguous enough to warrant a one-shot signal at
// startup. L5 case: `skip_verify=true` alongside a configured
// `tls.ca.file` means the CA bundle will never actually be consulted
// during the TLS handshake (skip_verify short-circuits verification
// entirely) but the operator has still taken the trouble to wire one
// in — almost always a belt-and-braces posture that should be made
// visible in logs rather than silently accepted. Called from
// NewProvider after Validate() passes so o.logger is available; kept
// as a standalone method (not folded into validate()) to avoid
// threading *zap.Logger through the Config.Validate() signature
// surface consumed by the ~25 existing test call sites.
func (c *TLSConfig) LogStartupAdvisories(logger *zap.Logger) {
	if logger == nil {
		return
	}
	if c.SkipVerify && c.CA.File != "" {
		logger.Info("openbao.tls.skip_verify_with_ca",
			zap.String("message", "CA bundle ignored because skip_verify=true; retained as a belt-and-braces signal only"),
			zap.String("ca_file", c.CA.File),
		)
	}
}

func (c *JWTAuthConfig) validate() error {
	if err := validateMountPath(c.MountPath, "auth.jwt.mount_path"); err != nil {
		return err
	}
	if c.KeyFile == "" {
		return errors.New("openbao: auth.jwt.key_file is required")
	}
	switch c.Algorithm {
	case "RS256", "ES256", "HS256":
	case "":
		return errors.New("openbao: auth.jwt.algorithm is required")
	default:
		return fmt.Errorf("openbao: unsupported jwt algorithm %q", c.Algorithm)
	}
	if c.Audience == "" {
		return errors.New("openbao: auth.jwt.audience is required")
	}
	// Role is optional: Viper defaults it to "broker" at load time. We
	// only reject an *explicit* empty-string override per the R5.2
	// PO-fidelity fix (AGE-343, 2026-04-17). Direct struct-literal
	// construction that leaves Role at its zero value is treated as
	// the same class of explicit override — callers that want the
	// default MUST go through Load (or set Role themselves).
	if c.Role == "" {
		return errors.New("openbao: auth.jwt.role must be non-empty when explicitly set")
	}
	if c.TTL <= 0 {
		return errors.New("openbao: auth.jwt.ttl must be positive")
	}
	return nil
}

func (c *AppRoleAuthConfig) validate() error {
	if err := validateMountPath(c.MountPath, "auth.approle.mount_path"); err != nil {
		return err
	}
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
