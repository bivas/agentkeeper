package secret

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteFormatted_RoundTrip_Encrypted(t *testing.T) {
	payload := []byte("encrypted-data-here")
	data := writeFormatted(FormatVersionEncrypted, payload)

	version, out, err := readFormatted(data)
	require.NoError(t, err)
	assert.Equal(t, FormatVersionEncrypted, version)
	assert.Equal(t, payload, out)
}

func TestWriteFormatted_RoundTrip_Base64(t *testing.T) {
	payload := []byte("base64-data-here")
	data := writeFormatted(FormatVersionBase64, payload)

	version, out, err := readFormatted(data)
	require.NoError(t, err)
	assert.Equal(t, FormatVersionBase64, version)
	assert.Equal(t, payload, out)
}

func TestReadFormatted_ZeroByteInput(t *testing.T) {
	_, _, err := readFormatted([]byte{})
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestReadFormatted_NilInput(t *testing.T) {
	_, _, err := readFormatted(nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrCorruptedFile))
}

func TestReadFormatted_UnrecognizedVersion(t *testing.T) {
	data := []byte{0xFF, 0x01, 0x02}
	_, _, err := readFormatted(data)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrUnsupportedFormat))
}

func TestWriteFormatted_VersionBytePrefix(t *testing.T) {
	payload := []byte("test")
	data := writeFormatted(FormatVersionEncrypted, payload)
	assert.Equal(t, byte(0x01), data[0])

	data = writeFormatted(FormatVersionBase64, payload)
	assert.Equal(t, byte(0x02), data[0])
}

func TestWriteFormatted_EmptyPayload(t *testing.T) {
	data := writeFormatted(FormatVersionBase64, []byte{})
	version, out, err := readFormatted(data)
	require.NoError(t, err)
	assert.Equal(t, FormatVersionBase64, version)
	assert.Empty(t, out)
}

func TestReadFormatted_SingleByte(t *testing.T) {
	data := []byte{FormatVersionEncrypted}
	version, out, err := readFormatted(data)
	require.NoError(t, err)
	assert.Equal(t, FormatVersionEncrypted, version)
	assert.Empty(t, out)
}
