//go:build test_internal

package jwtissuer

// HMACKeyForTest returns the current HS256 hmacKey buffer.
//
// This is a test-only accessor guarded by the `test_internal` build
// tag so production builds (`go build ./...`) never compile it and
// the hmacKey field remains unexported in production. Phase 19k /
// M5 / FR-019 uses it (via a slice captured BEFORE Close() zeros
// the underlying array) to assert that NewProvider's error path
// closes the AuthMethod and therefore zero-fills the HMAC material
// on initial-login failure.
func (i *Issuer) HMACKeyForTest() []byte {
	return i.hmacKey
}
