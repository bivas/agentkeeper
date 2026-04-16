package secret

import "errors"

// Sentinel errors returned by the secret provider operations.
var (
	ErrNotFound            = errors.New("secret not found")
	ErrPathTraversal       = errors.New("path traversal detected")
	ErrInvalidName         = errors.New("invalid logical name")
	ErrDecryptionFailed    = errors.New("decryption failed")
	ErrUnsupportedFormat   = errors.New("unsupported file format version")
	ErrCorruptedFile       = errors.New("corrupted or truncated file")
	ErrKeyFileInvalid      = errors.New("encryption key file invalid")
	ErrBaseDirInaccessible = errors.New("base directory inaccessible")

	ErrProviderUnavailable  = errors.New("provider unavailable")
	ErrProviderAccessDenied = errors.New("provider access denied")
	ErrProviderInternal     = errors.New("provider internal error")
)
