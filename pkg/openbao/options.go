package openbao

import (
	"net/http"
	"time"

	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// Option configures an OpenBaoProvider.
type Option func(*providerOptions)

type providerOptions struct {
	logger               *zap.Logger
	meterProvider        metric.MeterProvider
	tracerProvider       trace.TracerProvider
	httpClient           *http.Client
	reauthInitialBackoff time.Duration
	reauthMaxBackoff     time.Duration
	// authMethodFactory is the constructor NewProvider invokes to build
	// the AuthMethod. Defaulted to the production NewAuthMethod; the only
	// way to override it is via the `test_internal`-tag-guarded
	// WithAuthMethodFactoryForTest (pkg/openbao/provider_testinject.go)
	// which never compiles into production builds. Phase 19k / M5 /
	// FR-019 uses this seam to force a Login() failure deterministically
	// and observe HMAC-key zeroing without touching lifecycle code.
	authMethodFactory func(AuthConfig) (AuthMethod, error)
}

// WithLogger injects a structured logger. If omitted, a no-op logger is used.
func WithLogger(logger *zap.Logger) Option {
	return func(o *providerOptions) {
		o.logger = logger
	}
}

// WithMeterProvider injects an OTel meter provider. If omitted, no-op.
func WithMeterProvider(mp metric.MeterProvider) Option {
	return func(o *providerOptions) {
		o.meterProvider = mp
	}
}

// WithTracerProvider injects an OTel tracer provider. If omitted, no-op.
func WithTracerProvider(tp trace.TracerProvider) Option {
	return func(o *providerOptions) {
		o.tracerProvider = tp
	}
}

// WithHTTPClient injects a custom *http.Client used as the underlying
// transport for the OpenBao API client. Production callers should leave
// this unset so the SDK's default pooled/cleanhttp transport is used; it
// exists so tests can install a recording RoundTripper to capture outbound
// login payloads (JWT bodies, AppRole credentials) for E2E claim
// verification without parsing the resulting OpenBao-issued token.
func WithHTTPClient(client *http.Client) Option {
	return func(o *providerOptions) {
		o.httpClient = client
	}
}

// WithReauthBackoff overrides the exponential backoff bounds the token
// lifecycle manager uses when retrying authentication after a token
// renewal failure or revocation. Production callers should leave this
// unset so the package defaults (2s → 60s) are used; it exists so
// system tests (e.g. T107 token-revocation + auto-recovery) can shrink
// the window to a sub-second range and observe the degraded/recovered
// transitions deterministically without multi-minute wall-clock waits.
//
// Values <= 0 are treated as "use the package default". maxBackoff is
// clamped to initial by the lifecycle manager if maxBackoff < initial.
func WithReauthBackoff(initial, maxBackoff time.Duration) Option {
	return func(o *providerOptions) {
		o.reauthInitialBackoff = initial
		o.reauthMaxBackoff = maxBackoff
	}
}
