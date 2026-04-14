package secret

import "context"

// SecretWriter is the write interface for secret lifecycle management.
// Segregated from SecretProvider so read-only consumers do not depend
// on write capabilities.
type SecretWriter interface { //nolint:revive // name prescribed by spec contract
	// Put stores a secret under the given logical name. If a secret already
	// exists for this name, it is overwritten.
	//
	// Errors:
	//   - ErrInvalidName: logical name fails validation
	//   - ErrPathTraversal: name resolves outside the base directory
	Put(ctx context.Context, name string, value []byte) error

	// Delete removes the secret for the given logical name.
	//
	// Errors:
	//   - ErrNotFound: no secret exists for this logical name
	//   - ErrInvalidName: logical name fails validation
	//   - ErrPathTraversal: name resolves outside the base directory
	Delete(ctx context.Context, name string) error
}
