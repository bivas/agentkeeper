# Contract: JWT Issuer

Public package `pkg/jwtissuer/` providing in-process JWT signing.

```go
// pkg/jwtissuer/issuer.go
type Issuer struct { /* unexported fields */ }

type Config struct {
    Algorithm string        // "RS256" (default), "ES256", "HS256"
    Issuer    string        // JWT `iss` claim (default "agentkeeper-broker")
    Subject   string        // JWT `sub` claim (required)
    Audience  string        // JWT `aud` claim (required)
    TTL       time.Duration // Token validity (default 5m)
}

// NewIssuer creates a JWT issuer from a PEM-encoded key file.
// Returns error if the key is malformed or incompatible with the algorithm.
// Key bytes are zeroed in memory after parsing.
func NewIssuer(keyFile string, cfg Config) (*Issuer, error)

// Issue signs a new JWT with current timestamps and a unique jti.
func (i *Issuer) Issue() (string, error)
```

## JWT Structure

**Header**:
```json
{
  "alg": "RS256",
  "typ": "JWT"
}
```

**Payload**:
```json
{
  "iss": "agentkeeper-broker",
  "sub": "secret-broker-prod",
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
