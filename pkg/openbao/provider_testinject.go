//go:build test_internal

package openbao

// WithAuthMethodFactoryForTest is a test-only Option that replaces
// the default authMethod constructor (NewAuthMethod) invoked by
// NewProvider with an injected factory. It is guarded by the
// `test_internal` build tag so production builds (`go build ./...`)
// never compile it and production callers cannot reach the factory
// seam. Phase 19k / M5 / FR-019 uses it to force an initial-login
// failure deterministically so the HMAC-zeroing guarantee on the
// error path can be asserted without depending on network behaviour.
func WithAuthMethodFactoryForTest(f func(AuthConfig) (AuthMethod, error)) Option {
	return func(o *providerOptions) {
		o.authMethodFactory = f
	}
}
