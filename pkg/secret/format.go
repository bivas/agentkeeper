package secret

import "fmt"

// Format version bytes prefixed to each stored secret file on disk.
const (
	FormatVersionEncrypted byte = 0x01
	FormatVersionBase64    byte = 0x02
)

var supportedVersions = map[byte]bool{
	FormatVersionEncrypted: true,
	FormatVersionBase64:    true,
}

func writeFormatted(version byte, payload []byte) []byte {
	out := make([]byte, 1+len(payload))
	out[0] = version
	copy(out[1:], payload)
	return out
}

func readFormatted(data []byte) (byte, []byte, error) {
	if len(data) == 0 {
		return 0, nil, fmt.Errorf("%w: file is empty", ErrCorruptedFile)
	}
	version := data[0]
	if !supportedVersions[version] {
		return 0, nil, fmt.Errorf("%w: version byte 0x%02x", ErrUnsupportedFormat, version)
	}
	return version, data[1:], nil
}
