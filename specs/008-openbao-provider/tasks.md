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

- [ ] T038 [P] [US6] Write failing unit tests for OpenBaoProvider.Health() (healthy, sealed, unreachable, invalid token) in pkg/openbao/provider_test.go
- [ ] T039 [P] [US6] Write failing system test: start OpenBao container + broker, query health (healthy), seal OpenBao, query health (degraded), unseal, query health (recovered) in tests/system/us6_openbao_health_test.go

### Implementation for User Story 6

- [ ] T040 [US6] Implement OpenBaoProvider.Health() combining sys/health and auth/token/lookup-self checks in pkg/openbao/provider.go

**Checkpoint**: User Story 6 complete — health endpoint reports combined OpenBao server and token status.

---

## Phase 9: User Story 7 — Graceful Degradation and Auto-Recovery (Priority: P3)

**Goal**: Broker enters degraded state on token expiry/renewal failure (returning 503), and auto-recovers when renewal succeeds

**Independent Test**: Start broker, revoke auth token, verify 503 responses. Simulate renewal success, verify recovery.

### Tests for User Story 7 ⚠️

- [ ] T041 [P] [US7] Write failing unit tests for TokenLifecycleManager (renewal success, renewal failure→degraded, re-auth success→healthy, shutdown) in pkg/openbao/token_lifecycle_test.go
- [ ] T042 [P] [US7] Write failing system test: start OpenBao container + broker with short-TTL token, revoke token, verify 503 responses, re-authenticate, verify recovery in tests/system/us7_openbao_degraded_test.go

### Implementation for User Story 7

- [ ] T043 [US7] Implement TokenLifecycleManager (background goroutine, LifetimeWatcher, degraded state, re-auth, metrics) in pkg/openbao/token_lifecycle.go
- [ ] T044 [US7] Wire TokenLifecycleManager into OpenBaoProvider construction and Close() in pkg/openbao/provider.go
- [ ] T045 [US7] Add degraded-state check at top of OpenBaoProvider.Get() (return ErrProviderUnavailable when degraded) in pkg/openbao/provider.go

**Checkpoint**: User Story 7 complete — broker gracefully degrades and auto-recovers. System test proves full lifecycle.

---

## Phase 10: Polish & Cross-Cutting Concerns

**Purpose**: Deployment overlay, documentation, and final validation

- [ ] T046 [P] Create Kustomize overlay directory deploy/kustomize/secret-broker/openbao/
- [ ] T047 [P] Create kustomization.yaml extending ../../base and ../base in deploy/kustomize/secret-broker/openbao/kustomization.yaml
- [ ] T048 [P] Create OpenBao-specific ConfigMap with provider configuration in deploy/kustomize/secret-broker/openbao/configmap.yaml
- [ ] T049 [P] Create Secret resource placeholders for JWT signing key and TLS certs in deploy/kustomize/secret-broker/openbao/secret.yaml
- [ ] T050 [P] Create egress NetworkPolicy for OpenBao traffic in deploy/kustomize/secret-broker/openbao/networkpolicy.yaml
- [ ] T051 Run `govulncheck ./...` to validate new dependencies have no known vulnerabilities
- [ ] T052 Run `make all` (fmt, lint, test, build) to verify all targets pass
- [ ] T053 Run quickstart.md validation (if quickstart.md exists)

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
| **Total** | **53 tasks** | |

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
