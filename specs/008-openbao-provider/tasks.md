# Tasks: OpenBao Secret Provider

**Input**: Design documents from `/specs/008-openbao-provider/`
**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/

**Tests**: Tests are REQUIRED. Every user story MUST include unit or contract tests written
first and at least one Testcontainers-based system test.

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (e.g., US1, US2, US3)
- Include exact file paths in descriptions

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Add new dependencies, create package directories, and extend shared error/config types

- [X] T001 Add `github.com/openbao/openbao/api/v2` and `github.com/golang-jwt/jwt/v5` dependencies via `go get` and run `go mod tidy`
- [X] T002 [P] Create `pkg/jwtissuer/` package directory structure
- [X] T003 [P] Create `pkg/openbao/` package directory structure
- [X] T004 [P] Add sentinel errors `ErrProviderUnavailable`, `ErrProviderAccessDenied`, `ErrProviderInternal` in pkg/secret/errors.go
- [X] T005 [P] Add OpenBaoConfig, AuthConfig, JWTAuthConfig, AppRoleAuthConfig, TokenAuthConfig, TLSConfig structs in pkg/openbao/config.go
- [X] T006 [P] Add config validation (Validate method) with tests in pkg/openbao/config_test.go
- [X] T007 Add `OpenBao OpenBaoConfig` field to ProviderConfig in cmd/secret-broker/config.go and register viper defaults

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: JWT Issuer and AuthMethod interface — shared infrastructure that all user stories depend on

**⚠️ CRITICAL**: No user story work can begin until this phase is complete

### JWT Issuer

- [X] T008 Write failing unit tests for JWTIssuer construction (RS256, ES256, HS256, invalid key, key zeroing) in pkg/jwtissuer/issuer_test.go
- [X] T009 Write failing unit tests for JWTIssuer.Issue() (claims, TTL, jti uniqueness) in pkg/jwtissuer/issuer_test.go
- [X] T010 Write failing unit tests for JWTIssuer Config validation in pkg/jwtissuer/config_test.go
- [X] T011 Implement Config struct with Validate method in pkg/jwtissuer/config.go
- [X] T012 Implement NewIssuer (PEM parsing, key type validation, key zeroing) and Issue() in pkg/jwtissuer/issuer.go

### AuthMethod Interface

- [X] T013 Write failing unit tests for all three auth method implementations (jwt, approle, token) in pkg/openbao/auth_test.go
- [X] T014 Define AuthMethod interface and implement jwtAuth, appRoleAuth, tokenAuth in pkg/openbao/auth.go
- [X] T015 Implement NewAuthMethod factory function (selects implementation by config) in pkg/openbao/auth.go

**Checkpoint**: JWT Issuer and AuthMethod are implemented and tested — user story implementation can begin

---

## Phase 3: User Story 1 — Retrieve a Secret from OpenBao via the Broker (Priority: P1) 🎯 MVP

**Goal**: The broker retrieves secrets from an OpenBao KV v2/v1 backend through the existing SecretProvider interface

**Independent Test**: Configure the broker with `provider.type: openbao` against a running OpenBao dev server with a seeded KV v2 secret. Request the secret via the broker endpoint. Verify the correct value is returned.

### Tests for User Story 1 ⚠️

> **NOTE: Write these tests FIRST, ensure they FAIL before implementation**

- [X] T016 [P] [US1] Write failing unit tests for path resolution (KV v2, KV v1, prefix, no-prefix, invalid paths) in pkg/openbao/path_resolver_test.go
- [X] T017 [P] [US1] Write failing unit tests for OpenBaoProvider.Get (happy path, not-found, error mapping) in pkg/openbao/provider_test.go
- [X] T018 [P] [US1] Write failing unit tests for OpenBaoProvider.Name() returning "openbao" in pkg/openbao/provider_test.go
- [X] T019 [P] [US1] Write failing system test: start OpenBao dev container, seed KV v2 secret, start broker with static-token auth, retrieve secret through full broker flow, verify value and audit event in tests/system/us1_openbao_read_test.go

### Implementation for User Story 1

- [X] T020 [US1] Implement path resolution logic (mount, prefix, v1/v2 conventions, validation) in pkg/openbao/path_resolver.go
- [X] T021 [US1] Implement OTel instrumentation helpers (metrics, tracing spans) in pkg/openbao/otel.go
- [X] T022 [US1] Implement functional options for provider construction in pkg/openbao/options.go
- [X] T023 [US1] Implement OpenBaoProvider struct with NewProvider constructor, Get(), Name() in pkg/openbao/provider.go
- [X] T024 [US1] Extend broker error mapping with ErrProviderUnavailable→503, ErrProviderAccessDenied→500, ErrProviderInternal→500 in internal/broker/service/broker.go
- [X] T025 [US1] Wire `openbao` case in provider type switch in cmd/secret-broker/main.go (including io.Closer shutdown)
- [X] T026 [US1] Implement Testcontainers helper for OpenBao container (dev mode, seeding, cleanup) in tests/system/openbao_helpers_test.go

**Checkpoint**: User Story 1 complete — broker retrieves secrets from OpenBao KV v2 via static token. All unit and system tests pass.

---

## Phase 4: User Story 2 — JWT-Based Auth Bootstrap (Priority: P1)

**Goal**: The broker authenticates to OpenBao using a locally-signed JWT, enabling production Kubernetes deployments without distributed credentials

**Independent Test**: Configure the broker with JWT auth and a PEM signing key. Configure OpenBao's JWT auth mount with the corresponding public key. Verify the broker authenticates and retrieves secrets.

### Tests for User Story 2 ⚠️

- [X] T027 [P] [US2] Write failing system test: start OpenBao container, configure JWT auth mount with test public key, start broker with matching private key, verify JWT auth + secret retrieval + JWT claims in tests/system/us2_openbao_jwt_test.go

### Implementation for User Story 2

- [X] T028 [US2] Configure OpenBao JWT auth mount inside Testcontainers helper (enable auth/jwt, create role, set public key) in tests/system/openbao_helpers_test.go
- [X] T029 [US2] Generate RSA and ECDSA test key pairs for system tests in tests/system/openbao_helpers_test.go

**Checkpoint**: User Story 2 complete — broker authenticates to OpenBao via locally-signed JWT. System test verifies full flow including JWT claims.

---

## Phase 5: User Story 3 — AppRole Auth for CI/Automation (Priority: P2)

**Goal**: The broker authenticates to OpenBao using AppRole credentials read from files, enabling CI pipelines

**Independent Test**: Configure the broker with AppRole auth, provide role-id and secret-id file paths. Verify the broker reads the files, authenticates, and retrieves secrets.

### Tests for User Story 3 ⚠️

- [X] T030 [P] [US3] Write failing system test: start OpenBao container, enable AppRole auth, create role, write role-id/secret-id to files, verify broker auth + retrieval in tests/system/us3_openbao_approle_test.go

### Implementation for User Story 3

- [X] T031 [US3] Configure OpenBao AppRole auth mount inside Testcontainers helper (enable auth/approle, create role, get credentials) in tests/system/openbao_helpers_test.go

**Checkpoint**: User Story 3 complete — broker authenticates to OpenBao via AppRole. System test verifies file-based credential loading.

---

## Phase 6: User Story 4 — Static Token Auth for Local Development (Priority: P2)

**Goal**: Developers run the broker against `openbao server -dev` with a token file for the simplest possible setup

**Independent Test**: Start OpenBao dev server. Write root token to a file. Configure the broker with static-token auth. Verify secret retrieval works end-to-end.

### Tests for User Story 4 ⚠️

- [X] T032 [P] [US4] Write failing system test: start OpenBao dev container, write root token to file, start broker with token auth, verify end-to-end retrieval in tests/system/us4_openbao_token_test.go

### Implementation for User Story 4

- [X] T033 [US4] Verify static token auth path works with existing tokenAuth implementation and Testcontainers helper (no new production code expected — confirm via system test) in tests/system/us4_openbao_token_test.go

**Checkpoint**: User Story 4 complete — simplest development path confirmed. System test proves token-file auth end-to-end.

---

## Phase 7: User Story 5 — Audit Correlation via SessionContext Headers (Priority: P2)

**Goal**: SessionContext fields propagate as custom X-Agentkeeper-* headers on OpenBao API calls for forensic cross-system correlation

**Independent Test**: Send a request with SessionContext through the broker to OpenBao with audit logging enabled. Verify custom headers appear in the OpenBao audit log.

### Tests for User Story 5 ⚠️

- [X] T034 [P] [US5] Write failing unit tests for per-request client cloning with SessionContext headers (with/without context) in pkg/openbao/provider_test.go
- [X] T035 [P] [US5] Write failing system test: start OpenBao container with file audit enabled, send request with SessionContext, verify X-Agentkeeper-* headers in audit log; send request without SessionContext, verify no headers in tests/system/us5_openbao_audit_test.go

### Implementation for User Story 5

- [X] T036 [US5] Implement per-request client cloning with SessionContext header injection in OpenBaoProvider.Get() in pkg/openbao/provider.go
- [X] T037 [US5] Enable file audit device in Testcontainers helper for audit correlation tests in tests/system/openbao_helpers_test.go

**Checkpoint**: User Story 5 complete — SessionContext headers propagate to OpenBao. Audit log forensic trail verified.

---

## Phase 8: User Story 6 — Health Monitoring (Priority: P3)

**Goal**: Broker health endpoint reports combined OpenBao server health and auth token validity

**Independent Test**: Start broker against healthy OpenBao. Query /health. Seal OpenBao and verify degraded status.

### Tests for User Story 6 ⚠️

- [X] T038 [P] [US6] Write failing unit tests for OpenBaoProvider.Health() (healthy, sealed, unreachable, invalid token) in pkg/openbao/provider_test.go
- [X] T039 [P] [US6] Write failing system test: start OpenBao container + broker, query health (healthy), seal OpenBao, query health (degraded), unseal, query health (recovered) in tests/system/us6_openbao_health_test.go

### Implementation for User Story 6

- [X] T040 [US6] Implement OpenBaoProvider.Health() combining sys/health and auth/token/lookup-self checks in pkg/openbao/provider.go

**Checkpoint**: User Story 6 complete — health endpoint reports combined OpenBao server and token status.

---

## Phase 9: User Story 7 — Graceful Degradation and Auto-Recovery (Priority: P3)

**Goal**: Broker enters degraded state on token expiry/renewal failure (returning 503), and auto-recovers when renewal succeeds

**Independent Test**: Start broker, revoke auth token, verify 503 responses. Simulate renewal success, verify recovery.

### Tests for User Story 7 ⚠️

- [X] T041 [P] [US7] Write failing unit tests for TokenLifecycleManager (renewal success, renewal failure→degraded, re-auth success→healthy, shutdown) in pkg/openbao/token_lifecycle_test.go
- [X] T042 [P] [US7] Write failing system test: start OpenBao container + broker with short-TTL token, revoke token, verify 503 responses, re-authenticate, verify recovery in tests/system/us7_openbao_degraded_test.go

### Implementation for User Story 7

- [X] T043 [US7] Implement TokenLifecycleManager (background goroutine, LifetimeWatcher, degraded state, re-auth, metrics) in pkg/openbao/token_lifecycle.go
- [X] T044 [US7] Wire TokenLifecycleManager into OpenBaoProvider construction and Close() in pkg/openbao/provider.go
- [X] T045 [US7] Add degraded-state check at top of OpenBaoProvider.Get() (return ErrProviderUnavailable when degraded) in pkg/openbao/provider.go

**Checkpoint**: User Story 7 complete — broker gracefully degrades and auto-recovers. System test proves full lifecycle.

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Deployment overlay, documentation, and final validation

- [X] T046 [P] Create Kustomize overlay directory deploy/kustomize/secret-broker/openbao/
- [X] T047 [P] Create kustomization.yaml extending ../../base and ../base in deploy/kustomize/secret-broker/openbao/kustomization.yaml
- [X] T048 [P] Create OpenBao-specific ConfigMap with provider configuration in deploy/kustomize/secret-broker/openbao/configmap.yaml
- [X] T049 [P] Create Secret resource placeholders for JWT signing key and TLS certs in deploy/kustomize/secret-broker/openbao/secret.yaml
- [X] T050 [P] Create egress NetworkPolicy for OpenBao traffic in deploy/kustomize/secret-broker/openbao/networkpolicy.yaml
- [X] T051 Run `govulncheck ./...` to validate new dependencies have no known vulnerabilities
- [X] T052 Run `make all` (fmt, lint, test, build) to verify all targets pass
- [X] T053 Run quickstart.md validation (if quickstart.md exists)

---

## Phase 11: Review Remediation (Four-Reviewer Gate — R2)

**Purpose**: Address every finding (7 Critical, 14 High, 21 Medium, 5 Low)
from the parallel four-reviewer gate ([AGE-300](/AGE/issues/AGE-300),
[AGE-301](/AGE/issues/AGE-301), [AGE-302](/AGE/issues/AGE-302),
[AGE-303](/AGE/issues/AGE-303)). Per CTO policy, no finding may be deferred —
every severity must be resolved in a single remediation pass.

Each task is keyed to its finding ID (C*, H*, M*, L*) for traceability during
the four-reviewer re-run. See `plan.md` **Remediation Addendum (R2)** for the
grouped rationale.

**Scope classification: FIX-LEVEL — same architecture, no new components, no
changed contracts, no new threat surface.** The two-step LLD gate is not
re-triggered.

### Phase 11a: Critical Correctness Fixes ⚠️ BLOCKING

- [X] T054 [US1+US2+US3] [C1 + L1 + Q-L1] Replace `filepath.Join` with `path.Join` for OpenBao API paths in `pkg/openbao/auth.go` (`jwtAuth.Login` line 38, `appRoleAuth.Login` line 71); add unit coverage in `pkg/openbao/auth_test.go` verifying resulting API path strings
- [X] T055 [US5] [C2] Fix `clientForContext` in `pkg/openbao/provider.go` (lines 218-229) to **merge** session headers with existing client headers instead of replacing via `SetHeaders(hdrs)`; add unit test asserting that a non-empty base-client header survives the clone
- [X] T056 [US7] [C3] Fix watcher goroutine join in `pkg/openbao/token_lifecycle.go` (lines 95-97) — after `watcher.Stop()`, wait on the goroutine exit signal (use `sync.WaitGroup` or a done channel) before returning from the manager's stop/close path; add unit test that verifies no leaked goroutines after `Close()` using `goleak` or by observing counts

### Phase 11b: Critical Test Coverage ⚠️ BLOCKING

- [X] T057 [US1+US2+US3+US4] [C4] Add unit tests for `Login()` on all three auth methods in `pkg/openbao/auth_test.go`:
  - `jwtAuth.Login`: happy path with mock OpenBao client, wrong-key failure, missing signing key file, bad mount path
  - `appRoleAuth.Login`: happy path, missing role-id file, missing secret-id file, trimmed credentials
  - `tokenAuth.Login`: happy path with TTL and renewable extraction (int, float64, json.Number, missing), missing token file
- [X] T058 [US7] [C5] Add unit test for the degraded-lifecycle guard in `pkg/openbao/provider_test.go` — construct a `Provider` with a fake lifecycle that returns `IsDegraded() == true`, call `Get()`, and assert `errors.Is(err, secret.ErrProviderUnavailable)` without any network call
- [X] T059 [US1+US2+US3+US4+US6+US7] [C6] Refactor system tests to exercise the broker HTTP boundary. Done: added `withSecretProvider(...)` functional option to `setupBrokerTestEnvWithTTL` and a new `tests/system/us_openbao_broker_boundary_test.go` with six broker-boundary E2E tests — one per user story (US1 token/KVv2, US2 JWT, US3 AppRole, US4 token+path-prefix, US6 /healthz, US7 provider-terminated → 503) — each issuing a raw HTTP request against the broker and asserting on the broker's JSON response/status (SC-006).
  - `tests/system/us1_openbao_read_test.go`: boot the broker via an in-process start or the packaged binary, issue an HTTP GET against `/secrets/{name}`, assert the broker's JSON response
  - Apply the same pattern to `us2_*`, `us3_*`, `us4_*`, `us6_*` (health endpoint), `us7_*` (degraded-state 503 response)
  - Reuse the existing OpenBao Testcontainers helper; add a broker-start helper if none exists
  - Each user story's E2E test MUST produce a broker-level HTTP response assertion (covering SC-006, T019, T027, T030, T032, T035, T039, T042)
- [X] T060 [US5] [C7] Rework `tests/system/us5_openbao_audit_test.go` to verify OpenBao audit log entries:
  - Enable OpenBao file audit device inside the Testcontainers helper (`bao audit enable file file_path=/tmp/bao_audit.log`)
  - Send a request with `SessionContext` through the broker
  - `exec` into the container and read the audit log; assert the JSON log contains the `X-Agentkeeper-*` header fields (request_id, session_id, agent_id)
  - Send a request without `SessionContext` and assert no `X-Agentkeeper-*` fields appear in the corresponding audit entry
  - Satisfies FR-008, SC-005, T035, T037

### Phase 11c: High — Error Handling & Mapping ⚠️ BLOCKING

- [X] T061 [US1] [H1] Fix `pkg/openbao/provider.go:mapError` (lines 234-258) so every 5xx, sealed, and timeout condition maps to `ErrProviderUnavailable` per FR-011; retain 4xx mapping to `ErrProviderAccessDenied`/`ErrProviderInternal` per FR-013; add unit test covering 500, 501, 502, 503, 504, 521, sealed, context-deadline-exceeded
- [X] T062 [US1] [H5] Fix `tokenAuth.Login` in `pkg/openbao/auth.go` (lines 113-121) — when TTL is present but unparseable, return an error instead of silently leaving TTL at 0; add unit coverage in `auth_test.go`
- [X] T063 [US7] [H6] Fix `retryReauth` in `pkg/openbao/token_lifecycle.go` (lines 142-158) — log attempt number + reason-for-retry context instead of `zap.Error(nil)` when the previous call returned `nil, nil-authSecret`; add unit coverage asserting the logged fields
- [X] T064 [US1] [H7] Wrap `cfg.Validate()` error in `pkg/openbao/provider.go:NewProvider` (lines 44-46) with `fmt.Errorf("openbao: %w", err)` to match the error-wrapping convention used elsewhere in `NewProvider`

### Phase 11d: High — Observability & Deployment ⚠️ BLOCKING

- [X] T065 [US1] [H2] Wire OpenBao OTel providers in `cmd/secret-broker/main.go` (lines 110-113) — pass `openbao.WithMeterProvider(otel.GetMeterProvider())` and `openbao.WithTracerProvider(otel.GetTracerProvider())` when constructing the provider so the six meters (`openbao_get_total`, `openbao_get_duration_seconds`, `openbao_auth_total`, `openbao_health_check_total`, `openbao_token_renewal_total`, `openbao_degraded_transitions_total`) and tracing spans emit real telemetry; satisfies FR-016 and Constitution V
- [X] T066 [POLISH] [H3] Complete Kustomize overlay so base Deployment actually mounts the OpenBao secrets — add a Deployment patch (`deployment-patch.yaml`) that:
  - Adds `volumes` entries for `secret-broker-openbao` (JWT signing key, AppRole creds, token) and `secret-broker-openbao-tls` (CA cert)
  - Adds corresponding `volumeMounts` to the broker container at paths the ConfigMap expects (e.g., `/etc/secret-broker/openbao/signing-key.pem`, `/etc/secret-broker/openbao/ca.crt`)
  - Reference the patch from `kustomization.yaml`
  - Satisfies FR-021
- [X] T067 [POLISH] [H4] Repair the three failing system tests so `make test-system` is fully green — diagnose and fix:
  - `TestUS5_NoSessionContext_NoHeaders`
  - `TestUS5_SessionExpiry_SweepNoopWhenNoneExpired`
  - `TestUS7_HealthEndpoint_ProviderBaseDirInaccessible`
  - These may be related to the broker-boundary refactor in T059 — coordinate test fixes; no test may be skipped or deferred per SC-007 and T052

### Phase 11e: High — Security & Code Quality ⚠️ BLOCKING

- [X] T068 [US2] [H8] Move `GenerateRSAKeyPEM` and `GenerateECDSAKeyPEM` out of production `pkg/jwtissuer/issuer.go` — either to `pkg/jwtissuer/issuer_test.go` (with `_test.go` suffix so they do not appear in the public API) or to a separate `pkg/jwtissuer/jwtissuertest/` subpackage; update all test consumers
- [X] T069 [US1] [H9] Zero the HMAC working-key copy in `pkg/jwtissuer/issuer.go` — add a `Close()` method on `Issuer` that zeroes `iss.hmacKey`; call it from `main.go` shutdown; document the lifecycle in the issuer contract; satisfies FR-019
- [X] T070 [US1] [H10] Log a warning in `cmd/secret-broker/main.go` (lines 324-326) when the configured log level is invalid and the process downgrades to Info — include the offending value so operators can catch typos
- [X] T071 [US1] [H11] Use `errors.Join` for shutdown error aggregation in `cmd/secret-broker/main.go` (lines 247-273) so every shutdown-phase error is preserved, not only the last one

### Phase 11f: High — Additional Test Coverage ⚠️ BLOCKING

- [X] T072 [US1] [H12] Add unit tests for `tokenAuth.Login()` TTL/renewable parsing branches in `pkg/openbao/auth_test.go` — cover `float64`, `int`, `json.Number`, missing, and zero-TTL input cases
- [X] T073 [US1] [H13] Add unit test for `Provider.Close()` in `pkg/openbao/provider_test.go` — nil-lifecycle path (no lifecycle configured) and delegation path (lifecycle's `Close()` is called and its error is returned)
- [X] T074 [US1] [H14] Add unit test for path traversal within prefix in `pkg/openbao/path_resolver_test.go` — configure a `prefix` and assert `ResolvePath("../../etc/passwd")`-style inputs are rejected or produce a sanitized path

### Phase 11g: Medium Fixes ⚠️ BLOCKING (per CTO zero-deferral policy)

- [X] T075 [US6] [M1] Make OpenBao provider health timeout configurable in `pkg/openbao/config.go` and plumb it through `pkg/openbao/options.go` so it can be set to fit the broker's `2s` aggregate health budget (default reduced accordingly); update `pkg/openbao/provider.go:Health` to consume it
- [X] T076 [US7] [M2] Replace the fixed 2-second retry interval in `pkg/openbao/token_lifecycle.go:retryReauth` with exponential backoff + jitter (2s → 4s → 8s → ... capped at 60s); add unit coverage with a mocked retry source
- [X] T077 [US3+US4] [M3] [CISO M1 / CWE-316] Add `defer zeroBytes(data)` in `pkg/openbao/auth.go:readTrimmedFile` (lines 181-191) before the `strings.TrimSpace(string(data))` conversion; verify via unit test that the buffer is zeroed after return
- [X] T078 [US1] [M4] [CISO M2 / CWE-316] Add `defer zeroBytes(block.Bytes)` in `pkg/jwtissuer/issuer.go:parsePrivateKey` (lines 122-138) after the `block == nil` check so the PEM DER buffer is zeroed after `x509.Parse*`
- [X] T079 [US1] [ME1] Log OTel meter creation errors in `pkg/openbao/otel.go` (lines 37-49) instead of silently discarding with `_ =`; use zap with operator-readable field names
- [X] T080 [US1] [ME2] Enforce mTLS cert/key consistency in `pkg/openbao/config.go:TLSConfig.Validate()` (lines 52-58) — reject config that sets `ClientCertFile` without `ClientKeyFile` or vice versa; add unit coverage
- [X] T081 [US1] [ME3] Call `span.RecordError(err)` and `span.SetStatus(codes.Error, err.Error())` in `pkg/openbao/provider.go:Get` on error paths so trace backends surface failures; apply the same pattern to `Health` if missing
- [X] T082 [US1] [ME4] Extract `providerName` to a package-level constant in `pkg/openbao/provider.go` and replace the two hardcoded `"openbao"` sites (lines 37, 114)
- [X] T083 [US7] [ME5] Remove the dead error return from `NewTokenLifecycleManager` in `pkg/openbao/token_lifecycle.go` (lines 32-57) — update all callers
- [X] T084 [US1] [ME6] Extract magic numbers to named constants in `pkg/openbao/`: `defaultHealthCheckTimeout`, `defaultReauthTimeout`, `minHMACKeyBytes`, etc.
- [X] T085 [US1] [ME7] Preserve upstream SDK error in `pkg/openbao/provider.go:mapError` (lines 234-258) — wrap with `%w` (not `%v`) so `errors.Is`/`errors.As` can still inspect upstream; ensure clients never receive the wrapped upstream via the transport layer (check `internal/broker/transport/http/` for proper scrubbing)
- [X] T086 [US1] [ME8] Log `identitySource.Close()` errors in `cmd/secret-broker/main.go` (line 190) instead of discarding with `_ =`
- [X] T087 [US1] [ME9 + V5] Apply jwtissuer defaults (`RS256`, `agentkeeper-broker`, `5m`) in `pkg/jwtissuer/config.go:Config.Validate()` so a zero-value config produces the documented defaults at the package layer (rather than only at the Viper layer in `cmd/secret-broker/config.go`); preserve Viper behavior
- [X] T088 [US1+US2+US3+US4] [ME10] Centralize the supported auth-methods list — expose a slice/constant shared between `pkg/openbao/config.go:Validate()` and `pkg/openbao/auth.go:NewAuthMethod()` so additions can never diverge
- [X] T089 [US7] [ME11] Refactor `pkg/openbao/token_lifecycle_test.go` to eliminate wall-clock `time.Sleep` (6s, 30s) — inject a `clock.Clock` fake or use channel-driven synchronization to keep tests sub-100ms and deterministic. Done: introduced `lifetimeWatcher` seam + `newWatcher` factory on `TokenLifecycleManager`; tests drive `RenewCh`/`DoneCh` via `fakeWatcher` and override `initialBackoff`/`maxBackoff` for sub-second assertions.
- [X] T090 [US1] [ME12] Add unit test in `pkg/openbao/provider_test.go` for `Get` when KV returns a non-nil secret with a nil `data` map — assert the expected behavior (likely `ErrSecretNotFound` or `ErrProviderInternal`)

### Phase 11h: Low Advisory Fixes ⚠️ BLOCKING (per CTO zero-deferral policy)

- [X] T091 [US1+US5] [L1] [CISO L1 / CWE-22] Validate `MountPath` for traversal characters in `pkg/openbao/config.go:AuthConfig.validate` — reject values containing `..` or absolute-path prefixes; add unit coverage
- [X] T092 [US5] [L2] Fix the stale comment in `tests/system/openbao_helpers_test.go` (lines 159-163) — update `verifyAuditEvent is a placeholder...` to match the actual `verifySecretMetadata` function name and purpose
- [X] T093 [US1] [L3] Move the `io.Closer` type assertion in `cmd/secret-broker/main.go` (lines 117-121) out of the provider switch case and onto the `provider` variable directly so it works for any provider that implements `io.Closer` (preserves D-2 extensibility)
- [X] T094 [US7] [L4] Add a deterministic unit test for US7 AC-3 (proactive renewal before expiry) in `pkg/openbao/token_lifecycle_test.go` using the fake clock from T089 — or, if determinism remains infeasible, document the gap explicitly in `tasks.md` and a test-file comment with the rationale

### Phase 11i: Additional Verification Observations (cleanup)

- [X] T095 [US6] [V3] Add a system test for US6 AC-3 — health response when the auth token has been revoked/expired — using the Testcontainers helper with `bao token revoke`

### Phase 11j: Final Gate Re-Run ⚠️ BLOCKING

- [X] T096 Run `make fmt` — MUST pass with no diff. Re-verified after T059/T060/T089 — clean.
- [X] T097 Run `make lint` — MUST report 0 issues. Re-verified after T059/T060/T089 — `0 issues.`
- [X] T098 Run `make test-unit` — MUST be fully green. Re-verified after T089 lifecycle seams — all packages PASS.
- [X] T099 Run `make test-system` — MUST be fully green (no skips, no flaky fallbacks); every user story's broker-boundary E2E test passes. Re-verified after T059/T060 — clean pass (make exit 0).
- [X] T100 Run `make vulncheck` — MUST report no new vulnerabilities from existing OpenBao and JWT dependencies. Re-verified — `No vulnerabilities found.`
- [X] T101 Task Owner: re-trigger the parallel four-reviewer gate (Code Reviewer + Codex Code Reviewer + Quality Reviewer + CISO). All four MUST PASS with zero findings at any severity before the Ship phase resumes. Any new finding re-enters the remediation loop. **R2 outcome: FAIL** — 2 Critical (Quality git-hygiene), 7 High (Codex verify + review), 1 Medium (Codex). See Phase 12 for R3 remediation.

### Dependencies & Parallelization (Phase 11)

- **Critical first (11a, 11b)**: Must land before any other phase 11 work so downstream tests (T059, T060) have a correct provider to exercise. T054, T055, T056 can run in parallel (different files).
- **High parallel streams (11c–11f)**: Once 11a–11b land, H* tasks fan out:
  - Stream A (11c — error handling): T061, T062, T063, T064
  - Stream B (11d — observability + deploy): T065, T066, T067
  - Stream C (11e — security + hygiene): T068, T069, T070, T071
  - Stream D (11f — test coverage): T072, T073, T074
- **Medium (11g)**: Can start in parallel with High streams where file-level conflicts permit; T084 (constants) should land before T081 (span error) and T085 (mapError wrap) to keep naming consistent.
- **Low (11h) + extras (11i)**: After Medium; cosmetic and non-blocking in isolation but still mandatory under the zero-deferral policy.
- **Final gate (11j)**: Only after every Phase 11 task is `[X]`.

### Traceability Matrix (finding → task)

| Finding | Task(s) |
|---------|---------|
| C1 | T054 |
| C2 | T055 |
| C3 | T056 |
| C4 | T057 |
| C5 | T058 |
| C6 | T059 |
| C7 | T060 |
| H1 | T061 |
| H2 | T065 |
| H3 | T066 |
| H4 | T067 |
| H5 | T062 |
| H6 | T063 |
| H7 | T064 |
| H8 | T068 |
| H9 | T069 |
| H10 | T070 |
| H11 | T071 |
| H12 | T072 |
| H13 | T073 |
| H14 | T074 |
| M1 (Codex health timeout) | T075 |
| M2 (Quality — retry backoff) | T076 |
| M3 (CISO M1 — readTrimmedFile) | T077 |
| M4 (CISO M2 — PEM block.Bytes) | T078 |
| ME1–ME12 (Code Reviewer M*) | T079–T090 |
| L1 (CISO L1) | T091 |
| L2 (Quality L2) | T092 |
| L3 (V2) | T093 |
| L4 (V4) | T094 |
| L5 (V5) | T087 (bundled with ME9) |
| V3 | T095 |

---

## Phase 12: R3 Review Remediation ⚠️ BLOCKING

**Purpose**: Address the second four-reviewer gate (R2) findings on commit
`4198c88`. R2 result: 2 PASS (Code Reviewer [AGE-306], CISO [AGE-309]), 2 FAIL
(Codex Code Reviewer [AGE-307], Quality Reviewer [AGE-308]).

**Finding scope (per CTO zero-deferral policy):**
- 2 Critical (R2-C1/C2 — Quality git-hygiene)
- 7 High (R2-H1–R2-H7 — Codex verify + review)
- 1 Medium (R2-M1 — Codex degraded-state observability)

**Scope classification:** FIX-LEVEL. No material architecture change, no new
packages/interfaces/contracts, no new threat surface. LLD gate (two-step PO +
board) NOT re-triggered. See `plan.md` Revision History entry R3 and R3
Remediation Addendum (Themes 21–25) for full rationale.

### Phase 12a: Critical — Commit Trailer Hygiene ⚠️ BLOCKING

- [X] T102 [POLISH] [R2-C1 + R2-C2] Restore the missing
  `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer on commits
  `cd15b48` (`docs(org): #ai-powered add reviewer stall policy to task-owner`)
  and `575814a` (`docs(organization): #ai-powered align governance docs with
  four-reviewer gate and CTO-owned approvals`). Use `git filter-branch
  --msg-filter` scoped to the range `<branch-base>..HEAD` that appends the
  trailer to any commit that matches the two hashes AND does not already
  contain the trailer as its final trailer block. Do NOT rewrite commits that
  already carry the trailer. After the filter-branch, verify via
  `git log --format='%H%n%(trailers:key=Co-Authored-By)'
  <branch-base>..HEAD` that every commit carries the trailer, then
  force-push (`git push --force-with-lease origin 008-openbao-provider`).
  **Branch policy preserved:** no branch created/destroyed, only message
  rewriting on the existing speckit-managed branch. Precedent: AGE-272 on
  `007-caller-identity` (commit `f0962ec`).

### Phase 12b: High — Broker-Boundary E2E Completeness ⚠️ BLOCKING

- [X] T103 [US1] [R2-H4a] Extend `tests/system/us_openbao_broker_boundary_test.go`
  (or add a `us1_broker_audit_test.go` sibling) so the US1 broker-boundary
  test asserts a broker-side audit record is emitted per successful secret
  read. Capture the broker's audit sink (file writer configured via
  `internal/audit/` or an in-memory test audit sink wired through the broker
  bootstrap) and assert an audit entry containing the requested secret name,
  the `provider=openbao` metadata, and a `result=success` outcome. Reuse
  the existing broker bootstrap from T059.
- [X] T104 [US2] [R2-H4b] Extend the US2 broker-boundary coverage with
  end-to-end JWT claim verification. Preferred approach: register a
  recording HTTP transport on the broker's outbound OpenBao client in the
  test fixture; capture the `Authorization: Bearer <jwt>` header on the
  JWT-login call; decode the JWT with `github.com/golang-jwt/jwt/v5` and
  assert `iss` == configured issuer, `sub` == configured subject, `jti`
  present and unique across two sequential fetches, `iat` within ±5s of
  test start, `exp` > `iat`. Alternative: expose the in-process issuer's
  test hook from `pkg/jwtissuer/jwtissuertest/` to snapshot the last
  issued JWT.
- [X] T105 [US5] [R2-H1] Add a broker MCP-mode scenario to
  `us_openbao_broker_boundary_test.go` (or a new `us5_broker_mcp_audit_
  test.go` sibling). Start the broker with `--mode mcp`; use the
  project's existing MCP test client (or `mcp-go` directly) to invoke
  `get_secret` with a SessionContext containing `ClientID`, `SessionID`,
  `CorrelationID`; assert the three `X-Agentkeeper-*` headers appear in
  the OpenBao file-audit log enabled in T060. The provider-level test in
  `tests/system/us5_openbao_audit_test.go` remains for finer-grained
  coverage but the spec-level assertion (FR-008, SC-005) must be
  exercised end-to-end at the broker boundary.
- [X] T106 [US6] [R2-H2] Add three scenarios to the US6 broker-boundary
  coverage: (a) happy `/healthz` → 200 + `openbao: healthy`; (b)
  `bao operator seal` → `/healthz` within the health timeout returns 503
  + reason `"server sealed"`; (c) `bao operator unseal` → `/healthz`
  recovers to 200 within the health timeout + one retry window. These
  exercise the aggregate broker health endpoint that the readiness probe
  hits, not `provider.Health()` directly.
- [X] T107 [US7] [R2-H3 + R2-H7] Add a token-revocation + auto-recovery
  scenario to US7 broker-boundary. Start broker with healthy OpenBao;
  capture the broker's current auth token (via `bao auth list` + accessor
  lookup); externally revoke with `bao token revoke-accessor <accessor>`;
  issue `GET /v1/secrets/<name>` through the broker; assert the broker
  returns 503 once the lifecycle watcher detects revocation (allow up to
  2× the reauth backoff max for deterministic detection); after the
  lifecycle successfully re-authenticates via the configured AuthMethod,
  assert a follow-up `GET /v1/secrets/<name>` returns 200 with the
  expected secret data. Use the deterministic `lifetimeWatcher` seam from
  T089 to drive revocation detection without wall-clock sleeps.

### Phase 12c: High — KV Mount Mismatch Error Contract ⚠️ BLOCKING

- [X] T108 [US1] [R2-H5] Refine `pkg/openbao/provider.go:mapError` to
  distinguish KV-mount-not-found from secret-not-found. Add a
  mount-mismatch detector that checks for the OpenBao signature
  `"no handler for route "` (case-insensitive, appearing in the HTTP 404
  body) OR the SDK's KV helper wrapping text
  `"preflight capability check returned 404"`. When matched, return
  `fmt.Errorf("%w: openbao: mount %q does not exist on server", secret.
  ErrProviderUnavailable, p.mountPath)`. Keep the existing 404 → `Err
  NotFound` mapping for all other 404 cases.
- [X] T109 [US1] [R2-H5] Extend `pkg/openbao/provider.go:Health` with a
  `checkKVMount` probe that calls
  `client.Sys().MountConfigWithContext(ctx, p.mountPath)` (or the logical
  equivalent `sys/internal/ui/mounts/<mount>` via `client.Logical().Read
  WithContext`) inside the existing bounded context. On 404 or mount-not-
  found response, return `secret.HealthStatus{Healthy: false, Reason:
  fmt.Sprintf("kv mount %q not found", p.mountPath)}`; on auth error,
  return the existing `"auth token invalid"` reason; on success, continue
  to the existing sealed/token-lookup checks. Emit the
  `openbao_health_check_total` metric with `result="unhealthy"` +
  `reason="kv_mount_missing"` attribute on this path.
- [X] T110 [US1] [R2-H5] Add unit coverage in
  `pkg/openbao/provider_test.go` for the new mapping rule and health
  probe: (a) `mapError` on a 404 whose body contains `"no handler for
  route "` returns `ErrProviderUnavailable` wrapped with the mount-path
  message and does NOT return `ErrNotFound`; (b) `Health()` against a
  fake OpenBao that returns 404 on the mount metadata path returns
  `Healthy: false` with the expected reason; (c) a regular 404 for a
  missing secret key still returns `ErrNotFound` (no regression).
- [X] T111 [US1] [R2-H5] Add a broker-boundary system test to
  `us_openbao_broker_boundary_test.go` that starts the broker with an
  intentionally bad `provider.openbao.kv_mount` (e.g., `missing-mount`),
  issues `GET /healthz`, and asserts the aggregate health JSON reports
  the broker unhealthy with an operator-readable reason naming the
  misconfigured mount. No secret request necessary — mount mismatch must
  surface at the aggregate health endpoint per the R3 contract addition.

### Phase 12d: High — Build Toolchain & Test Harness Reproducibility ⚠️ BLOCKING

- [X] T112 [POLISH] [R2-H6a] Add a `make tools` target to the top-level
  `Makefile` that installs pinned `goimports`, `golangci-lint`, and
  `govulncheck` via `go install`. Use a `.cache/.tools-installed`
  sentinel that captures the pinned versions; rerun only when pins change.
  Make `fmt`, `lint`, and `vulncheck` depend on the sentinel (or emit
  `error: run 'make tools' first` if missing). Document the target in
  `specs/008-openbao-provider/quickstart.md` and in the top-level
  `README.md`.
- [X] T113 [POLISH] [R2-H6b] Harden Postgres Testcontainers bring-up in
  `tests/system/broker_helpers_test.go`. (i) Ensure every Postgres
  container uses
  `wait.ForListeningPort("5432/tcp").WithStartupTimeout(90 * time.
  Second)`; (ii) add a package-level `sync.Mutex` serializing the FIRST
  Postgres bring-up per test run so Docker has completed the image pull
  before parallel test packages race for ports (subsequent containers
  proceed unsynchronized); (iii) wrap the `container.MappedPort(ctx,
  "5432/tcp")` call in a single retry with 250 ms back-off on the
  `"port \"5432/tcp\" not found"` error substring. No changes to
  production containers or `deploy/` manifests.
- [X] T114 [POLISH] [R2-H6c] Harden OpenBao Testcontainers bring-up in
  `tests/system/openbao_helpers_test.go` using `wait.ForLog("OpenBao
  server started")` (verify actual log line) combined with
  `wait.ForListeningPort("8200/tcp")` and
  `WithStartupTimeout(120 * time.Second)`. Add one retry on the
  `"container did not become ready"` error class before failing the
  test. Ensures US4 no longer flakes with container-startup timeout.
- [X] T115 [POLISH] [R2-H6] CI reproducibility verification: after T112–
  T114 land, run `make test-system` TWICE in sequence locally and confirm
  both runs complete green with no flake. Document the verification
  result in the Phase 12 Traceability Matrix below (e.g., "T115: dual
  test-system run verified 2026-04-17 on darwin/arm64"). No workflow-
  config change needed; the gate is the existing
  `make fmt && make lint && make test-unit && make test-system &&
  make vulncheck` chain, now with `make tools` as a documented
  prerequisite.

### Phase 12e: Medium — Degraded-State Observability ⚠️ BLOCKING

- [X] T116 [US7] [R2-M1] Move the `lifecycle.IsDegraded()` short-circuit
  in `pkg/openbao/provider.go:Get` (currently lines 145-148) inside the
  OTel span scope. New order inside `Get`:
  1. `start := time.Now()`
  2. `ctx, span := p.otel.startSpan(ctx, "openbao.get", ...)`;
     `defer span.End()`
  3. If `p.lifecycle != nil && p.lifecycle.IsDegraded()`:
     - `span.SetAttributes(attribute.Bool("openbao.degraded", true))`
     - `err := fmt.Errorf("%w: token lifecycle degraded", secret.Err
       ProviderUnavailable)`
     - `span.RecordError(err)`
     - `span.SetStatus(codes.Error, "token lifecycle degraded")`
     - `p.otel.getDuration.Record(ctx, time.Since(start).Seconds())`
     - `p.otel.getTotal.Add(ctx, 1, metric.WithAttributes(resultAttr(
       "degraded")))`
     - `return secret.SecretValue{}, err`
  4. Otherwise proceed to the existing happy/error path.
  Also add an extra `result` label value `"degraded"` (sibling of
  `success`, `not_found`, `error`) in the `p.otel.getTotal` emission
  accounting so dashboards can surface the primary failure-mode
  separately.
- [X] T117 [US7] [R2-M1] Extend `pkg/openbao/provider_test.go` with a
  unit test that (a) configures a fake lifecycle returning
  `IsDegraded() == true`, (b) calls `Get(ctx, "anything")`, (c) asserts
  the error is `ErrProviderUnavailable`, (d) asserts the OTel span
  finished with status `Error` and attribute `openbao.degraded=true`
  (using the in-process test tracer already used in other tests), and
  (e) asserts the `openbao_get_total` counter incremented with
  `result="degraded"`.

### Phase 12f: Final Gate Re-Run ⚠️ BLOCKING

- [X] T118 Run `make tools` to ensure the reviewer runtime bootstrap is
  reproducible. MUST succeed; sentinel present.
- [X] T119 Run `make fmt` — MUST pass with no diff.
- [X] T120 Run `make lint` — MUST report 0 issues.
- [X] T121 Run `make test-unit` — MUST be fully green.
- [X] T122 Run `make test-system` TWICE in sequence — both invocations
  MUST be fully green (SC-007 + Codex H6 reproducibility). Record the
  two invocations in the commit message or Phase 12 trace matrix.
- [X] T123 Run `make vulncheck` — MUST report no new vulnerabilities.
- [X] T124 Verify every commit from branch base to `HEAD` carries both
  the `#ai-powered` tag in the subject AND the
  `Co-Authored-By: Paperclip <noreply@paperclip.ing>` trailer (automated
  check via `git log --format='%H %s' <base>..HEAD | rg -v
  '#ai-powered'` → empty; and `git log --format='%H %(trailers:
  key=Co-Authored-By)' <base>..HEAD | rg -v Paperclip` → empty).
- [ ] T125 Task Owner: re-trigger the parallel four-reviewer gate R3
  (Code Reviewer + Codex Code Reviewer + Quality Reviewer + CISO). All
  four MUST PASS with zero findings at any severity before the Ship
  phase resumes. Any new finding at any severity re-enters the
  remediation loop (R4) per CTO zero-deferral policy.

### Dependencies & Parallelization (Phase 12)

- **12a (T102)** is independent of every other Phase 12 task because it
  only rewrites commit messages. It may land first or last as convenient
  but MUST land before T124 (commit-trailer verification in the final
  gate). Running it LAST is recommended so any additional R3 commits are
  swept in the same filter-branch pass. If run first, any new commit
  added during Phase 12 MUST itself carry the trailer.
- **12b–12e** are independent streams that can parallelize across
  engineers:
  - **Stream A (12b — broker-boundary tests)**: T103–T107 may run in
    parallel; they touch different test files or distinct
    `us_openbao_broker_boundary_test.go` test functions.
  - **Stream B (12c — kv_mount contract)**: T108 (mapError) must land
    before T109 (Health); T110 (unit tests) depends on T108+T109; T111
    (system test) depends on T108+T109+T114 (OpenBao harness).
  - **Stream C (12d — toolchain + harness)**: T112 can run in parallel
    with T113/T114; T115 depends on all three.
  - **Stream D (12e — degraded observability)**: T116 before T117.
- **Final gate (12f)** only after every Phase 12 task is `[X]`. T118
  must run first so `fmt`/`lint`/`vulncheck` succeed. T122 explicitly
  runs twice.

### Traceability Matrix (Phase 12 finding → task)

| Finding | Origin | Task(s) |
|---------|--------|---------|
| R2-C1 | Quality | T102 |
| R2-C2 | Quality | T102 |
| R2-H1 (US5 broker MCP + audit log) | Codex verify | T105 |
| R2-H2 (US6 sealed/revoked/recovered via broker) | Codex verify | T106 |
| R2-H3 (US7 broker 503 + auto-recovery) | Codex verify | T107 |
| R2-H4a (US1 broker audit emission) | Codex verify | T103 |
| R2-H4b (US2 JWT E2E claims) | Codex verify | T104 |
| R2-H5 (kv_mount error contract) | Codex review | T108, T109, T110, T111 |
| R2-H6 (toolchain + test-system flake) | Codex review | T112, T113, T114, T115 |
| R2-H7 (US7 token-revocation review cross-ref) | Codex review | T107 (same scenario as R2-H3) |
| R2-M1 (degraded-state observability) | Codex review | T116, T117 |

### Phase 12 Execution Notes (R3)

- **T115: dual test-system run verified 2026-04-17 on darwin/arm64** —
  both invocations of `make test-system` completed fully green
  (`tests/system` package at ~503s per run). No flakes observed after
  hardening Postgres (T113) + OpenBao (T114) Testcontainers bring-up and
  pinning dev tools via `make tools` (T112). First run: 02:15:16 →
  02:23:39 IDT. Second run: 02:23:46 → 02:32:10 IDT.
- **T118–T123 final gate outcomes (R3)**:
  `make tools` (sentinel present) ✓; `make fmt` no diff ✓;
  `make lint` 0 issues ✓; `make test-unit` fully green ✓;
  `make test-system` fully green on both runs (see T115) ✓;
  `make vulncheck` no callable vulnerabilities ✓.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — can start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 — BLOCKS all user stories
- **User Story 1 (Phase 3)**: Depends on Phase 2 — provides core provider + error mapping
- **User Story 2 (Phase 4)**: Depends on Phase 3 (needs working provider + Testcontainers helper)
- **User Story 3 (Phase 5)**: Depends on Phase 3 (needs working provider + Testcontainers helper)
- **User Story 4 (Phase 6)**: Depends on Phase 3 (needs working provider + Testcontainers helper)
- **User Story 5 (Phase 7)**: Depends on Phase 3 (needs working provider for client cloning)
- **User Story 6 (Phase 8)**: Depends on Phase 3 (needs working provider for Health())
- **User Story 7 (Phase 9)**: Depends on Phase 3 (needs working provider for lifecycle integration)
- **Polish (Phase 10)**: Depends on all user stories being complete

### User Story Dependencies

- **US1 (P1)**: Foundation → immediately. MUST be done first — creates the provider, helpers, error mapping
- **US2 (P1)**: After US1 — extends Testcontainers helper with JWT auth mount
- **US3 (P2)**: After US1 — extends Testcontainers helper with AppRole auth mount. Can parallel with US2
- **US4 (P2)**: After US1 — validation only, no new production code expected. Can parallel with US2/US3
- **US5 (P2)**: After US1 — adds client cloning to provider.Get(). Can parallel with US2/US3/US4
- **US6 (P3)**: After US1 — implements Health(). Can parallel with US2–US5
- **US7 (P3)**: After US1 — adds TokenLifecycleManager. Can parallel with US2–US6

### Within Each User Story

- Tests MUST be written and FAIL before implementation
- Unit tests before system tests
- Core logic before integration wiring
- Story complete before checkpoint validation

### Parallel Opportunities

- **Phase 1**: T002, T003, T004, T005, T006, T007 can all run in parallel after T001
- **Phase 2**: T008, T009, T010 (JWT tests) can parallel with T013 (auth tests); then T011, T012 before T014, T015
- **Phase 3**: T016, T017, T018, T019 (all tests) can run in parallel; then T020–T026 sequentially
- **Phases 4–9**: After US1 is complete, US2–US7 can proceed in parallel (separate test files, separate provider methods)
- **Phase 10**: T046–T050 (all Kustomize files) can run in parallel

---

## Parallel Example: User Stories 2–7 After US1

```bash
# After Phase 3 (US1) is complete, these can run in parallel:
# Stream A: US2 (JWT auth system test + helper extension)
# Stream B: US3 (AppRole auth system test + helper extension)  
# Stream C: US5 (SessionContext headers — unit + system tests + provider change)
# Stream D: US6 (Health monitoring — unit + system tests + Health())
# Stream E: US7 (Token lifecycle — unit + system tests + lifecycle manager)
# US4 is a thin verification story, can attach to any stream
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (dependencies, package dirs, errors, config)
2. Complete Phase 2: Foundational (JWT issuer, auth methods)
3. Complete Phase 3: User Story 1 (provider, path resolution, broker wiring, system test)
4. **STOP and VALIDATE**: Test User Story 1 independently — broker retrieves secrets from OpenBao

### Incremental Delivery

1. Setup + Foundational → Foundation ready
2. Add US1 → Test → **MVP: broker reads from OpenBao**
3. Add US2 → Test → JWT auth bootstrap for production
4. Add US3 + US4 → Test → All auth methods covered
5. Add US5 → Test → Audit correlation for security
6. Add US6 + US7 → Test → Health monitoring + resilience
7. Polish → Kustomize overlay + final validation

### Task Summary

| Phase | Tasks | Parallel |
|-------|-------|----------|
| 1. Setup | T001–T007 (7) | 6 parallel after T001 |
| 2. Foundational | T008–T015 (8) | Test groups parallel |
| 3. US1 — Read | T016–T026 (11) | 4 test tasks parallel |
| 4. US2 — JWT Auth | T027–T029 (3) | — |
| 5. US3 — AppRole | T030–T031 (2) | — |
| 6. US4 — Token Auth | T032–T033 (2) | — |
| 7. US5 — Audit Headers | T034–T037 (4) | 2 test tasks parallel |
| 8. US6 — Health | T038–T040 (3) | 2 test tasks parallel |
| 9. US7 — Degradation | T041–T045 (5) | 2 test tasks parallel |
| 10. Polish | T046–T053 (8) | 5 Kustomize parallel |
| 11a. Critical — Correctness | T054–T056 (3) | All parallel |
| 11b. Critical — Test Coverage | T057–T060 (4) | T057+T058 parallel; T059 and T060 touch many files |
| 11c. High — Error Handling | T061–T064 (4) | T062–T064 parallel after T061 |
| 11d. High — Observability & Deploy | T065–T067 (3) | T065+T066 parallel |
| 11e. High — Security & Quality | T068–T071 (4) | All parallel |
| 11f. High — Additional Tests | T072–T074 (3) | All parallel |
| 11g. Medium Fixes | T075–T090 (16) | File-scoped parallelization |
| 11h. Low Advisory | T091–T094 (4) | All parallel |
| 11i. Verification Obs | T095 (1) | — |
| 11j. Final Gate Re-Run | T096–T101 (6) | Sequential |
| 12a. Critical — Commit Trailers | T102 (1) | — |
| 12b. High — Broker-Boundary E2E | T103–T107 (5) | Stream A parallel |
| 12c. High — KV Mount Contract | T108–T111 (4) | T108→T109→T110/T111 |
| 12d. High — Toolchain + Harness | T112–T115 (4) | T112∥T113∥T114 → T115 |
| 12e. Medium — Degraded Obs | T116–T117 (2) | T116 → T117 |
| 12f. Final Gate Re-Run (R3) | T118–T125 (8) | Sequential |
| **Initial (R1)** | **53 tasks** | |
| **Remediation (R2)** | **48 tasks (T054–T101)** | |
| **Remediation (R3)** | **24 tasks (T102–T125)** | |
| **Total** | **125 tasks** | |

---

## Notes

- [P] tasks = different files, no dependencies
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable
- Verify tests fail before implementing
- System tests use `tests/system/` directory with `//go:build system` tag
- System tests use `quay.io/openbao/openbao:latest` via Testcontainers GenericContainer
- Commit after each task or logical group
- Stop at any checkpoint to validate story independently
