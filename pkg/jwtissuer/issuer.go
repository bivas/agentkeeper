package jwtissuer

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Issuer signs JWTs using a pre-loaded private key.
type Issuer struct {
	signer    crypto.Signer
	hmacKey   []byte
	algorithm string
	issuer    string
	subject   string
	audience  string
	ttl       time.Duration
}

// NewIssuer creates a JWT issuer from a key file.
// For RS256/ES256, the file must be PEM-encoded.
// For HS256, the file is read as raw bytes (minimum 32 bytes).
// Key file bytes are zeroed in memory after parsing.
func NewIssuer(keyFile string, cfg Config) (*Issuer, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	keyBytes, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("jwtissuer: reading key file: %w", err)
	}
	defer zeroBytes(keyBytes)

	iss := &Issuer{
		algorithm: cfg.Algorithm,
		issuer:    cfg.Issuer,
		subject:   cfg.Subject,
		audience:  cfg.Audience,
		ttl:       cfg.TTL,
	}

	switch cfg.Algorithm {
	case "HS256":
		if len(keyBytes) < 32 {
			return nil, errors.New("jwtissuer: HS256 key must be at least 32 bytes")
		}
		iss.hmacKey = make([]byte, len(keyBytes))
		copy(iss.hmacKey, keyBytes)
	case "RS256":
		key, parseErr := parsePrivateKey(keyBytes)
		if parseErr != nil {
			return nil, fmt.Errorf("jwtissuer: parsing RSA key: %w", parseErr)
		}
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("jwtissuer: expected RSA private key for RS256, got %T", key)
		}
		iss.signer = rsaKey
	case "ES256":
		key, parseErr := parsePrivateKey(keyBytes)
		if parseErr != nil {
			return nil, fmt.Errorf("jwtissuer: parsing ECDSA key: %w", parseErr)
		}
		ecKey, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("jwtissuer: expected ECDSA private key for ES256, got %T", key)
		}
		if ecKey.Curve != elliptic.P256() {
			return nil, fmt.Errorf("jwtissuer: ES256 requires P-256 curve, got %s", ecKey.Curve.Params().Name)
		}
		iss.signer = ecKey
	}

	return iss, nil
}

// Issue signs a new JWT with current timestamps and a unique jti.
func (i *Issuer) Issue() (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": i.issuer,
		"sub": i.subject,
		"aud": i.audience,
		"iat": now.Unix(),
		"exp": now.Add(i.ttl).Unix(),
		"jti": uuid.New().String(),
	}

	var method jwt.SigningMethod
	var key interface{}

	switch i.algorithm {
	case "RS256":
		method = jwt.SigningMethodRS256
		key = i.signer
	case "ES256":
		method = jwt.SigningMethodES256
		key = i.signer
	case "HS256":
		method = jwt.SigningMethodHS256
		key = i.hmacKey
	default:
		return "", fmt.Errorf("jwtissuer: unsupported algorithm %q", i.algorithm)
	}

	token := jwt.NewWithClaims(method, claims)
	return token.SignedString(key)
}

func parsePrivateKey(keyBytes []byte) (crypto.PrivateKey, error) {
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		return nil, errors.New("no PEM block found")
	}

	switch block.Type {
	case "RSA PRIVATE KEY":
		return x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		return x509.ParseECPrivateKey(block.Bytes)
	case "PRIVATE KEY":
		return x509.ParsePKCS8PrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("unsupported PEM block type %q", block.Type)
	}
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// GenerateRSAKeyPEM generates an RSA private key in PEM format (for testing).
func GenerateRSAKeyPEM() ([]byte, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}), nil
}

// GenerateECDSAKeyPEM generates an ECDSA P-256 private key in PEM format (for testing).
func GenerateECDSAKeyPEM() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: der,
	}), nil
}
