package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
)

// codec is the internal interface for encoding and decoding secret payloads.
type codec interface {
	Encode(plaintext []byte) ([]byte, error)
	Decode(data []byte) ([]byte, error)
	FormatVersion() byte
}

const (
	aesKeySize = 32
	nonceSize  = 12
)

type encryptedCodec struct {
	gcm cipher.AEAD
}

func newEncryptedCodec(key []byte) (*encryptedCodec, error) {
	if len(key) != aesKeySize {
		return nil, fmt.Errorf("%w: key must be exactly %d bytes, got %d", ErrKeyFileInvalid, aesKeySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrKeyFileInvalid, err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrKeyFileInvalid, err)
	}
	return &encryptedCodec{gcm: gcm}, nil
}

func (c *encryptedCodec) Encode(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}
	ciphertext := c.gcm.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

func (c *encryptedCodec) Decode(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: encrypted payload is empty", ErrCorruptedFile)
	}
	if len(data) < nonceSize+c.gcm.Overhead() {
		return nil, fmt.Errorf("%w: encrypted payload too short (%d bytes)", ErrCorruptedFile, len(data))
	}
	nonce := data[:nonceSize]
	ciphertext := data[nonceSize:]
	plaintext, err := c.gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptionFailed, err)
	}
	return plaintext, nil
}

func (c *encryptedCodec) FormatVersion() byte {
	return FormatVersionEncrypted
}

type base64Codec struct{}

func (c *base64Codec) Encode(plaintext []byte) ([]byte, error) {
	encoded := make([]byte, base64.StdEncoding.EncodedLen(len(plaintext)))
	base64.StdEncoding.Encode(encoded, plaintext)
	return encoded, nil
}

func (c *base64Codec) Decode(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: base64 payload is empty", ErrCorruptedFile)
	}
	decoded, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid base64 encoding: %v", ErrCorruptedFile, err)
	}
	return decoded, nil
}

func (c *base64Codec) FormatVersion() byte {
	return FormatVersionBase64
}
