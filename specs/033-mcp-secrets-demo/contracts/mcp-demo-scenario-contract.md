# Contract: MCP Demo Scenario — Ordered Steps

**Feature**: `033-mcp-secrets-demo` | **Driver**: `kind/scripts/mcp-demo.sh`

The executable scenario. This is the authoritative step sequence; the presenter
walkthrough (`docs/mcp-demo.md`, FR-019) is its human-readable companion and MUST stay
in sync (doc-parity of *step names/sequence*, mirroring the `example.sh` ↔ `docs/kind.md`
convention). Endpoints reached through the **dashboard entrypoint** are
`http://localhost:${E2E_PORT_DASHBOARD}/api/...` (nginx → BFF). MCP calls use the
persistent stdio session defined in [mcp-stdio-contract.md](./mcp-stdio-contract.md).
Audit assertions use [audit-verification-contract.md](./audit-verification-contract.md).

Legend: **P#** = the acceptance step; maps to spec User Stories (US) and FRs.

| # | Step | Action | Expected | Maps to |
|---|------|--------|----------|---------|
| 0 | `preflight` | binaries + cluster present; start port-forwards (dashboard, session-manager, auditor) | all reachable | — |
| 1 | `bring-up` | apply `e2e/mcp-demo`; wait pods Ready + dashboard `/` 2xx | all Ready | US1 / FR-002 |
| 2 | `verify-seeds` | confirm the 3 demo secrets are seeded (seeder Job Complete; optionally spot-check envelope byte `0x02`) | present | US1 / FR-003 |
| 3 | `onboard-payments` | BFF: register `payments-agent-<epoch>` → grant `payments/*` → mint credential → mint API key | ids captured; secrets kept in vars | US1 / FR-004 |
| 4 | `onboard-reporting` | BFF: register `reporting-agent-<epoch>` → grant `reporting/*` → mint credential → mint API key | ids captured | US1 / FR-004 |
| 5 | `mcp-open-payments` | open persistent MCP stdio session in the broker pod, pre-bound to payments-agent key + credential secret; `initialize` handshake | session ready | US1 / FR-018 |
| 6 | `read-db-password` | MCP `agentkeeper_secret_get {path: payments/db-password}` | `isError=false`; base64 value decodes non-empty | US1 / FR-005 |
| 7 | `read-api-token` | MCP `agentkeeper_secret_get {path: payments/api-token}` | `isError=false`; value decodes non-empty | US1 / FR-005 |
| 8 | `denied-reporting` | MCP `agentkeeper_secret_get {path: reporting/quarterly-report-key}` | `isError=true`; error category `authorization_denied`; **no value** | US2 / FR-006 (narrated as **PASS**) |
| 9 | `audit-access-pair` | BFF `GET /api/audit/events` (window; `actor_id`=payments) | `secret.access`×(≥1 for each allowed path, success) **and** `secret.access.denied` (reporting, denied) present | US4 / FR-007, FR-021 |
| 10 | `revoke-key` | BFF `DELETE /api/users/{paymentsId}/api-keys/{keyId}` | `204`; key now revoked | US3 / FR-008 |
| 11 | `await-blocked` | poll (≤ `MCP_DEMO_REVOKE_WAIT_S`) the SAME MCP session: `agentkeeper_secret_get {path: payments/db-password}` until `isError=true` | error category `identity_invalid`; **no value**; observed within ~5s of revocation | US3 / FR-009, FR-011, FR-017, SC-004 (narrated as **PASS**) |
| 12 | `mcp-close-payments` | close MCP session stdin; graceful drain/exit | process exits 0/clean | — |
| 13 | `audit-revocation-pair` | BFF `GET /api/audit/events` (window) | `apikey.revoked` (session-manager) **and** `mcp.identity.revoked` (broker, `actor_id`=payments) present | US4 / FR-010, FR-021 |
| 14 | `summary` | print overall `✓ all steps complete` | exit 0 | SC-002 |

## Pass/fail semantics

- Steps 8 (`denied-reporting`) and 11 (`await-blocked`) are **expected-negative**
  outcomes: the tool returns `isError=true` and the script narrates them as **passing**
  (`✓`). If either instead returns a secret value, that is a **demo failure** (`✗`, exit
  1) — the authorization/revocation guarantee did not hold.
- Any allowed read (6, 7) returning `isError=true`, or any audit assertion (9, 13)
  finding no matching event within its poll budget, is a failure (exit 1).
- Bring-up/readiness failure (1) → early stop with a component diagnostic (edge case
  "Stack not ready").
- Any step exceeding its bound, or the overall `MCP_DEMO_TIMEOUT_S`, → exit 124.

## Edge-case handling (spec Edge Cases → scenario behaviour)

| Edge case | Scenario behaviour |
|-----------|--------------------|
| Stack not ready | Step 1 fails fast: names the not-Ready component + `next:` kubectl hint; does not proceed to steps that would fail confusingly. |
| Re-run without cleanup | Unique `displayName` suffixes + idempotent seeder ⇒ step 3/4 never 409; whole run repeatable (FR-016). |
| Revocation not yet propagated | Step 11 **polls** up to `MCP_DEMO_REVOKE_WAIT_S` for the blocked state before failing (does not assert instantly). |
| Missing/failed seeding | Step 2 (or the first read) surfaces `secret_not_found` mapped to a diagnostic pointing at the seed Job (reuses `example.sh` read-secret-404 style). |
| Overall timeout | `timeout ${MCP_DEMO_TIMEOUT_S}` wraps the run → exit 124 on any hang. |
| Partial failure mid-scenario | Every `✗` prints step name + truncated response + next-step hint. |

## Dashboard UI callouts (presenter-driven, not asserted)

At steps 9 and 13 the script prints a hint telling the presenter to open the Dashboard
**Audit** view and point the audience at the just-verified events (FR-021 / US4 AC3).
The automated path asserts against the BFF query only; it does **not** assert against the
rendered UI (spec Assumptions).
