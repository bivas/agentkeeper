# Quickstart: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Feature**: `033-mcp-secrets-demo` | **Spec**: [spec.md](./spec.md) |
**Contracts**: [`contracts/`](./contracts)

A runnable validation guide that proves the feature works end-to-end. Detailed step
semantics live in the contracts; this guide is how you run and verify the scenario.
Once implemented, `docs/mcp-demo.md` will be the presenter-facing companion (FR-019).

---

## Prerequisites

| Tool | Minimum | Notes |
|------|---------|-------|
| Docker (running) | Engine ≥ 20.10 | macOS: ≥ 4 GiB VM memory (see `docs/kind.md`) |
| `kind` | ≥ v0.20 | |
| `kubectl` | ≥ v1.29 | provides `exec` + `port-forward` |
| `kustomize` | v5.7.1 | `make tools` |
| `bash` | ≥ 4 | macOS: `brew install bash` |
| `make`, `jq`, `curl`, `base64` | — | |

```bash
make tools   # one-time: pins kustomize + dev tools into .cache/tools/bin
```

The demo is **file-provider only** (FR-013) — no OpenBao, no cert-manager.

---

## Run the whole demo (one command — FR-001)

```bash
make mcp-demo
```

**Expected**: exit `0` within `MCP_DEMO_TIMEOUT_S` (default 900s). Prints a `▶`/`✓`
line per step; the **denied** read and the **post-revocation blocked** read are shown as
**passing** steps (they are the intended demonstration). Abridged output:

```text
mcp-demo: ✓ preflight (cluster=agentkeeper binaries OK)
mcp-demo: ✓ bring-up (all pods Ready, dashboard reachable)
mcp-demo: ✓ verify-seeds (3/3 demo secrets present)
mcp-demo: ✓ onboard-payments (clientId=… pathRule=payments/*)
mcp-demo: ✓ onboard-reporting (clientId=… pathRule=reporting/*)
mcp-demo: ✓ mcp-open-payments (session ready)
mcp-demo: ✓ read-db-password (size=…)
mcp-demo: ✓ read-api-token (size=…)
mcp-demo: ✓ denied-reporting (authorization_denied — expected)
mcp-demo: ✓ audit-access-pair (A1=… A2=… A3=…)
mcp-demo: ✓ revoke-key (204)
mcp-demo: ✓ await-blocked (identity_invalid — expected, ~5s)
mcp-demo: ✓ mcp-close-payments (session closed)
mcp-demo: ✓ audit-revocation-pair (B1=… B2=…)
mcp-demo: ✓ all steps complete (…ms)
```

Re-run immediately — it succeeds again with no cleanup (idempotent, SC-003):

```bash
make mcp-demo    # again → exit 0
```

Teardown (reuses the existing target — spec Assumptions):

```bash
make e2e-down
```

---

## Validation scenarios (map to Success Criteria)

### SC-001 / SC-002 — single command, every step auto-verified

`make mcp-demo` runs bring-up → seeding → onboarding → allowed reads → denied read →
audit inspection → revocation → blocked read → closing audit with **no** manual steps
between, and exits `0` **only** if every step passed as expected. See
[mcp-demo-scenario-contract.md](./contracts/mcp-demo-scenario-contract.md).

### US1 / FR-005 — happy-path MCP secret access (allowed)

The payments-agent reads both `payments/db-password` and `payments/api-token` over MCP
against the **live in-cluster broker** (exec'd `secret-broker --mode mcp`;
[mcp-stdio-contract.md](./contracts/mcp-stdio-contract.md)). Both return decodable
values.

### US2 / FR-006 — path-scoped denial

The payments-agent's MCP `agentkeeper_secret_get {path: reporting/quarterly-report-key}`
returns `isError=true` / `authorization_denied` with **no value** — narrated as a
passing step. Manual check of the denial audit event:

```bash
# with the demo's port-forward up (or start your own to dashboard-web:8080)
START=$(date -u -v-5M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '-5 min' +%Y-%m-%dT%H:%M:%SZ)
END=$(date -u -v+5M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+5 min' +%Y-%m-%dT%H:%M:%SZ)
curl -fsS "http://localhost:8090/api/audit/events?start=${START}&end=${END}&action=secret.access.denied&target_id=reporting/quarterly-report-key" | jq '.items | length'
# → ≥ 1
```

### US3 / FR-009, FR-011, SC-004 — revocation → blocked within ~5s

After a successful `payments/db-password` read, the demo revokes the payments-agent's
API key (BFF `DELETE …/api-keys/{keyId}`), then retries the **same** MCP read on the
**same** session; within ~5s (the demo-only `identity.revalidation_interval: "5s"`) it
returns `identity_invalid` with no value. Confirm the interval is demo-scoped:

```bash
# demo overlay carries 5s ...
kustomize build deploy/kustomize/e2e/mcp-demo | grep -A2 'revalidation_interval'
# → identity.revalidation_interval: "5s"

# ... while the base default is unchanged (SC-007)
grep revalidation_interval deploy/kustomize/dev/kind/configs/secret-broker-config.yaml
# → revalidation_interval: "60s"
```

### US4 / FR-007, FR-010, FR-021 — audit trail via the Dashboard

All four moments (success, denial, revocation, blocked) are queryable through
`GET /api/audit/events` (BFF) and visible in the Dashboard **Audit** view. Assertions:
[audit-verification-contract.md](./contracts/audit-verification-contract.md). The demo
prints where to look in the UI at the audit and revocation steps.

### US5 / FR-019, FR-020, SC-006, SC-008 — presenter doc + seed parity

- Follow `docs/mcp-demo.md` (once written) to run and narrate the scenario unaided.
- Seed doc-parity:

```bash
diff <(yq '.seeds[] | select(.path|test("^payments/|^reporting/"))' deploy/kustomize/dev/kind/seeds.yaml) \
     <(yq '.seeds[] | select(.path|test("^payments/|^reporting/"))' examples/data/seeds.yaml)
# → no diff (identical demo entries) — SC-008
```

---

## Offline render gate (no cluster required)

```bash
kustomize build deploy/kustomize/e2e/mcp-demo >/dev/null && echo "mcp-demo overlay renders OK"
```

**Expected**: exit 0; renders postgres + four services + `dashboard-api` +
`dashboard-web` + `secret-seeder` Job; broker config carries
`revalidation_interval: "5s"`; **no** OpenBao/cert-manager resources. See
[demo-overlay-contract.md](./contracts/demo-overlay-contract.md).

---

## Automated system test (kind)

```bash
make test-kind      # runs tests/system/kind/*_test.go (//go:build kind), incl. us1_mcp_demo_happy_path_test.go … us5_mcp_demo_doc_parity_test.go
```

The `033` kind test drives `make mcp-demo` (or its steps) against a live cluster and
asserts the scenario outcomes (US1–US4): allowed reads succeed, the reporting read is
denied, the revoked read is blocked within the revalidation window, and the four audit
event classes are present via the BFF query. Opt-in — not wired into `make test` /
`make test-system` / `make all`.

---

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | full scenario passed (incl. expected denial + expected block) |
| `1` | a step or assertion failed |
| `2` | preflight failed (missing binary / cluster / unreachable dashboard) |
| `124` | overall wall-clock budget exceeded |

Tokens, credential secrets, and raw API keys are held in shell variables only and are
never printed (security clause).
