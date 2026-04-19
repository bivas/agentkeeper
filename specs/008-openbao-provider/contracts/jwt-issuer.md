# Contract: JWT Issuer

Public package `pkg/jwtissuer/` providing in-process JWT signing.

> **Post-FR-090 (AGE-341 closure).** The pre-closure configurable
> `Subject` field has been removed. `sub` is **derived** at issue time
> as `"<Issuer>/<Role>"`, where `Role` is threaded in from the
> OpenBao JWT auth config (`cfg.Auth.JWT.Role`, defaulted to
> `"broker"` by Viper per R5.2, 2026-04-17). This removes a foot-gun
> where operators could set `sub` to a value that did not match
> OpenBao's `bound_subject` and get a confusing 400 at login time.

```go
// pkg/jwtissuer/issuer.go
type Issuer struct { /* unexported fields */ }

type Config struct {
    Algorithm string        // "RS256" (default), "ES256", "HS256"
    Issuer    string        // JWT `iss` claim (default "agentkeeper-broker")
    Audience  string        // JWT `aud` claim (required — PRD edit FR-090)
    TTL       time.Duration // Token validity (default 5m)
    // No `Subject` field — removed under FR-090. `sub` is derived at
    // Issue() time from `Issuer` + a Role argument threaded in by the
    // JWT auth method (see `contracts/auth-method.md` §Login flow).
}

// NewIssuer creates a JWT issuer from a PEM-encoded key file.
// Returns error if the key is malformed or incompatible with the algorithm.
// Key bytes are zeroed in memory after parsing.
func NewIssuer(keyFile string, cfg Config) (*Issuer, error)

// Issue signs a new JWT with current timestamps and a unique jti.
// The `sub` claim is derived as fmt.Sprintf("%s/%s", cfg.Issuer, role)
// where `role` is supplied by the caller (the JWT auth method passes
// `cfg.Auth.JWT.Role`).
func (i *Issuer) Issue(role string) (string, error)
```

## JWT Structure

**Header**:
```json
{
  "alg": "RS256",
  "typ": "JWT"
}
```

**Payload** (post-FR-090 — for default `Issuer: "agentkeeper-broker"` +
`Role: "broker"`; `sub` is derived, never operator-configured):
```json
{
  "iss": "agentkeeper-broker",
  "sub": "agentkeeper-broker/broker",
  "aud": "openbao",
  "iat": 1713264000,
  "exp": 1713264300,
  "jti": "550e8400-e29b-41d4-a716-446655440000"
}
```

## Key Validation Rules

| Algorithm | Key Type | PEM Block Type |
|-----------|----------|---------------|
| RS256 | `*rsa.PrivateKey` | `RSA PRIVATE KEY` or `PRIVATE KEY` (PKCS#8) |
| ES256 | `*ecdsa.PrivateKey` (P-256) | `EC PRIVATE KEY` or `PRIVATE KEY` (PKCS#8) |
| HS256 | `[]byte` (≥32 bytes) | Raw file, no PEM encoding |

Mismatched key/algorithm combinations return an error at construction time.

## Security

- Key bytes read from file are zeroed immediately after parsing into
  `crypto.Signer` or HMAC key
- The `Issuer` holds the parsed key object, not raw bytes
- For HS256, the raw key bytes are retained (HMAC requires them) but the
  file-read buffer is zeroed
