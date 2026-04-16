# Implementation Plan: OpenBao Secret Provider

**Branch**: `008-openbao-provider` | **Date**: 2026-04-16 | **Spec**: `specs/008-openbao-provider/spec.md`
**Input**: Feature specification from `/specs/008-openbao-provider/spec.md`

**Note**: This template is filled in by the `/speckit.plan` command. See `.specify/templates/plan-template.md` for the execution workflow.

## Summary

Implement an OpenBao-backed `SecretProvider` that plugs into the existing broker
via the `SecretProvider` interface. The provider supports three auth methods
(JWT/OIDC, AppRole, static token), includes an in-process JWT issuer for
production Kubernetes deployments, manages token lifecycle with automatic renewal
and degraded-state recovery, forwards `SessionContext` headers for audit
correlation, and provides a Kustomize deployment overlay. The implementation adds
two new packages (`pkg/openbao/`, `pkg/jwtissuer/`), extends the broker's error
mapping and configuration, and includes comprehensive unit and system tests using
Testcontainers with the OpenBao Docker image.

## Technical Context

**Language/Version**: Go 1.26+ (per go.mod)
**Primary Dependencies**: existing (chi, viper, zap, OTel SDK, testify, Testcontainers-go, google/uuid) + new: `github.com/openbao/openbao/api/v2`, `github.com/golang-jwt/jwt/v5`
**Storage**: OpenBao KV v2/v1 (external, network-accessed)
**Testing**: Go testing, testify, Testcontainers (`quay.io/openbao/openbao:latest`)
**Target Platform**: Linux containers on Kubernetes (also runs locally on macOS/Linux)
**Project Type**: Go microservice (secret-broker extension)
**Performance Goals**: Sub-100ms secret retrieval for local/in-cluster OpenBao (per SC-001)
**Constraints**: All auth credentials from files (FR-005), goroutine-safe (FR-014), zero key bytes in memory after loading (FR-019)
**Scale/Scope**: Single provider implementation, 7 user stories, 22 functional requirements

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

- **Explicit layer boundaries (Principle III)**: ✅ PASS. The OpenBao provider
  lives in `pkg/openbao/` (infrastructure layer), implements the `SecretProvider`
  interface (domain contract in `pkg/secret/`), and is wired into the broker via
  `cmd/secret-broker/main.go` (application layer). The JWT issuer is a standalone
  `pkg/jwtissuer/` package with no broker dependencies. No business rules are
  embedded in the OpenBao SDK adapter.

- **Simple design (Principle II)**: ✅ PASS. The design reuses the existing
  `SecretProvider` interface without modification. New abstractions are limited
  to meaningful seams: `AuthMethod` (3 implementations selected by config),
  `TokenLifecycleManager` (wraps SDK's `LifetimeWatcher`), and `JWTIssuer`
  (encapsulates crypto operations). No speculative abstractions are introduced.

- **Interface seams (Principle IV)**: ✅ PASS. The `AuthMethod` interface enables
  testing each auth strategy in isolation and allows the provider to be
  constructed with any auth method. The `SecretProvider` interface is reused
  unchanged. `io.Closer` is implemented on the concrete type (not added to the
  interface) to avoid breaking changes.

- **Security and observability (Principle V)**: ✅ PASS. PEM key bytes zeroed
  after parsing (FR-019). All credentials from files (FR-005). SessionContext
  headers for audit correlation (FR-008). Structured logs, metrics, and traces
  for auth, renewal, retrieval, and health (FR-016). All errors handled
  explicitly with sentinel error mapping (FR-011, FR-015). Provider access-denied
  errors never exposed to clients (FR-013).

- **TDD execution order (Principle I)**: ✅ PASS. Each component has unit tests
  written before implementation. Each user story has at least one Testcontainers
  system test. Test order follows dependency graph: JWT issuer → auth methods →
  token lifecycle → provider → broker integration → system tests.

- **Toolchain (Constitution standards)**: ✅ PASS. Uses cobra, viper, zap,
  OpenTelemetry, testing+testify, golangci-lint, gofmt, goimports. All required
  make targets preserved (build, test, test-unit, test-system, lint, fmt,
  vulncheck, all).

## Project Structure

### Documentation (this feature)

```text
specs/008-openbao-provider/
├── plan.md              # This file
├── research.md          # Phase 0: research findings
├── data-model.md        # Phase 1: entity definitions
├── quickstart.md        # Phase 1: development quickstart
├── contracts/           # Phase 1: interface contracts
│   ├── provider-interface.md
│   ├── auth-method.md
│   ├── jwt-issuer.md
│   └── broker-config.md
└── tasks.md             # Phase 2 output (created by /speckit.tasks)
```

### Source Code (repository root)

```text
pkg/jwtissuer/
├── issuer.go                  # JWT signing with RS256/ES256/HS256
├── issuer_test.go             # Unit tests for issuer
├── config.go                  # Issuer configuration struct
└── config_test.go             # Config validation tests

pkg/openbao/
├── provider.go                # OpenBaoProvider implementing SecretProvider
├── provider_test.go           # Unit tests for provider
├── auth.go                    # AuthMethod interface + 3 implementations
├── auth_test.go               # Unit tests for auth methods
├── token_lifecycle.go         # Token renewal + degraded-state manager
├── token_lifecycle_test.go    # Unit tests for lifecycle manager
├── config.go                  # OpenBaoConfig, AuthConfig, TLSConfig structs
├── config_test.go             # Config validation tests
├── otel.go                    # OpenBao-specific OTel instrumentation
├── options.go                 # Functional options for provider construction
└── path_resolver.go           # Logical name → OpenBao path resolution

pkg/secret/
└── errors.go                  # MODIFIED: +3 new sentinel errors

internal/broker/service/
└── broker.go                  # MODIFIED: extended error mapping for new errors

cmd/secret-broker/
├── config.go                  # MODIFIED: +OpenBaoConfig in ProviderConfig + defaults
└── main.go                    # MODIFIED: +openbao provider construction + io.Closer shutdown

test/system/
└── openbao_provider_test.go   # Testcontainers system tests (all 7 user stories)

deploy/kustomize/secret-broker/openbao/
├── kustomization.yaml         # Overlay extending base
├── configmap.yaml             # OpenBao-specific config
├── secret.yaml                # JWT signing key, TLS certs (placeholder)
└── networkpolicy.yaml         # OpenBao egress policy
```

**Structure Decision**: Two new packages under `pkg/` following the existing
convention. `pkg/openbao/` isolates the `openbao/api/v2` dependency from the
rest of the codebase. `pkg/jwtissuer/` is a standalone utility usable by other
services. Existing files are modified in place (errors, broker service, config,
main). System tests co-locate with existing tests in `test/system/`.

## Complexity Tracking

> No Constitution Check violations to justify.

| Decision | Justification |
|----------|---------------|
| Separate `pkg/jwtissuer/` package | JWT signing is reusable beyond OpenBao auth; decouples crypto from provider logic. Simpler alternative (inline in auth.go) rejected because the issuer has its own test surface and configuration. |
| `AuthMethod` interface with 3 implementations | Config-selected strategy pattern matches spec requirement for 3 auth methods. Simpler alternative (switch in Login) rejected because each method has distinct credential handling, error paths, and test needs. |
| `TokenLifecycleManager` wrapper | Adds degraded-state tracking, metrics, and re-authentication on top of SDK's `LifetimeWatcher`. Simpler alternative (use LifetimeWatcher directly) rejected because the SDK does not handle re-auth or degraded-state signaling. |

## Key Architectural Decisions

### D-1: Package Placement

The OpenBao provider lives in `pkg/openbao/` rather than `pkg/secret/` to
prevent `openbao/api/v2` from becoming a transitive dependency of every package
that imports `pkg/secret/`. This follows the existing pattern where the file
provider is in `pkg/secret/` because it has no external dependencies.

### D-2: io.Closer Without Interface Change

The `OpenBaoProvider` concrete type implements `io.Closer` for token lifecycle
cleanup. The `SecretProvider` interface is NOT modified. The broker's `main.go`
uses a type assertion at shutdown:

```go
if closer, ok := provider.(io.Closer); ok {
    _ = closer.Close()
}
```

This avoids a breaking change to the interface while ensuring graceful shutdown.

### D-3: JWT Library Choice

Use `github.com/golang-jwt/jwt/v5` for JWT construction rather than building
JWTs by hand. This is the de facto standard Go JWT library, handles header
encoding, claim serialization, and signature computation correctly, and supports
all three required algorithms (RS256, ES256, HS256).

### D-4: Per-Request Client Cloning for SessionContext

When `SessionContext` is present in the request context, the provider creates a
shallow clone of the `api.Client` with the three `X-Agentkeeper-*` headers set.
When absent, the base client is used directly. This ensures:
- No race conditions from concurrent goroutines modifying shared client headers
- Zero overhead for non-MCP requests
- Clean separation between session-scoped and global client state

### D-5: OpenBao Docker Image for System Tests

System tests use `quay.io/openbao/openbao:latest` with `testcontainers.GenericContainer`.
No dedicated Testcontainers module exists for OpenBao. The container starts in dev mode
for most tests; seal/unseal tests use the CLI inside the container.

### D-6: Error Mapping Strategy

New sentinel errors in `pkg/secret/errors.go` maintain the existing pattern of
provider-agnostic errors. The broker's error mapping in `internal/broker/service/broker.go`
is extended with three new `errors.Is()` checks before the existing catch-all.
Order matters: `ErrProviderUnavailable` → 503, `ErrProviderAccessDenied` → 500,
`ErrProviderInternal` → 500, then existing catch-all → 500.

### D-7: Configuration Convention

OpenBao config nests under `provider.openbao` in the YAML. When
`provider.type: "openbao"`, the broker reads `provider.openbao.*` fields. When
`provider.type: "file"`, the `openbao` sub-struct is ignored. This follows
viper's hierarchical config model and supports env overrides via
`AGENTKEEPER_PROVIDER_OPENBAO_*` prefix.

### D-8: Kustomize Overlay

The OpenBao overlay extends `../../base` (shared deployment base) and
`../base` (broker base). It replaces the ConfigMap with OpenBao-specific
provider configuration, adds a Secret resource for JWT signing keys and TLS
certificates, and adds an egress NetworkPolicy allowing traffic to the OpenBao
service.

### D-9: Token Lifecycle Manager Design

The `TokenLifecycleManager` runs a single background goroutine that:
1. Creates an `api.LifetimeWatcher` for the current token
2. Listens on the watcher's `DoneCh()` and `RenewCh()` channels
3. On successful renewal: logs + emits metric
4. On renewal failure: attempts re-auth via `AuthMethod.Login()`
5. On re-auth success: sets new token, creates new watcher, transitions to healthy
6. On re-auth failure: sets `degraded` flag (atomic.Bool), logs critical error
7. On context cancellation: stops the watcher gracefully

The `degraded` flag is checked at the top of every `Get()` call. When true,
`Get()` returns `ErrProviderUnavailable` immediately without contacting OpenBao.

## Post-Design Constitution Re-Check

- **Layer boundaries**: ✅ `pkg/openbao/` (infra) → `pkg/secret/` (domain) → `internal/broker/` (app) → `cmd/` (entry). No layer violations.
- **Simple design**: ✅ Three new types (`AuthMethod`, `TokenLifecycleManager`, `JWTIssuer`) each serve a concrete, tested purpose. No YAGNI violations.
- **Interface seams**: ✅ `AuthMethod` enables isolated testing. `SecretProvider` unchanged. `io.Closer` on concrete type only.
- **Security**: ✅ Key zeroing, file-only credentials, audit headers, explicit error mapping, no credential leakage to clients.
- **TDD**: ✅ Test order follows dependency graph. Every user story has a system test. Unit tests precede implementation.
- **Toolchain**: ✅ All make targets pass. `govulncheck` validates new dependency.
