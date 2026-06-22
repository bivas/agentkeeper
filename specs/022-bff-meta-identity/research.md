# Phase 0 Research: Operator Dashboard BFF — Meta Endpoints & Operator Identity

**Feature**: `022-bff-meta-identity` | **Date**: 2026-06-22

The spec carries **no `[NEEDS CLARIFICATION]` markers** (see `checklists/requirements.md`), so Phase 0 resolves the *technical* unknowns: how the new BFF service slots into the existing fleet, where the reusable identity mechanism lives, and how each functional requirement maps to an existing repo pattern. Each decision uses **Decision / Rationale / Alternatives considered**.

---

## R1 — Service identity, port, and route prefix

**Decision**: Create a new Go service `dashboard-api`. It listens on `:8084` and serves operator-facing endpoints under the `/api` prefix (`GET /api/me`, `GET /api/roles`) plus root-level `/healthz` (liveness) and `/readyz` (readiness).

**Rationale**: The dashboard SPA (feature 020) is already wired to this contract. `web/dashboard/docker-entrypoint.sh` defaults `DASHBOARD_API_URL=http://dashboard-api:8084`, and `web/dashboard/nginx.conf` proxies `location /api/` to that upstream with `proxy_pass ${DASHBOARD_API_URL};` (no path component), which forwards the **original** request path. So a SPA call to `/api/me` arrives at the BFF as `/api/me`. The port 8084 is unused by the existing fleet (client-admin 8081, session-manager 8082, secret-broker 8080, client-auditor 8088). Health endpoints live at the root (not under `/api`) so Kubernetes probes hit them directly without the SPA/nginx hop, matching the fleet convention (`/healthz`) and the 010 `/readyz` addition.

**Alternatives considered**: (a) Serve endpoints at root (`/me`, `/roles`) and have nginx strip `/api` — rejected: would require changing the already-shipped nginx config (`proxy_pass .../;`) and diverges from the SPA's same-origin `/api/*` design. (b) Reuse an existing service (e.g. add BFF routes to client-admin) — rejected: violates the spec's "new dashboard BFF component" framing and Principle III (the BFF is a distinct transport/aggregation layer, not client-admin business logic).

---

## R2 — Where the reusable operator-identity mechanism lives

**Decision**: Put the BFF identity mechanism in a new in-tree package `internal/dashboard/identity`, comprising (1) the inbound enforcement middleware, (2) the dev-operator resolver, and (3) the outbound downstream injector. It reuses `pkg/operator.Identity`/`WithIdentity`/`FromContext` and the canonical header-name constants from `pkg/httpmw`.

**Rationale**: FR-010 requires the downstream-threading mechanism (and the surrounding identity extraction) to be reusable by the Users/Sessions/Audit slices (#27/#28/#29). Those slices are separate features **within the same repo**, so a shared in-tree package is the right seam. It belongs under `internal/dashboard/` (BFF domain) rather than `pkg/` because its behavior — **reject** identity-less requests in production and **synthesize** a dev operator — is BFF-specific and must NOT leak into the backend services, whose `pkg/httpmw.OperatorIdentity` is intentionally permissive (absence ⇒ system attribution, never a rejection). Reusing `pkg/operator` keeps the request-context identity type single-sourced; reusing `pkg/httpmw` constants keeps the wire header names identical to feature 019's contract.

**Alternatives considered**: (a) Extend `pkg/httpmw.OperatorIdentity` with a "strict" flag — rejected: overloads a shared, backend-facing middleware with BFF-only rejection semantics, risking accidental 401s in backend services (Principle II/V). (b) Duplicate the logic in each BFF slice — rejected: violates FR-010 (must be reusable, consistent attribution).

---

## R3 — "Production mode" vs. development mode toggle

**Decision**: There is **no separate environment flag**. The single switch is the development-operator option (`operator.dev.enabled`, default `false`). When **disabled** (the default, = "production mode"), a request lacking a usable proxy identity is rejected `401 Unauthorized` with no downstream call. When **enabled**, an identity-less request is served as the configured synthetic operator, and the relaxed mode is logged exactly once at startup.

**Rationale**: Spec Assumptions state explicitly: "'Production mode' versus relaxed local development is determined by the development-operator option being disabled (default) versus enabled." Modeling a second `environment: prod|dev` flag would create a confusing two-knob state where `env=prod` + `dev.enabled=true` is ambiguous. One knob is simpler (Principle II) and removes a foot-gun (Principle V — dev mode can never be silently active in prod because it is default-off and announced).

**Alternatives considered**: A distinct `mode`/`environment` config key — rejected as redundant and ambiguous per the spec.

---

## R4 — Inbound identity extraction & validation

**Decision**: Read two configurable request headers (`operator.name_header` default `X-Agentkeeper-Operator-Name`, `operator.email_header` default `X-Agentkeeper-Operator-Email`). Apply the **identical** sanitization rule as `pkg/httpmw`: trim; reject (treat as absent) values that are empty, exceed 128 bytes, or contain non-printable / non-ASCII bytes (outside `0x20..0x7E`). Identity is "usable" iff at least one of name/email is non-empty after sanitization.

**Rationale**: FR-001/FR-002/FR-004 + the 019 header contract (`contracts/operator-identity-headers.md`). Reusing the **exported** `pkg/httpmw.SanitizeOperatorValue` (promoted from the current unexported `sanitizeOperatorValue`; see `tasks.md` T017) — rather than re-implementing it — guarantees the BFF and the backend services agree on what counts as "present," so an identity the BFF accepts is never silently dropped downstream. The shared sanitizer (trim, ≤128 bytes, printable ASCII) is the single source of truth.

**Alternatives considered**: Looser validation (e.g. allow UTF-8 names) — rejected for this slice to stay byte-identical to the established contract; can be revisited fleet-wide if real operator names need it.

---

## R5 — Rejection semantics in production

**Decision**: When `operator.dev.enabled=false` and no usable identity is present, the middleware short-circuits with `401 Unauthorized` and a small JSON error envelope (`{"error":"unauthorized","message":"operator identity required"}`), and the request never reaches a handler (so no downstream call is made). The rejection is counted via an OTel metric and logged at `warn` without echoing header values.

**Rationale**: FR-003 + SC-001 ("100% of requests in production mode without a usable operator identity are rejected … and result in no downstream call"). 401 (not 403) is correct: the request is unauthenticated (no operator), not under-privileged (FR-011 — all operators are equal). Short-circuiting in middleware guarantees the "no downstream call" invariant structurally rather than relying on each handler to re-check.

**Alternatives considered**: 403 Forbidden — rejected: there is no authorization decision, only a missing principal. Returning 200 with an anonymous identity — rejected: violates FR-003/FR-012.

---

## R6 — Development-operator synthesis

**Decision**: Config block `operator.dev` with `enabled` (bool, default `false`), `name` (string), and `email` (string). When `enabled=true` and a request has no usable proxy identity, the middleware injects `operator.Identity{Name: dev.name, Email: dev.email}` into the request context. Validation: when `enabled=true`, `name` MUST be non-blank (fail fast at startup otherwise). At startup, if enabled, log exactly one `warn`-level line announcing the relaxed mode and the synthetic operator name.

**Rationale**: FR-005 + US3 + SC-006. Default-off and startup-announced makes the relaxed mode impossible to mistake for production behavior (Principle V). A blank dev name with `enabled=true` is a misconfiguration that must fail fast rather than synthesize an empty (effectively absent) identity. A proxy-supplied identity always wins over the synthetic one (the synthetic only fills the gap), so enabling dev mode in a proxied environment is harmless.

**Alternatives considered**: Synthesize from an env var only / a CLI flag — rejected: the viper config block is the repo convention and supports the `AGENTKEEPER_OPERATOR_DEV_*` env overrides for free.

---

## R7 — Downstream identity threading (outbound)

**Decision**: A shared injector `identity.InjectDownstream(ctx, header, nameHeaderName, emailHeaderName)` reads `operator.FromContext(ctx)` and, when an identity is present, sets the configured outbound header names on the outgoing request. Outbound header names are their **own** config (`operator.downstream.name_header` / `operator.downstream.email_header`), defaulting to the canonical `X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email` constants. The injector is invoked by every BFF→backend HTTP client (this slice: the roles read-through to client-admin).

**Rationale**: FR-009/FR-010 + SC-002 + US5. The downstream contract is the **receive side** defined by 019 (`X-Agentkeeper-Operator-*`), so the default outbound names are those constants. They are kept **separate** from the inbound names because the two directions are independent: a proxy might inject identity under a custom inbound header (e.g. `X-Forwarded-User`), but the BFF must still emit the canonical `X-Agentkeeper-Operator-*` names that client-admin/session-manager expect. Conflating them into one config key would make a custom inbound name silently break downstream attribution. Synthetic (dev) identities thread downstream identically to proxy-supplied ones (US5 AC#2) because both live in the same request context.

**Alternatives considered**: (a) Hardcode the outbound names to the constants (no config) — viable and simpler, but a configurable override costs almost nothing and matches the per-service configurability already in the fleet; chosen the configurable form with the constants as defaults. (b) Reuse the single inbound `operator.name_header`/`email_header` for both directions — **rejected** (correctness bug, see Rationale).

---

## R8 — Roles read-through to client-admin

**Decision**: `GET /api/roles` calls client-admin `GET /v1/roles` through a new `internal/dashboard/upstream/admin` HTTP client (modeled on `internal/broker/client/admin`), passing the operator identity downstream (R7). The BFF returns the catalog faithfully (`{"roles":[{"id","name"}, …]}`), preserving the upstream set. On any upstream failure (transport error, non-2xx, undecodable body) the handler returns `502 Bad Gateway` with an error envelope and **never** a fabricated or partial catalog.

**Rationale**: FR-007/FR-013 + SC-004 ("catalog identical to the client administration service's role list") + the roles read is non-mutating so it emits **no** audit event (FR-008/SC-005). client-admin's `ListRoles` returns `{"roles":[{"id","name","createdAt"}]}` (see `internal/admin/transport/http/handler.go`); the BFF mirrors `id` + `name` (the fields the role-assignment dropdown AC-02 needs) and may pass `createdAt` through unchanged. 502 (not 503) communicates "the dependency I proxy to failed," distinguishing an upstream fault from the BFF being down (which `/healthz` covers).

**Alternatives considered**: (a) Cache the catalog in the BFF — rejected (YAGNI, Principle II; no requirement, and read-through guarantees freshness/identity per SC-004). (b) Reshape roles into a BFF-specific schema — rejected: SC-004 wants the *same* set; a faithful mirror is simplest and avoids drift.

---

## R9 — `GET /api/me`

**Decision**: `MeHandler` reads `operator.FromContext`, which is guaranteed present by the time the handler runs (the identity middleware either populated it from the proxy header, synthesized it in dev mode, or already rejected the request in production). It returns `{"name": "<name>", "email": "<email>"}` with `email` an empty string when absent. No audit event is emitted.

**Rationale**: FR-006 + US1 (name-only request still succeeds with empty email) + FR-008. Reading from context keeps `/api/me` zero-I/O and consistent with whatever the middleware resolved (proxy or synthetic).

**Alternatives considered**: Omit the `email` key entirely when absent (vs. empty string) — chose an always-present `email` string for a stable client schema (the SPA's Zod schema validates a fixed shape); the spec's "empty/absent email" is satisfied by `""`.

---

## R10 — Service skeleton, observability, and health

**Decision**: Mirror `cmd/client-admin` for the service skeleton: cobra root command with `--config`, viper config load (`AGENTKEEPER_` env prefix, `.`→`_` replacer), zap logger, OTel meter+tracer providers (`otel.go`), chi router wrapped in `otelhttp`, `RealIP` + request-ID + request-logging + panic-recovery middleware, and signalled graceful shutdown. No DB pool, no auditor (the BFF emits no audit events in this slice). `/healthz` returns `200` whenever the process is serving; `/readyz` probes client-admin reachability (reusing the upstream client's `HealthCheck`) so the BFF reports not-ready when its roles dependency is unreachable.

**Rationale**: Constitution §Technical Standards mandates cobra/viper/zap/OTel; copying the proven client-admin skeleton minimizes risk (Principle II). Splitting liveness (`/healthz`, always up) from readiness (`/readyz`, dependency-aware) follows the 010 convention and avoids a crash-loop when client-admin is briefly unavailable. A downstream-call-duration histogram + a rejection counter give the required observability (Principle V).

**Alternatives considered**: A single `/healthz` that also probes client-admin — rejected: would make the BFF report unhealthy (and get killed) on a transient upstream blip even though `/api/me` is still fully serviceable.

---

## R11 — Testing strategy (TDD + per-story system tests)

**Decision**: Unit tests precede each unit of production code (identity middleware truth table, dev resolver validation, downstream injector, role client decode/error paths, handlers). System tests live in `tests/system/` under `//go:build system` and use a shared `bff_helpers_test.go` that (a) starts a PostgreSQL Testcontainer + wires a real client-admin (reusing the existing `setupAdminTestEnv` pattern) and (b) starts the `dashboard-api` router via `httptest`. One test per user story:
- US1 → `/api/me` returns proxy identity (with and without email).
- US2 → identity-less request in production mode ⇒ 401 and the client-admin received no call.
- US3 → dev-operator enabled ⇒ identity-less request served as synthetic operator; startup announce logged.
- US4 → `/api/roles` mirrors a catalog seeded in client-admin; client-admin-down ⇒ 502 (no fabricated catalog).
- US5 → a BFF call with an operator present conveys `X-Agentkeeper-Operator-*` to client-admin (assert on the received headers).

**Rationale**: Constitution Principle I is non-negotiable: TDD + at least one end-to-end Testcontainers system test per user story. Reusing the repo's existing admin/system harness keeps the new tests idiomatic and the dependency real (not mocked) at the system level.

**Alternatives considered**: Mock client-admin at the system level — rejected: Principle I requires "realistic runtime dependencies." A captured-request assertion for US5 uses a lightweight `httptest` stand-in only where the *received headers* are the unit under test, while the catalog-fidelity test (US4) uses the real client-admin.

---

## R12 — Packaging & deployment

**Decision**: Add a `dashboard-api` build line + `FROM runtime AS dashboard-api` target (EXPOSE 8084) to the multi-stage `Dockerfile`; add `DASHBOARDAPI_BINARY`/`DASHBOARDAPI_CMD` and `build`/`docker-dashboard-api`/`kind-*` plumbing to the `Makefile`; add `deploy/dashboard-api-config.yaml` and a `deploy/kustomize/dashboard-api/base/` (configmap, deployment, service on 8084, kustomization).

**Rationale**: Constitution §Delivery: "Runtime behavior MUST be deployable on Kubernetes, with configuration and dependency assumptions explicit." Following the existing Dockerfile/Makefile/Kustomize conventions makes the new service a first-class fleet member. Full-stack kind/Compose wiring of SPA→BFF→backends may be tightened later by epic sub-issues #37/#38, but the BFF's own image and base manifests ship here so it is independently buildable and deployable.

**Alternatives considered**: Defer all manifests to #37/#38 — rejected: the constitution requires the feature itself to be deployable; shipping the base manifests now keeps the slice self-contained.

---

## Summary of decisions

| # | Decision |
|---|---|
| R1 | New service `dashboard-api`, port `:8084`, routes under `/api`, health at root `/healthz` + `/readyz` |
| R2 | Reusable identity mechanism in `internal/dashboard/identity` (reuses `pkg/operator` + `pkg/httpmw` constants) |
| R3 | Single toggle: `operator.dev.enabled` (default off) = production vs. relaxed mode |
| R4 | Inbound extraction reuses 019's sanitization (trim, ≤128B, printable ASCII; blank ⇒ absent) |
| R5 | Production reject ⇒ `401`, short-circuit in middleware, no downstream call |
| R6 | Dev-operator: `operator.dev.{enabled,name,email}`; non-blank name required when enabled; announced once at startup |
| R7 | Outbound injector reads context, writes configurable `operator.downstream.*` headers (default canonical), separate from inbound |
| R8 | `/api/roles` read-through to client-admin `GET /v1/roles`; faithful mirror; upstream failure ⇒ `502`, never fabricated |
| R9 | `/api/me` from request context; `{"name","email"}`, empty email when absent; no audit event |
| R10 | Skeleton mirrors `cmd/client-admin` (cobra/viper/zap/OTel/chi); no DB/auditor; liveness vs. readiness split |
| R11 | TDD + 5 per-story `//go:build system` Testcontainers tests (real client-admin + PostgreSQL) |
| R12 | Dockerfile target + Makefile targets + `deploy/kustomize/dashboard-api/base/` |

**All `[NEEDS CLARIFICATION]`: none.** Ready for Phase 1.
