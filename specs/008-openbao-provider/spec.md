# Feature Specification: OpenBao Secret Provider

**Feature Branch**: `008-openbao-provider`
**Created**: 2026-04-16
**Status**: Draft
**Input**: OpenBao secret provider adapter with JWT/OIDC auth, AppRole auth, static token auth, in-process JWT issuer, SessionContext audit correlation, token lifecycle management, TLS/mTLS support, and Testcontainers system tests.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Retrieve a Secret from OpenBao via the Broker (Priority: P1)

A platform operator deploys the broker with `provider.type: openbao` pointing at an OpenBao KV v2 backend. The broker authenticates to OpenBao, resolves the logical secret name to a KV path, retrieves the secret value, and returns it through the existing broker API. Clients are unaware that the backend changed from the file-based provider — the `SecretProvider` interface is the same.

**Why this priority**: This is the core value of the feature — plugging OpenBao into the existing provider contract so the broker can serve secrets from a centralized, HA-capable store. Every other capability (auth methods, health, degradation) is meaningless without a working read path.

**Independent Test**: Configure the broker with `provider.type: openbao` against a running OpenBao dev server with a seeded KV v2 secret. Request the secret via the broker endpoint. Verify the correct value is returned.

**System Test Requirement**: Start an OpenBao container (dev mode) with Testcontainers. Seed a KV v2 secret at a known path. Start the broker configured to use the OpenBao provider with static-token auth. Request the secret through the broker's full flow (session validation → authorization → provider retrieval → audit). Verify the correct secret value is returned and an audit event is emitted.

**Acceptance Scenarios**:

1. **Given** the broker is configured with `provider.type: openbao` and a valid OpenBao connection, **When** a client requests a secret by logical name, **Then** the provider resolves the name to a KV v2 path, retrieves the value, and returns it through the standard broker response.
2. **Given** the broker is configured with `provider.type: openbao`, **When** the provider is asked for its identifier, **Then** it returns `"openbao"`.
3. **Given** the broker is configured with KV v1 instead of v2, **When** a client requests a secret by logical name, **Then** the provider resolves the name using v1 path conventions and retrieves the value successfully.

---

### User Story 2 - JWT-Based Auth Bootstrap (Priority: P1)

A platform operator configures the broker to authenticate to OpenBao using a locally-signed JWT. The broker holds a PEM signing key (managed by cert-manager or provisioned manually), signs a short-lived JWT at startup and renewal time, and presents it to OpenBao's JWT auth mount. OpenBao validates the signature against a pre-configured public key and issues a client token. The broker never needs distributed OpenBao credentials — only the signing key.

**Why this priority**: Co-equal with US-1. In production Kubernetes deployments, distributing OpenBao tokens or AppRole secrets to every broker replica is operationally fragile. JWT auth with a cert-manager-managed signing key is the intended production path, and the entire auth bootstrap model depends on this.

**Independent Test**: Configure the broker with JWT auth, provide a PEM signing key, and configure OpenBao's JWT auth mount with the corresponding public key. Start the broker and verify it authenticates successfully and can retrieve secrets.

**System Test Requirement**: Start an OpenBao container. Configure the JWT auth method with a test public key. Start the broker with the matching private key and JWT auth configuration. Verify the broker signs a JWT, authenticates to OpenBao, receives a client token, and retrieves a seeded secret. Verify the JWT contains the required claims (`iss`, `sub`, `iat`, `exp`, `jti`).

**Acceptance Scenarios**:

1. **Given** the broker is configured with JWT auth and a valid PEM signing key, **When** the broker starts, **Then** it signs a JWT with the configured algorithm, authenticates to OpenBao's JWT auth mount, and receives a client token.
2. **Given** the JWT issuer is configured with RS256 (default), **When** a token is issued, **Then** it contains `iss` ("agentkeeper-broker"), `sub` (derived at issue time as `"<issuer>/<role>"` per the FR-090 closure decision — there is no configurable `subject` key; see `specs/008-openbao-provider/contracts/auth-method.md` §Login flow), `iat`, `exp`, and `jti` claims with the configured TTL (default 5 minutes).
3. **Given** the JWT issuer is configured with ES256 or HS256, **When** a token is issued, **Then** it signs correctly with the specified algorithm and the key type matches.

---

### User Story 3 - AppRole Auth for CI/Automation (Priority: P2)

A CI/automation engineer configures the broker with AppRole auth so automated pipelines can authenticate to OpenBao using role-id and secret-id files. No signing key or PKI infrastructure is required — just two credential files provisioned by the CI system.

**Why this priority**: While JWT is the production path, AppRole is essential for CI pipelines where cert-manager may not be available. It is the second most common auth method and broadens deployment flexibility.

**Independent Test**: Configure the broker with AppRole auth, provide role-id and secret-id file paths. Verify the broker reads the files, authenticates to OpenBao, and retrieves secrets.

**System Test Requirement**: Start an OpenBao container. Enable AppRole auth and create a role. Write the role-id and secret-id to files. Start the broker configured with AppRole auth pointing at those files. Verify the broker authenticates and retrieves a seeded secret.

**Acceptance Scenarios**:

1. **Given** the broker is configured with AppRole auth, **When** the broker starts, **Then** it reads role-id and secret-id from the configured file paths and authenticates to OpenBao.
2. **Given** the AppRole secret-id file does not exist, **When** the broker starts, **Then** it fails with a clear error indicating the missing credential file.

---

### User Story 4 - Static Token Auth for Local Development (Priority: P2)

A developer running Agentkeeper locally configures the broker with a static OpenBao dev token so they can test against `openbao server -dev` without any PKI infrastructure. The token is read from a file, not from inline configuration.

**Why this priority**: Enables the simplest possible development setup. Developers should be productive with `openbao server -dev` and a token file within minutes.

**Independent Test**: Start an OpenBao dev server. Write the root token to a file. Configure the broker with static-token auth pointing at that file. Verify the broker connects and retrieves secrets.

**System Test Requirement**: Start an OpenBao container in dev mode. Write the root token to a temporary file. Start the broker with static-token auth. Verify secret retrieval works end-to-end.

**Acceptance Scenarios**:

1. **Given** the broker is configured with token auth, **When** the broker starts, **Then** it reads the token from the configured file path and uses it directly for all OpenBao requests.
2. **Given** all auth methods (JWT, AppRole, token), **When** credentials are configured, **Then** every credential is read from a file path — no auth credential is ever specified inline in configuration.

---

### User Story 5 - Audit Correlation via SessionContext Headers (Priority: P2)

A security engineer investigating an incident correlates broker audit logs with OpenBao audit logs. When a secret access request carries a `SessionContext` (MCP mode), the OpenBao provider sets `X-Agentkeeper-Client-ID`, `X-Agentkeeper-Session-ID`, and `X-Agentkeeper-Correlation-ID` as custom request headers on every OpenBao API call. OpenBao's audit log captures these headers, creating a cross-system forensic trail.

**Why this priority**: Audit correlation is a security requirement for production deployments. Without it, operators cannot trace a broker request to its corresponding OpenBao operation during forensic investigations.

**Independent Test**: Configure the broker to use OpenBao with audit logging enabled. Send a request with a SessionContext. Verify the custom headers appear in the OpenBao audit log entries.

**System Test Requirement**: Start an OpenBao container with file audit logging enabled. Seed a secret. Send a request through the broker in MCP mode (with SessionContext). Read the OpenBao audit log file and verify all three headers are present. Send a request without SessionContext (HTTP bearer mode) and verify no custom headers are set.

**Acceptance Scenarios**:

1. **Given** a broker request with a SessionContext containing ClientID, SessionID, and CorrelationID, **When** the provider makes an OpenBao API call, **Then** the request includes `X-Agentkeeper-Client-ID`, `X-Agentkeeper-Session-ID`, and `X-Agentkeeper-Correlation-ID` headers with the corresponding values.
2. **Given** a broker request without a SessionContext (HTTP bearer mode), **When** the provider makes an OpenBao API call, **Then** no `X-Agentkeeper-*` headers are set on the request.

---

### User Story 6 - Health Monitoring (Priority: P3)

A platform operator monitors the broker via its `/healthz` liveness and `/readyz` readiness endpoints (the canonical broker health surface registered in `internal/broker/transport/http/routes.go`). When the OpenBao provider is active, the health check reports both the OpenBao server's health (`sys/health`) and the validity of the broker's auth token (`auth/token/lookup-self`). Kubernetes liveness / readiness probes and monitoring systems use these to detect connectivity or auth failures early.

**Why this priority**: Health reporting is important for production operations but not blocking for the core secret retrieval flow. The broker can serve secrets even without perfect health reporting.

**Independent Test**: Start the broker against a healthy OpenBao. Query `/healthz` (and `/readyz`) and verify the provider status includes both server health and token validity. Seal OpenBao and verify the health status reflects the degraded state.

**System Test Requirement**: Start an OpenBao container and the broker. Query `/healthz` (and `/readyz`) and verify a healthy combined status. Seal OpenBao using the CLI. Query health again and verify the status reflects the sealed server. Unseal and verify recovery.

**Acceptance Scenarios**:

1. **Given** a healthy OpenBao server and a valid auth token, **When** the broker `/healthz` (or `/readyz`) endpoint is queried, **Then** the provider reports a healthy status combining `sys/health` and `auth/token/lookup-self` results.
2. **Given** a sealed OpenBao server, **When** the broker `/healthz` (or `/readyz`) endpoint is queried, **Then** the provider reports an unhealthy/degraded status indicating the server is sealed.
3. **Given** an expired or revoked auth token, **When** the broker `/healthz` (or `/readyz`) endpoint is queried, **Then** the provider reports a degraded status indicating the token is invalid.

---

### User Story 7 - Graceful Degradation and Auto-Recovery (Priority: P3)

A platform operator expects the broker to enter a degraded state when the OpenBao auth token expires and renewal fails, returning clear unavailability signals (503) to clients instead of cryptic auth errors. When token renewal eventually succeeds — whether through automatic renewal or full re-authentication — the broker auto-recovers and resumes serving secrets.

**Why this priority**: Production resilience. While the happy path works without degradation logic, real-world deployments experience token expiry, network partitions, and OpenBao restarts. Graceful degradation prevents cascading failures.

**Independent Test**: Start the broker against OpenBao. Revoke the broker's auth token. Verify subsequent `Get()` calls return an unavailability error. Issue a new token (simulate renewal success). Verify `Get()` recovers automatically.

**System Test Requirement**: Start an OpenBao container and the broker with a short-TTL token. Allow the token to expire without renewal (simulate failure by revoking the token). Verify the broker returns 503 for secret requests. Re-authenticate and verify the broker resumes serving secrets.

**Acceptance Scenarios**:

1. **Given** the broker's OpenBao token has expired and renewal has failed, **When** a client requests a secret, **Then** the provider returns an unavailability error that the broker maps to HTTP 503.
2. **Given** the broker is in a degraded state due to token expiry, **When** token renewal succeeds, **Then** the provider automatically recovers and subsequent `Get()` calls succeed.
3. **Given** the broker has a valid token with automatic renewal configured, **When** the token approaches expiry, **Then** the token lifecycle manager renews it before expiry without any client-visible interruption.

---

### Edge Cases

- What happens when OpenBao is sealed mid-request? The provider MUST return an unavailability error, not hang or panic.
- What happens when the KV mount does not exist? The provider MUST return a clear error at startup or on first access, not a generic 404.
- What happens when a logical secret name is valid in Agentkeeper but resolves to an invalid OpenBao path? The provider MUST validate the resolved path and return an invalid-name error.
- What happens when network connectivity to OpenBao is lost? The provider MUST return an unavailability error with appropriate timeout behavior.
- What happens when the PEM signing key file is malformed? The provider MUST reject it at startup with a clear error, not at request time.
- What happens when the signing key file has overly permissive file permissions? Document the recommended permissions but do not enforce — Kubernetes Secret volume mounts control permissions.
- What happens when multiple broker replicas authenticate with the same JWT issuer? Each replica signs its own JWT with a unique `jti`; OpenBao handles concurrent tokens from the same role.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST implement the existing `SecretProvider` interface (`Get`, `Name`, `Health`) for OpenBao KV backends.
- **FR-002**: System MUST support KV v2 (default) and KV v1 secret engines via configuration.
- **FR-003**: System MUST resolve logical secret names to OpenBao KV paths using a configurable mount point and optional path prefix.
- **FR-004**: System MUST support three authentication methods: JWT/OIDC (production), AppRole (CI), and static token (development).
- **FR-005**: System MUST read all authentication credentials from file paths — no inline credential configuration.
- **FR-006**: System MUST include an in-process JWT issuer that signs short-lived tokens with configurable algorithm (RS256 default, ES256, HS256).
- **FR-007**: System MUST manage token lifecycle with automatic renewal before expiry and degraded-state recovery when renewal fails.
- **FR-008**: System MUST forward `SessionContext` fields (ClientID, SessionID, CorrelationID) as custom `X-Agentkeeper-*` request headers on OpenBao API calls when present.
- **FR-009**: System MUST report combined health status from OpenBao server health and auth token validity.
- **FR-010**: System MUST support TLS (CA cert), mTLS (client cert + key), and a `skip_verify` flag for development.
- **FR-011**: System MUST map OpenBao errors to provider-agnostic sentinel errors: 404 → not-found, 403 → access-denied, 5xx/sealed/timeout → unavailable.
- **FR-012**: System MUST extend the existing sentinel error set with `ErrProviderUnavailable`, `ErrProviderAccessDenied`, and `ErrProviderInternal`.
- **FR-013**: System MUST map new provider errors to broker error categories: unavailable → `ErrCategoryDependencyUnavail` (503), access-denied → `ErrCategoryInternal` (500, never expose backend auth to clients), internal → `ErrCategoryInternal` (500).
- **FR-014**: System MUST be safe for concurrent use from multiple goroutines.
- **FR-015**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-016**: System MUST emit structured logs, metrics, and traces for the primary flow (authentication, token renewal, secret retrieval) and critical failure paths (auth failure, renewal failure, degraded state transitions).
- **FR-017**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns.
- **FR-018**: System MUST validate the PEM signing key at startup and reject malformed keys immediately.
- **FR-019**: System MUST zero signing key bytes in memory after loading, consistent with the existing file provider's encryption key handling.
- **FR-020**: System MUST validate that resolved OpenBao paths conform to OpenBao path rules before making API calls.
- **FR-021**: System MUST provide a Kustomize deployment overlay for OpenBao-backed configurations with ConfigMap, Secrets, and NetworkPolicy resources.
- **FR-022**: System MUST enter a degraded state (returning unavailability errors) when the auth token expires and renewal fails, and MUST auto-recover when renewal succeeds.

### Key Entities

- **OpenBao Provider**: The `SecretProvider` implementation for OpenBao backends. Holds a configured client, auth method, and token lifecycle manager. Returns `"openbao"` from `Name()`.
- **JWT Issuer**: Signs short-lived JWTs for OpenBao auth bootstrap. Configured with a PEM key, algorithm, TTL, and claim values. Used at login and renewal time, not per-request.
- **Auth Method**: Abstraction over the three supported authentication strategies (JWT, AppRole, static token). Selected by configuration. Each method produces an OpenBao client token.
- **Token Lifecycle Manager**: Monitors token TTL, triggers automatic renewal before expiry, and manages degraded-state transitions. Emits metrics for renewal success/failure and time-to-expiry.
- **OpenBao Config**: Top-level configuration struct covering address, KV settings (mount, version, prefix), auth method selection, and TLS options.
- **SessionContext Headers**: The bridge between Agentkeeper's `SessionContext` (ClientID, SessionID, CorrelationID) and OpenBao custom request headers for audit correlation.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The broker retrieves secrets from an OpenBao KV v2 backend within the same latency profile as the file-based provider (sub-100ms for local/in-cluster OpenBao).
- **SC-002**: Token renewal succeeds automatically before expiry in 100% of cases where OpenBao is reachable and the auth method is valid.
- **SC-003**: Degraded-state transitions produce clear 503 responses — no ambiguous error messages or partial responses reach clients.
- **SC-004**: All three auth methods (JWT, AppRole, static token) successfully authenticate and retrieve secrets in their intended deployment contexts.
- **SC-005**: `SessionContext` headers appear in 100% of OpenBao audit log entries for MCP-mode requests and in 0% of entries for non-MCP requests.
- **SC-006**: Each user story has at least one passing end-to-end system test using Testcontainers.
- **SC-007**: All unit tests, system tests, and linting pass via the project's standard `make` targets.

## Assumptions

- OpenBao is deployed and operational with the appropriate secret engine and auth method pre-configured. The provider does not manage OpenBao server lifecycle.
- The existing `SecretProvider` interface remains unchanged. The OpenBao provider implements `io.Closer` on the concrete type for token lifecycle cleanup; the broker's entry point type-asserts `io.Closer` at shutdown. This avoids an interface-breaking change. (Resolves PRD open question OQ-1.)
- The `openbao/api/v2` module's transitive dependency tree is acceptable; this should be validated with `go mod graph` and `govulncheck` during implementation. (Flags PRD open question OQ-2 for Principal Engineer.)
- OpenBao dev mode in Testcontainers reliably supports sealing/unsealing for degraded-state tests. The system test suite should include retry/timeout logic for seal operations. (Flags PRD open question OQ-3 for Principal Engineer.)
- Clusters without cert-manager can provision PEM signing keys and TLS certificates manually via Kubernetes Secrets. The Kustomize overlay documents both cert-manager and manual provisioning paths. (Resolves PRD open question OQ-4.)
- The existing `ValidateName` character set (`[a-zA-Z0-9/_.-]`) produces valid OpenBao KV paths. The provider additionally validates that resolved paths do not begin with `/`, do not contain `//`, and do not end with `/`. (Resolves PRD open question OQ-5.)
- The file-based secret provider (004) and secret broker (005) are already implemented and stable. The OpenBao provider builds on the same `SecretProvider` interface and error model.
- The broker error mapping in `internal/broker/service/broker.go` currently handles `ErrNotFound`, `ErrInvalidName`, and `ErrPathTraversal`. The new provider errors (`ErrProviderUnavailable`, `ErrProviderAccessDenied`, `ErrProviderInternal`) require extending the error mapping in the broker service.
