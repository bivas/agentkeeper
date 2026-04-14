package secret

import "context"

// SecretProvider is the read interface for secret retrieval.
// Implementations must be safe for concurrent use.
type SecretProvider interface { //nolint:revive // name prescribed by spec contract
	// Get retrieves a secret by logical name. Returns the decrypted/decoded
	// value or an error.
	//
	// Errors:
	//   - ErrNotFound: no secret exists for this logical name
	//   - ErrInvalidName: logical name fails validation
	//   - ErrPathTraversal: name resolves outside the base directory
	//   - ErrDecryptionFailed: wrong encryption key or corrupted ciphertext
	//   - ErrUnsupportedFormat: unrecognized file format version
	//   - ErrCorruptedFile: truncated, zero-byte, or structurally invalid file
	Get(ctx context.Context, name string) (SecretValue, error)

	// Name returns the provider's identifier (e.g., "file").
	Name() string

	// Health reports the provider's operational status.
	Health() HealthStatus
}
