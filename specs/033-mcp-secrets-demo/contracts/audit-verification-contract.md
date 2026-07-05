# Contract: Audit-Trail Verification via the Dashboard BFF

**Feature**: `033-mcp-secrets-demo` | **Interface**: `GET /api/audit/events`
(dashboard entrypoint → `dashboard-api` BFF → `client-auditor` `GET /v1/events`)

Defines the programmatic audit assertions the demo makes (FR-007, FR-010, FR-021). The
BFF read path is reused **unchanged** from `025-bff-audit`
([contract](../../025-bff-audit/contracts/bff-audit-api.md)); the downstream filter/response
shapes are `016-events-query-endpoint`. This contract only pins **which events the demo
asserts and how it matches them**.

## Query shape

```
GET http://localhost:${E2E_PORT_DASHBOARD}/api/audit/events
      ?start=<RFC3339>&end=<RFC3339>
      [&actor_id=<clientId>] [&action=<action>] [&target_id=<path|keyId>]
      [&result_status=<success|denied|error|revoked>] [&source_service=<svc>]
```

- `start`/`end` are **required** (window `end - start ≤ 7 days`); the demo uses a window
  bracketing the run (`now-2m` .. `now+2m`, as `smoke.sh` does).
- Filters are relayed verbatim to the auditor; response `items[]` carry the full event
  shape (`action`, `actor`, `target`, `result`, `source`, `correlationId`, `timestamp`).
- The demo **polls** each assertion up to a bounded budget (the audit write path is
  async/best-effort) before failing — mirrors `smoke.sh`'s `assert-audit-pair` loop.
- Requests carry dev-operator identity headers (or rely on the e2e/file
  `operator.dev.enabled=true` fallback); the audit read endpoints emit no audit event
  of their own (FR-007 of #025 — no audit-of-audit).

## Assertion A — allowed + denied access (scenario step 9; FR-007 / FR-021)

Query with `actor_id=<payments client_id>` and assert **all** of:

| Assert | `action` | `source.service` | `result.status` | `target.id` |
|--------|----------|------------------|-----------------|-------------|
| A1 | `secret.access` | `secret-broker` | `success` | `payments/db-password` |
| A2 | `secret.access` | `secret-broker` | `success` | `payments/api-token` |
| A3 | `secret.access.denied` | `secret-broker` | `denied` | `reporting/quarterly-report-key` |

`jq` predicate (illustrative, A3):

```jq
[.items[]? | select(.source.service=="secret-broker"
                     and .action=="secret.access.denied"
                     and .target.id=="reporting/quarterly-report-key"
                     and .result.status=="denied")] | length > 0
```

Each asserted event carries a `correlationId` (auditor-assigned per event) — its
presence satisfies "each carrying a correlation identifier" (FR-007). The demo correlates
by `actor_id` + `action` + `target_id` + `result_status`, **not** by a demo-supplied id
(the MCP tool mints its own per-request id).

## Assertion B — revocation + blocked attempt (scenario step 13; FR-010 / FR-021)

Query the same window and assert **both**:

| Assert | `action` | `source.service` | `result.status` | match |
|--------|----------|------------------|-----------------|-------|
| B1 | `apikey.revoked` | `session-manager` | success | `target.type=api_key`, `target.id=<revoked key id>` |
| B2 | `mcp.identity.revoked` | `secret-broker` | `revoked` | `actor_id=<payments client_id>` |

- **B1** is the operator revocation action (session-manager) — the "revocation event."
- **B2** is the broker's revalidation loop detecting the revoked key — the audit
  evidence of the "subsequent failed access attempt." A blocked MCP `tools/call` emits
  **no** `secret.access.*` event (the handler short-circuits on `identity_invalid`
  before `svc.Access`), so `mcp.identity.revoked` is the canonical blocked-state signal
  (research Decision 5; data-model E4 nuance). It is emitted **once** on the degrade
  transition — hence the graceful MCP session close (mcp-stdio-contract) is required so
  the async emitter drains it before assertion B runs.

## Failure semantics

- Any of A1–A3 or B1–B2 not found within the poll budget ⇒ **step fails** (exit 1) with
  the failing assertion named and the last auditor response body truncated in the `✗`
  diagnostic.
- Auditor unreachable through the BFF ⇒ BFF relays `502 upstream_unavailable`; the demo
  reports it as a preflight/step failure with a `next:` hint.

## Presenter UI parity (FR-021 / US4 AC3, not asserted)

After each assertion block the script prints where to look in the Dashboard **Audit**
view so the presenter can show the audience the same events. The rendered UI is a
human-verified step; the automated harness asserts only against the BFF query
(spec Assumptions).
