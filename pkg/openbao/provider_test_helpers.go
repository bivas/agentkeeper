//go:build system

package openbao

import (
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"
)

// NewProviderForSystemTest constructs a Provider around a pre-built
// *api.Client without performing Login or wiring a TokenLifecycleManager.
// It is compiled only under the `system` build tag so production binaries
// never include this test backdoor.
//
// The canonical use-case is exercising HealthWithContext against OpenBao
// states where the normal NewProvider Login bootstrap cannot succeed —
// notably the FR-060 "server uninitialized" scenario, where no auth
// method can mint a token because /sys/init has never run. Because
// /v1/sys/health is unauthenticated, a minimal Provider shell with only
// a client, a logger, and an OTel instrumentation is sufficient for
// HealthWithContext to emit a correctly-classified Reason.
//
// Callers that need a fully-featured Provider (Get, token lifecycle,
// KV-mount probing under configured auth) MUST go through NewProvider.
func NewProviderForSystemTest(
	client *api.Client,
	kvVersion int,
	mount, pathPrefix string,
	logger *zap.Logger,
) *Provider {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Provider{
		client:     client,
		kvVersion:  kvVersion,
		mountPath:  mount,
		pathPrefix: pathPrefix,
		logger:     logger,
		otel:       newOTelInstrumentation(nil, nil),
	}
}
