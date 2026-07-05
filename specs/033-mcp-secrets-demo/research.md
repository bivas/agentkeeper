# Research: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Feature**: `033-mcp-secrets-demo` | **Date**: 2026-07-05 | **Spec**: [spec.md](./spec.md)

This feature is an **orchestration + narration** slice on top of the already-shipped
platform (file provider #004, secret-seeder #012, caller-identity MCP mode #007, the
e2e file-default aggregation overlay #030, and the Operator Dashboard BFF audit read
path #025). The spec has **no open `[NEEDS CLARIFICATION]` markers**
([checklists/requirements.md](./checklists/requirements.md) — validation passed on
first iteration). The unknowns to resolve here are therefore **technical design
decisions**, not spec ambiguities. Each decision below is stated in the
Decision / Rationale / Alternatives format.

---

## Decision 1 — Bring-up reuses the `e2e/file` aggregation, layered with a thin demo overlay

**Decision**: The demo brings up the **file-provider full-platform** stack
(Postgres + client-admin + session-manager + secret-broker + client-auditor +
`dashboard-api` + `dashboard-web` + `secret-seeder` Job) by reusing the proven
`030-e2e-aggregation-overlay` **`deploy/kustomize/e2e/file`** composition, layered
with a new thin overlay **`deploy/kustomize/e2e/mcp-demo/`** that adds exactly one
delta: a `secret-broker-config` merge setting `identity.revalidation_interval: "5s"`
(Decision 4). Teardown reuses `make e2e-down` (alias to `kind-down`) — no bespoke
teardown is added.

**Rationale**: FR-002 requires "the file-provider stack (data store, the four core
services, and the Operator Dashboard)" — that is exactly what `e2e/file` already
composes and what `make e2e-up` already brings up and health-gates
([docs/e2e.md](../../docs/e2e.md) §2). The spec Assumptions explicitly say the demo
"reuses the existing file-provider aggregation bring-up (`make e2e-up` equivalent) …
no new deployment topology is introduced" and "Teardown reuses the existing cluster
teardown target." Reusing the overlay honours Constitution Principle II (reuse the
simplest existing artifact) and keeps the frozen `010-kind-up-dev` `kind-up` surface
untouched (mirrors #030's reuse-first philosophy).

**Alternatives considered**:
- *A dedicated demo topology (new services / new namespace)* — rejected: violates
  the spec Assumption and adds maintenance surface for zero functional gain.
- *Patch the running stack after `e2e/file` bring-up (kubectl patch the ConfigMap)*
  — rejected: a ConfigMap edit after the broker pod has mounted its config does not
  reliably propagate to the exec'd MCP process's view within the demo window, and
  `disableNameSuffixHash: true` means no pod roll is triggered. Baking the delta into
  a bring-up overlay guarantees the correct config is mounted from t=0.

---

## Decision 2 — MCP secret retrieval uses a **persistent stdio JSON-RPC session** exec'd into the live broker pod

**Decision**: For each demo agent that performs reads, the orchestrator opens **one
long-lived** `secret-broker --mode mcp` process **inside the running `secret-broker`
pod** via `kubectl exec -i`, pre-bound to that agent's API key and credential secret,
and drives the MCP protocol over its stdin/stdout (JSON-RPC 2.0 line-delimited):
`initialize` → `notifications/initialized` → one or more `tools/call
agentkeeper_secret_get`. The session is held open across the allowed reads, the denied
read, and — after the API key is revoked and the revalidation window elapses — the
final blocked read, then stdin is closed for a graceful drain/exit. The exact
invocation and message sequence are pinned in
[contracts/mcp-stdio-contract.md](./contracts/mcp-stdio-contract.md).

**Rationale**:
- FR-018 mandates "MCP secret-get calls MUST be executed against the live in-cluster
  broker (via exec into the running broker pod) using the agent's caller identity,
  rather than a locally-run or mocked broker," and the spec Assumption fixes the
  transport as "the existing stdio JSON-RPC transport."
- The broker's MCP mode (`cmd/secret-broker/main.go`) is pre-bound to a caller
  identity at startup via `AGENTKEEPER_CALLER_IDENTITY` + `identity.credential_secret`
  and runs a background **revalidation loop** (`internal/broker/identity/caller.go`)
  that re-resolves the API key every `identity.revalidation_interval`. When the key is
  revoked, the loop flips the source to *degraded* and `CurrentSession()` returns
  `identity_invalid` — which is exactly the "blocked" outcome FR-009 requires. This
  degradation is only observable in a **persistent** process; a fresh process per call
  would instead fail *at startup* (`NewCallerIdentitySource` errors — see
  `TestUS1_BrokerMCP_RevokedKey_FailsToStart`), which would make the shortened
  revalidation interval (FR-011) and the "wait for the revalidation window" edge case
  meaningless. A persistent session is the only design that faithfully demonstrates
  the platform's **continuous re-validation** guarantee (`TestUS1_BrokerMCP_Degraded
  State_ToolReturnsError` proves the exact behaviour the demo shows live).
- Using a single session for allowed + denied + blocked reads keeps the narration
  coherent ("same agent, same connection, watch access get cut off").

**Alternatives considered**:
- *Fresh `kubectl exec` per secret-get* — rejected for the revocation step (see
  above); it collapses FR-011/SC-004 into a startup error and hides the revalidation
  semantics. (It is acceptable for the allowed/denied reads in isolation, but a single
  persistent session is simpler to reason about and reuse.)
- *A dedicated MCP client binary* — rejected: no new binary is warranted (Principle
  II); the stdio JSON-RPC protocol is trivially driveable from bash via a coprocess /
  FIFO, matching the existing "bash + curl + jq" demo-script toolchain.

**Implementation note (for /speckit-tasks)**: bash drives the persistent process via a
`coproc` (or a `mkfifo` stdin + tailed stdout file). Requests are written as single
JSON lines; responses are matched by JSON-RPC `id`. `jq` parses the tool result text
(`.result.content[0].text` → `.value` | `.error`). This is the meatiest net-new piece
and belongs in a small helper library (`kind/scripts/mcp-demo/lib.sh`).

---

## Decision 3 — Onboarding drives the **real** flow through the Dashboard BFF entrypoint

**Decision**: Each demo agent is onboarded through the real onboarding flow reached via
the **`dashboard-web` nginx entrypoint → `dashboard-api` BFF** (the same surface the
`030` smoke uses): `POST /api/users` (register) → `POST /api/users/{id}/path-rules`
(grant `payments/*` or `reporting/*`) → `POST /api/users/{id}/credentials` (mint
credential secret) → `POST /api/users/{id}/api-keys` (mint API key). Revocation
(FR-008) uses the BFF's **`DELETE /api/users/{id}/api-keys/{keyId}`**.

**Rationale**: FR-004 requires onboarding "through the real onboarding flow … each
provisioned with session credentials and an API key," and the audit story (US4) is a
tie-back to the Operator Dashboard (#16). Driving onboarding and revocation through the
BFF (a) exercises the real operator path, (b) produces operator-intent + downstream
audit pairs (dev-operator identity is already enabled in the e2e/file dashboard-api
config), and (c) gives the presenter a UI they can point the audience at. The
`session-manager` REST surface (`POST /v1/api-keys`, `DELETE /v1/api-keys/{id}`,
`POST /v1/credentials`) is the equivalent lower-level path and remains available as a
fallback; the BFF is the presenter-facing choice.

**Alternatives considered**:
- *Direct client-admin / session-manager calls* (as `kind/scripts/example.sh` does) —
  rejected as the primary path because it bypasses the dashboard story; kept only as a
  documented fallback.

**Idempotency (FR-016 / SC-003)**: agent **display names** get a unique per-run suffix
(`payments-agent-<epoch>`), exactly as `example.sh`/`smoke.sh` suffix their fixtures,
so re-runs never collide. The presenter-facing names (`payments-agent`,
`reporting-agent`) and the fixed secret paths are the conceptual labels shown during
narration (spec Assumptions). Seeds are idempotent because the seeder overwrites
existing entries each run (#012 R7).

---

## Decision 4 — The shortened revalidation interval lives **only** in the demo overlay's broker config

**Decision**: `identity.revalidation_interval: "5s"` is set via a `configMapGenerator`
`behavior: merge` on `secret-broker-config` inside **`deploy/kustomize/e2e/mcp-demo/`**
(a full re-render of the broker config with only that key changed, mirroring how
`e2e/file` merges the dashboard-api config). The service **base** config
(`deploy/kustomize/dev/kind/configs/secret-broker-config.yaml`, default `"60s"`) and
all production defaults are untouched.

**Rationale**: FR-011 requires a "demo-only configuration that shortens the
caller-identity revalidation interval (target ~5 seconds) … scoped to the demo
deployment only," and FR-012/SC-007 require it to "live in the demo/dev deployment
overlay, not in service base configuration." A Kustomize merge in the demo overlay is
the exact mechanism. Because the deployed broker runs in **HTTP mode** (where the
interval is unused) and the interval only takes effect for the **exec'd MCP process**
that reads the same mounted `/etc/agentkeeper/config.yaml`, the override is inherently
scoped to the demo and has zero effect on the running services or on production.

**Alternatives considered**:
- *`AGENTKEEPER_IDENTITY_REVALIDATION_INTERVAL=5s` env on the exec command* — this is
  even more tightly scoped, but the spec explicitly says the override "MUST live in the
  demo/dev deployment overlay," so the overlay merge is the compliant home. (The env
  override is noted as a belt-and-suspenders fallback but is not the source of truth.)
- *Changing the base default* — rejected outright (violates FR-012/SC-007).

---

## Decision 5 — Audit verification queries the BFF read path and asserts on **action + actor + result**, not a caller-set correlation id

**Decision**: Automated audit verification (FR-007/FR-010/FR-021) issues
**`GET /api/audit/events`** through the dashboard entrypoint (BFF fan-out to
`client-auditor` `GET /v1/events`, per [025-bff-audit
contract](../025-bff-audit/contracts/bff-audit-api.md)) with a time window bracketing
the run and asserts the presence of these events (correlated by the agent's
`client_id` and/or the API key), rather than a demo-supplied correlation id (the MCP
tool generates its own per-request correlation id, so the demo cannot pre-set it):

| Demo action | Audit `action` | `source.service` | Key match fields |
|-------------|----------------|------------------|------------------|
| Allowed read (×2) | `secret.access` | `secret-broker` | `actor_id`=payments client_id, `target_id`=`payments/db-password` \| `payments/api-token`, `result_status`=`success` |
| Denied read | `secret.access.denied` | `secret-broker` | `actor_id`=payments client_id, `target_id`=`reporting/quarterly-report-key`, `result_status`=`denied` |
| Key revocation | `apikey.revoked` | `session-manager` | `target_id`=revoked key id (`target_type`=`api_key`) |
| Revoked identity detected (blocked) | `mcp.identity.revoked` | `secret-broker` | `actor_id`=payments client_id, `result_status`=`revoked` |

Exact action strings verified against source: `internal/broker/service/broker.go`
(`secret.access`, `secret.access.denied`), `internal/broker/identity/caller.go`
(`mcp.identity.revoked`), `internal/session/service/apikey_service.go`
(`apikey.revoked`). The full assertion contract is in
[contracts/audit-verification-contract.md](./contracts/audit-verification-contract.md).

**Rationale**: FR-007/FR-010 say verification is "through the dashboard's audit
interface," and the spec Assumption confirms automated verification uses "the
dashboard's audit query interface (BFF), while Dashboard UI Audit-view inspection is a
human, presenter-driven step." The `GET /v1/events` filter set (016 contract:
`actor_id`, `action`, `target_id`, `result_status`, `correlation_id`,
`source_service`, plus the required `start`/`end` window) is relayed verbatim by the
BFF, so `actor_id` + `action` + `result_status` uniquely identify each demo event
without needing a caller-set correlation id.

**Nuance surfaced (important for the contract & tasks)**: a blocked MCP tool call does
**not** emit a `secret.access.*` event — the MCP handler returns `identity_invalid`
from `CurrentSession()` *before* invoking `svc.Access`. The blocked state is instead
evidenced by the broker's `mcp.identity.revoked` event, emitted **once** by the
revalidation loop when it first detects the revoked key. The demo therefore asserts the
`apikey.revoked` (operator revocation) + `mcp.identity.revoked` (platform detection)
pair as the "revocation event and subsequent failed access attempt" of FR-010, and
must close the persistent MCP session gracefully so the async audit emitter drains that
event to `client-auditor` before the process exits.

**Alternatives considered**:
- *Query `client-auditor` `GET /v1/events` directly* — works but bypasses the "through
  the dashboard's audit interface" requirement; the BFF path is the spec-mandated one.
- *Assert on a demo-set correlation id* — infeasible for the MCP secret-get events (the
  tool mints its own); `actor_id`/`action`/`result_status` matching is the robust
  substitute.

---

## Decision 6 — Demo seeds are added to the **canonical seed source** and mirrored to the reference copy

**Decision**: The three demo secrets — `payments/db-password`, `payments/api-token`,
`reporting/quarterly-report-key` — are appended to the deployed seed source
**`deploy/kustomize/dev/kind/seeds.yaml`** (consumed by the existing `secret-seeder`
Job through the file-provider AES-GCM codec) and mirrored into the documentation
reference copy **`examples/data/seeds.yaml`** (doc-parity per FR-020/SC-008). Values
are demo-only, non-sensitive placeholders (the file is committed and world-readable;
`examples/data/README.md` forbids real secrets).

**Rationale**: FR-003 requires seeding "using the existing pre-seeding mechanism so
secret values remain encrypted at rest (no hand-written plaintext secret files)" —
that mechanism is the `secret-seeder` Job driven by `seeds.yaml` (#012). FR-014 forbids
any new broker secret-write API, so the seeder is the only insertion path. FR-020/SC-008
require the deployed seed source and the documented reference copy to hold the identical
demo entries — the existing doc-parity convention between
`deploy/kustomize/dev/kind/seeds.yaml` and `examples/data/seeds.yaml`
(`examples/data/README.md`). "Exactly three demo secrets" (FR-003) refers to the demo's
own set; the pre-existing generic kind smoke seeds (`demo/greeting`, `demo/api-key`,
`demo/example`) remain and are unrelated.

**Alternatives considered**:
- *A separate demo-only seeds ConfigMap* — rejected: it forks the single seed source,
  complicates doc-parity, and re-implements the seeding mechanism the spec says to
  reuse.
- *Hand-written encrypted files on the PVC* — rejected outright (FR-003 forbids
  hand-written plaintext; the seeder is the sanctioned encrypt-at-rest path).

---

## Decision 7 — Single Make target + single orchestration script, mirroring existing narration conventions

**Decision**: One entrypoint — **`make mcp-demo`** → **`kind/scripts/mcp-demo.sh`**
(with helpers under `kind/scripts/mcp-demo/`) — runs the entire scenario end-to-end
(FR-001). It reuses the established narration + JSON-helper conventions from
`kind/scripts/example.sh` / `kind/scripts/e2e/smoke.sh`: `▶` start / `✓` pass / `✗`
fail-with-`response:`+`next:` lines, a `curl_json <step> <status> …` helper, an overall
wall-clock `timeout` (exit `124`), preflight (exit `2`), step failure (exit `1`), and
the **secrets/tokens-never-logged** rule. It manages its own `kubectl port-forward`
lifecycle (dashboard entrypoint, session-manager, client-auditor) exactly as
`smoke.sh` does.

**Rationale**: FR-001/FR-015/FR-017 and the spec Assumptions call for a "single Make
target name and a single orchestration script that follows the established
start/success/failure narration and JSON-request helper conventions used by the
existing kind demo script." Reusing the `example.sh`/`smoke.sh` idioms maximises
consistency and reviewer familiarity. The name `mcp-demo` is chosen for memorability
and to signal the scenario; it is added to `.PHONY` and kept **out of `make all`**
(needs a live cluster, like `test-kind`/`e2e-*`).

**Alternatives considered**:
- *`e2e-mcp-demo`* (to nest under the e2e family) — acceptable; `mcp-demo` chosen for
  brevity. Either is a naming detail with no functional impact.
- *Extending `smoke.sh`* — rejected: the revocation/MCP scenario is distinct enough
  that overloading the smoke script would muddy both.

---

## Decision 8 — Overall timeout, readiness gate, and fail-fast diagnostics

**Decision**: The run is wrapped in an overall wall-clock budget
(`MCP_DEMO_TIMEOUT_S`, default generous enough to cover bring-up + scenario; `timeout`
→ exit `124`). Before the scenario, the script verifies **all required pods Ready and
the dashboard reachable** (reusing the e2e readiness gate / `kind/scripts/wait.sh` +
dashboard `/` probe) and stops early with a component-named diagnostic if not
(FR-002 / edge case "Stack not ready"). After revocation, the blocked-state retry
**polls up to a bounded timeout** for the `identity_invalid` outcome
(revalidation-window edge case) before declaring failure. Missing-seed and
partial-failure paths emit the actionable `✗ <step>: <reason>` + `response:` +
`next:` block (FR-015, edge cases), reusing `example.sh`'s seed-missing 404 diagnostic
style.

**Rationale**: Directly satisfies FR-002, FR-015, FR-017, SC-002, SC-005 and the spec's
Edge Cases (stack-not-ready, revocation-not-yet-propagated, missing/failed seeding,
overall timeout, partial failure). Bounded waits keep a hung step from blocking a live
presentation.

**Alternatives considered**: none material — this mirrors the exit-code and diagnostic
contracts already ratified for `example.sh` and `smoke.sh`.

---

## Best-practices notes (reused, not re-derived)

- **AES-GCM encrypt-at-rest** for seeds: the `secret-seeder` Job mounts the
  `secret-broker-encryption-key` Secret and writes the production envelope (first byte
  `0x02`), so demo values are encrypted at rest (SC / FR-003) — no change needed.
- **Caller-identity redaction**: `internal/broker/identity/caller.go` already redacts
  keys to a prefix in logs; the demo never prints the raw key, credential secret, or
  session token (security clause).
- **BFF dev-operator identity**: `deploy/kustomize/e2e/file/configs/dashboard-api-config.yaml`
  already enables `operator.dev.enabled=true` and wires `downstreams.auditor`
  (read path) + `auditor.base_url` (write path), so both onboarding-through-BFF and
  audit-query-through-BFF work with no additional config beyond the demo overlay.
