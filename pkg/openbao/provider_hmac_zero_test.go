//go:build test_internal

package openbao

import (
	"context"
	"errors"
	"testing"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewProvider_JWTAuth_LoginFailure_ZeroesHMACKey pins the Phase
// 19k / M5 / FR-019 memory-hygiene invariant: when NewProvider's
// initial Login() call fails, the HS256 `hmacKey` buffer held by
// the JWT issuer MUST be zero-filled before NewProvider returns so
// the key material never lingers in process memory until GC.
//
// The test is guarded by `//go:build test_internal` so it never
// compiles into production builds; the `HMACKeyForTest` accessor on
// jwtissuer.Issuer is guarded by the same tag for the same reason
// (see pkg/jwtissuer/issuer_testexports.go). Running requires
// `-tags=test_internal`, e.g.
//
//	go test -tags=test_internal ./pkg/openbao/... -run \
//	    '^TestNewProvider_JWTAuth_LoginFailure_'
//
// Strategy (path (a) per tasks.md §Phase 19k T350):
//  1. Inject a spy AuthMethod via the test-only
//     WithAuthMethodFactoryForTest seam (also tag-guarded). The
//     factory wraps the real NewAuthMethod output so a real
//     jwtissuer.Issuer with a real HS256 key is created.
//  2. Capture the issuer's hmacKey as a slice reference BEFORE
//     Close() fires; the slice shares the underlying array with
//     the issuer's field, so zeroBytes-then-nil inside Close
//     propagates to the captured slice even after the field is
//     cleared.
//  3. Force Login() to return a synthetic error.
//  4. Assert (i) NewProvider returns (nil, err), (ii) err wraps the
//     forced Login error, (iii) authMethod.Close() was invoked
//     exactly once (spy hook counter), (iv) the captured hmacKey
//     buffer is all zeros after NewProvider returns.
//
// On pre-T351 HEAD (no deferred Close in NewProvider's error path),
// (iii) and (iv) FAIL — the HS256 key bytes remain readable until
// GC. On post-T351 HEAD the deferred conditional close fires,
// jwtAuth.Close delegates to issuer.Close which calls zeroBytes on
// the hmacKey underlying array, and both assertions PASS.
func TestNewProvider_JWTAuth_LoginFailure_ZeroesHMACKey(t *testing.T) {
	forcedLoginErr := errors.New("forced login fail")

	cfg := Config{
		// Address is never contacted: the spy's Login short-circuits
		// before any HTTP call, and cfg.Validate only requires a
		// non-empty HTTP(S) address with no TLS material conflict.
		Address: "http://127.0.0.1:1",
		KV: KVConfig{
			Mount:   "secret",
			Version: "v2",
		},
		Auth: AuthConfig{
			Method: "jwt",
			JWT: JWTAuthConfig{
				KeyFile:   hmacKeyFileForAuth(t),
				Algorithm: "HS256",
				Issuer:    "agentkeeper-broker",
				Audience:  "openbao",
				TTL:       5 * time.Minute,
				Role:      "broker",
			},
		},
	}

	var (
		capturedKey    []byte
		spyCloseCalls  int
		factoryInvokes int
	)

	factory := func(inner AuthConfig) (AuthMethod, error) {
		factoryInvokes++
		inner2, err := NewAuthMethod(inner)
		if err != nil {
			return nil, err
		}
		realJWT, ok := inner2.(*jwtAuth)
		require.True(t, ok,
			"expected real *jwtAuth for JWT AuthConfig (got %T)", inner2)
		require.NotNil(t, realJWT.issuer,
			"real *jwtAuth must carry a non-nil *jwtissuer.Issuer")

		// HMACKeyForTest returns the same slice header the issuer
		// holds internally; mutations on its underlying array are
		// visible through capturedKey even after i.hmacKey is later
		// set to nil by Close.
		capturedKey = realJWT.issuer.HMACKeyForTest()
		require.NotEmpty(t, capturedKey,
			"HS256 issuer must carry a non-empty hmacKey buffer")
		require.False(t, allZero(capturedKey),
			"hmacKey must be non-zero before Login failure (sanity "+
				"check that the capture happened pre-zeroing)")

		return &spyHMACAuthMethod{
			wrapped:     realJWT,
			loginErr:    forcedLoginErr,
			closeCalled: &spyCloseCalls,
		}, nil
	}

	p, err := NewProvider(cfg, WithAuthMethodFactoryForTest(factory))

	require.Error(t, err,
		"NewProvider must fail when authMethod.Login() fails")
	require.Nil(t, p,
		"NewProvider must return a nil *Provider on initial-login failure")
	assert.ErrorIs(t, err, forcedLoginErr,
		"error chain must wrap the forced Login failure for errors.Is "+
			"assertability (got %q)", err)
	assert.Equal(t, 1, factoryInvokes,
		"authMethodFactory must be invoked exactly once")

	require.NotNil(t, capturedKey,
		"spy factory must have captured the hmacKey slice reference")
	require.NotEmpty(t, capturedKey,
		"captured hmacKey must be non-empty (min HS256 key size = 32 bytes)")

	assert.Equal(t, 1, spyCloseCalls,
		"NewProvider must invoke authMethod.Close() exactly once on "+
			"initial-login failure so the HMAC-zero path runs "+
			"deterministically (Phase 19k / M5 / FR-019)")
	assert.True(t, allZero(capturedKey),
		"HS256 hmacKey buffer MUST be zero-filled after an "+
			"initial-login failure (FR-019 memory hygiene). First "+
			"non-zero byte indicates Close() was skipped or "+
			"zeroBytes never reached the issuer's underlying array. "+
			"captured=%x", capturedKey)
}

// spyHMACAuthMethod wraps a real *jwtAuth so we keep the production
// Close/HMAC-zeroing path intact but force Login to fail.
// spyHMACAuthMethod implements both the AuthMethod interface and
// io.Closer (via Close below), which is the interface NewProvider's
// error path type-asserts on.
type spyHMACAuthMethod struct {
	wrapped     *jwtAuth
	loginErr    error
	closeCalled *int
}

func (s *spyHMACAuthMethod) Login(_ context.Context, _ *api.Client) (*api.Secret, error) {
	return nil, s.loginErr
}

func (s *spyHMACAuthMethod) Name() string { return s.wrapped.Name() }

// Close counts invocations and delegates to the real jwtAuth.Close
// so the production HMAC-zero path runs under test.
func (s *spyHMACAuthMethod) Close() error {
	if s.closeCalled != nil {
		*s.closeCalled++
	}
	return s.wrapped.Close()
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}
