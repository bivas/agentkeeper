// Package jwtissuertest hosts key-generation helpers that are useful only
// to unit and system tests. Keeping them in a dedicated `_test` subpackage
// guarantees that production consumers of pkg/jwtissuer cannot accidentally
// depend on or expose RSA/ECDSA key generation in their public API (H8).
package jwtissuertest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
)

// GenerateRSAKeyPEM generates a 2048-bit RSA private key in PKCS#1 PEM.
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

// GenerateECDSAKeyPEM generates an ECDSA P-256 private key in SEC1 PEM.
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
