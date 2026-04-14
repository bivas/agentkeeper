package secret

import (
	"crypto/rand"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateTestKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, aesKeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	return key
}

func TestEncryptedCodec_RoundTrip(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)

	plaintext := []byte("hello secret world")
	encoded, err := c.Encode(plaintext)
	require.NoError(t, err)

	decoded, err := c.Decode(encoded)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decoded)
}

func TestEncryptedCodec_DecryptWrongKey(t *testing.T) {
	key1 := generateTestKey(t)
	key2 := generateTestKey(t)

	c1, err := newEncryptedCodec(key1)
	require.NoError(t, err)
	c2, err := newEncryptedCodec(key2)
	require.NoError(t, err)

	plaintext := []byte("sensitive data")
	encoded, err := c1.Encode(plaintext)
	require.NoError(t, err)

	_, err = c2.Decode(encoded)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrDecryptionFailed))
}

func TestEncryptedCodec_DecryptTruncated(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)

	plaintext := []byte("data to encrypt")
	encoded, err := c.Encode(plaintext)
	require.NoError(t, err)

	truncated := encoded[:nonceSize+2]
	_, err = c.Decode(truncated)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestEncryptedCodec_DecryptEmpty(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)

	_, err = c.Decode([]byte{})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestEncryptedCodec_NonceUniqueness(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)

	plaintext := []byte("same plaintext")
	encoded1, err := c.Encode(plaintext)
	require.NoError(t, err)
	encoded2, err := c.Encode(plaintext)
	require.NoError(t, err)

	nonce1 := encoded1[:nonceSize]
	nonce2 := encoded2[:nonceSize]
	assert.NotEqual(t, nonce1, nonce2, "nonces must be unique across encryptions")
}

func TestEncryptedCodec_FormatVersion(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)
	assert.Equal(t, FormatVersionEncrypted, c.FormatVersion())
}

func TestEncryptedCodec_InvalidKeySize(t *testing.T) {
	_, err := newEncryptedCodec([]byte("too-short"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrKeyFileInvalid))
}

func TestEncryptedCodec_EmptyPlaintext(t *testing.T) {
	key := generateTestKey(t)
	c, err := newEncryptedCodec(key)
	require.NoError(t, err)

	encoded, err := c.Encode([]byte{})
	require.NoError(t, err)

	decoded, err := c.Decode(encoded)
	require.NoError(t, err)
	assert.Empty(t, decoded)
}

func TestBase64Codec_RoundTrip(t *testing.T) {
	c := &base64Codec{}
	plaintext := []byte("hello base64 world")

	encoded, err := c.Encode(plaintext)
	require.NoError(t, err)

	decoded, err := c.Decode(encoded)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decoded)
}

func TestBase64Codec_DecodeInvalid(t *testing.T) {
	c := &base64Codec{}
	_, err := c.Decode([]byte("not-valid-base64!!!"))
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestBase64Codec_DecodeEmpty(t *testing.T) {
	c := &base64Codec{}
	_, err := c.Decode([]byte{})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestBase64Codec_FormatVersion(t *testing.T) {
	c := &base64Codec{}
	assert.Equal(t, FormatVersionBase64, c.FormatVersion())
}

func TestBase64Codec_EncodeEmptyPlaintext(t *testing.T) {
	c := &base64Codec{}
	encoded, err := c.Encode([]byte{})
	require.NoError(t, err)
	assert.NotNil(t, encoded)
}
