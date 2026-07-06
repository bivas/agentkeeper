# `make mcp-demo` — MCP Secret Access, Audit Trail & Revocation Demo

The agentkeeper repo ships a one-command Kind demo that brings up the **full
platform** (dashboard + four backend services + Postgres) under the
`e2e/mcp-demo` overlay, seeds three path-scoped demo secrets, onboards two
MCP agents, proves allowed reads, path-scoped denial, live audit inspection,
API-key revocation, and post-revocation blocking — all narrated with pass/fail
lines suitable for a live presentation.

This document is the operator-facing companion to
[`specs/033-mcp-secrets-demo/quickstart.md`](../specs/033-mcp-secrets-demo/quickstart.md);
that file is the authoritative source for any version-controlled contract change.

For the broader file-provider platform walkthrough (without the MCP demo overlay),
see [`docs/e2e.md`](e2e.md). For the contributor-only four-service surface,
see [`docs/kind.md`](kind.md).

The demo is **file-provider only** (FR-013) — no OpenBao, no cert-manager.

---

## Table of contents

1. [Prerequisites](#1-prerequisites)
2. [One-command demo](#2-one-command-demo)
3. [Offline render gate](#3-offline-render-gate)
4. [Walk the full MCP demo](#4-walk-the-full-mcp-demo)
5. [Dashboard Audit view (presenter guidance)](#5-dashboard-audit-view-presenter-guidance)
6. [Troubleshooting matrix](#6-troubleshooting-matrix)
7. [Teardown](#7-teardown)
8. [Doc-parity clause](#8-doc-parity-clause)
9. [Automated tests](#9-automated-tests)

---

## 1. Prerequisites

| Tool | Minimum version | Notes |
|------|-----------------|-------|
| Docker (daemon running) | Engine ≥ 20.10 | macOS: ≥ 4 GiB VM memory (see [`docs/kind.md`](kind.md) §1) |
| `kind` | ≥ v0.20 | |
| `kubectl` | ≥ v1.29 | provides `exec` + `port-forward` |
| `kustomize` | v5.7.1 | via `make tools` |
| `bash` | ≥ 4 | macOS: `brew install bash` |
| `make`, `jq`, `curl`, `base64` | — | |

```bash
make tools   # one-time: pins kustomize and other dev tools into .cache/tools/bin
```

`make mcp-demo` runs a **preflight** check (verifies `jq`/`curl`/`kubectl`/`kind`/`base64`,
creates the Kind cluster if absent) before touching cluster state.

---

## 2. One-command demo

Run the full narrated scenario (bring-up through audit-revocation-pair) in a
single invocation:

```bash
make mcp-demo
```

**Expected**: exit `0` within `MCP_DEMO_TIMEOUT_S` (default 900s). The script
prints a `▶` line when each step starts and a `✓` line when it passes. The
**denied** read (`denied-reporting`) and the **post-revocation blocked** read
(`await-blocked`) are **passing** steps — they demonstrate the intended security
boundaries, not failures. Abridged output:

```text
mcp-demo: ▶ preflight
mcp-demo: ✓ preflight (cluster=agentkeeper binaries OK)
mcp-demo: ▶ bring-up (overlay=deploy/kustomize/e2e/mcp-demo)
mcp-demo: ✓ bring-up (all pods Ready, dashboard reachable)
mcp-demo: ▶ verify-seeds
mcp-demo: ✓ verify-seeds (3/3 demo secrets present)
mcp-demo: ▶ onboard-payments (displayName="payments-agent-…")
mcp-demo: ✓ onboard-payments (clientId=… pathRule=payments/*)
mcp-demo: ▶ onboard-reporting (displayName="reporting-agent-…")
mcp-demo: ✓ onboard-reporting (clientId=… pathRule=reporting/*)
mcp-demo: ▶ mcp-open-payments
mcp-demo: ✓ mcp-open-payments (session ready)
mcp-demo: ▶ read-db-password (path=payments/db-password)
mcp-demo: ✓ read-db-password (size=…)
mcp-demo: ▶ read-api-token (path=payments/api-token)
mcp-demo: ✓ read-api-token (size=…)
mcp-demo: ▶ denied-reporting (path=reporting/quarterly-report-key)
mcp-demo: ✓ denied-reporting (authorization_denied — expected)
mcp-demo: ▶ audit-access-pair (actor_id=…)
mcp-demo: ✓ audit-access-pair (A1=… A2=… A3=…)
mcp-demo: → presenter: open the Dashboard Audit view and look for secret.access …
mcp-demo: ▶ revoke-key (clientId=… keyId=…)
mcp-demo: ✓ revoke-key (204)
mcp-demo: ▶ await-blocked (path=payments/db-password poll≤15s)
mcp-demo: ✓ await-blocked (identity_invalid — expected, ~…s)
mcp-demo: ▶ mcp-close-payments
mcp-demo: ✓ mcp-close-payments (session closed)
mcp-demo: ▶ audit-revocation-pair (keyId=…)
mcp-demo: ✓ audit-revocation-pair (B1=… B2=…)
mcp-demo: → presenter: open the Dashboard Audit view and look for apikey.revoked …
mcp-demo: ✓ all steps complete (…ms)
```

Re-run immediately — it succeeds again with no cleanup (idempotent, SC-003):

```bash
make mcp-demo    # again → exit 0
```

Confirm every workload is healthy before presenting:

```bash
kubectl --context kind-agentkeeper -n agentkeeper get pods
```

**Expected**: all Deployments/StatefulSet pods `Running` (1/1); `job/secret-seeder`
`Completed`.

---

## 3. Offline render gate

No cluster required. Verifies the demo overlay renders cleanly, carries the
demo-only `identity.revalidation_interval: "5s"`, leaks no OpenBao/cert-manager
resources, and that demo seed doc-parity holds (SC-008):

```bash
bash kind/scripts/e2e/render-check.sh mcp-demo
```

**Expected**: exit 0; prints `render-check: deploy/kustomize/e2e/mcp-demo OK`.
The gate also confirms `deploy/kustomize/dev/kind/seeds.yaml` and
`examples/data/seeds.yaml` contain identical `payments/*` and `reporting/*`
entries.

Seed doc-parity spot-check (optional):

```bash
diff <(grep -A1 'path: payments/\|path: reporting/' deploy/kustomize/dev/kind/seeds.yaml) \
     <(grep -A1 'path: payments/\|path: reporting/' examples/data/seeds.yaml)
```

**Expected**: no diff.

---

## 4. Walk the full MCP demo

The canonical **executable** form of this walkthrough is
[`kind/scripts/mcp-demo.sh`](../kind/scripts/mcp-demo.sh) — run it with
`make mcp-demo`. The sections below are the explanatory companion: they name
each step, show the verification commands a presenter can run alongside the
script, and document the expected outcome. Any change to the step names or
sequence MUST be reflected in **both** places (FR-019).

The scenario threads a **single persistent MCP session** for the payments-agent
from `mcp-open-payments` through `await-blocked`. User stories map to step groups:

| User story | Steps | Kind system test |
|------------|-------|------------------|
| US1 — happy-path MCP reads | `mcp-open-payments` → `read-db-password` → `read-api-token` | `us1_mcp_demo_happy_path_test.go` |
| US2 — path-scoped denial | `denied-reporting` | `us2_mcp_demo_denial_test.go` |
| US3 — revocation → blocked | `revoke-key` → `await-blocked` → `mcp-close-payments` | `us3_mcp_demo_revocation_test.go` |
| US4 — audit trail | `audit-access-pair` → `audit-revocation-pair` | `us4_mcp_demo_audit_trail_test.go` |

### Step 0 — preflight

```bash
make mcp-demo 2>&1 | head -5
```

**Expected**: first lines include `mcp-demo: ✓ preflight`; exit code is not `2`
(preflight failure). If the Kind cluster does not exist, the script creates it
via `make kind-create`.

### Step 1 — bring-up

The script applies `deploy/kustomize/e2e/mcp-demo`, waits for ordered readiness,
and confirms the dashboard entrypoint responds on `E2E_PORT_DASHBOARD` (default
8090).

```bash
kubectl --context kind-agentkeeper -n agentkeeper get deploy,statefulset,job
```

**Expected**: `postgres` StatefulSet, six Deployments (`client-admin`,
`session-manager`, `client-auditor`, `secret-broker`, `dashboard-api`,
`dashboard-web`), and `job/secret-seeder` all present in namespace
`agentkeeper`.

To bring up the stack manually (without running the full demo):

```bash
make kind-create && make kind-build && make kind-load
kubectl --context kind-agentkeeper apply -k deploy/kustomize/e2e/mcp-demo
bash kind/scripts/wait.sh
```

**Expected**: `kind-wait` exits 0; all core pods Ready.

### Step 2 — verify-seeds

Three demo secrets are pre-seeded by `job/secret-seeder`:

| Path | Demo value |
|------|------------|
| `payments/db-password` | `demo-payments-db-password` |
| `payments/api-token` | `demo-payments-api-token` |
| `reporting/quarterly-report-key` | `demo-reporting-quarterly-report-key` |

```bash
kubectl --context kind-agentkeeper -n agentkeeper get job/secret-seeder \
  -o jsonpath='{.status.conditions[?(@.type=="Complete")].status}{"\n"}'
```

**Expected**: `True`.

```bash
for p in payments/db-password payments/api-token reporting/quarterly-report-key; do
  kubectl --context kind-agentkeeper -n agentkeeper exec deploy/secret-broker -- \
    test -f "/var/lib/agentkeeper/secrets/${p}" && echo "OK ${p}" || echo "MISSING ${p}"
done
```

**Expected**: three `OK` lines.

### Steps 3–4 — onboard-payments / onboard-reporting

The script onboards two agents through the Dashboard BFF (`POST /api/users` →
path-rules → credentials → api-keys) with unique per-run `displayName` suffixes.

**Expected** (from `make mcp-demo` output): two `✓ onboard-*` lines with
`clientId=…` and `pathRule=payments/*` / `pathRule=reporting/*`.

### Step 5 — mcp-open-payments (US1)

Opens a persistent MCP stdio session into `deploy/secret-broker` bound to the
payments-agent API key and credential secret.

**Expected**: `mcp-demo: ✓ mcp-open-payments (session ready)`.

### Steps 6–7 — read-db-password / read-api-token (US1)

Allowed MCP reads on the payments-agent session.

**Expected**:

```text
mcp-demo: ✓ read-db-password (size=25)
mcp-demo: ✓ read-api-token (size=23)
```

(size numbers reflect the demo placeholder string lengths; any positive integer
is acceptable.)

### Step 8 — denied-reporting (US2)

On the **same** payments MCP session, requests `reporting/quarterly-report-key`.

**Expected**: `mcp-demo: ✓ denied-reporting (authorization_denied — expected)`.
This is a **passing** step — the payments-agent must **not** receive the
reporting secret.

> **Presenter — Dashboard UI (denial)**: Open the Operator Dashboard in your
> browser at `http://localhost:8090/` (the script starts a port-forward
> automatically). Navigate to the **Audit** tab. Filter or search for action
> `secret.access.denied` with target `reporting/quarterly-report-key`. Point the
> audience at the denied event — it proves the path rule blocked cross-scope
> access. (The script verifies this programmatically in the next step.)

### Step 9 — audit-access-pair (US4)

Polls `GET /api/audit/events` through the dashboard BFF for three events (A1/A2/A3).

```bash
# Start a dashboard port-forward if make mcp-demo has already exited (§5):
kubectl --context kind-agentkeeper -n agentkeeper port-forward svc/dashboard-web 8090:8080 &
# With the dashboard reachable on port 8090:
START=$(date -u -v-5M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '-5 min' +%Y-%m-%dT%H:%M:%SZ)
END=$(date -u -v+5M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+5 min' +%Y-%m-%dT%H:%M:%SZ)
curl -fsS "http://localhost:8090/api/audit/events?start=${START}&end=${END}&action=secret.access.denied&target_id=reporting/quarterly-report-key" | jq '.items | length'
```

**Expected**: `≥ 1` (denial event present). The script prints
`mcp-demo: ✓ audit-access-pair (A1=… A2=… A3=…)` when all three assertion
classes match.

> **Presenter — Dashboard UI (access + denial audit)**: In the **Audit** tab,
> show the audience:
>
> 1. Two `secret.access` / **success** events for `payments/db-password` and
>    `payments/api-token` (allowed reads).
> 2. One `secret.access.denied` / **denied** event for
>    `reporting/quarterly-report-key` (authorization boundary).
>
> Each row should carry a non-empty **correlation ID** — use it to tie the MCP
> tool call back to the audit record.

### Step 10 — revoke-key (US3)

Revokes the payments-agent API key via BFF `DELETE /api/users/{id}/api-keys/{keyId}`.

**Expected**: `mcp-demo: ✓ revoke-key (204)`.

### Step 11 — await-blocked (US3)

Retries `payments/db-password` on the **same** MCP session. Within
`MCP_DEMO_REVOKE_WAIT_S` (default 30s) and the demo-only
`identity.revalidation_interval: "5s"`, the read must fail with
`identity_invalid`. Each poll iteration uses a short (3s) per-read timeout so
a single CPU-starved read does not falsely trip the outer budget; a per-read
timeout is treated as "keep polling", not a failure.

**Expected**: `mcp-demo: ✓ await-blocked (identity_invalid — expected, ~…s)`.
This is a **passing** step — the revoked key must no longer authorize reads.

> **Presenter — Dashboard UI (blocked read)**: The blocked MCP retry itself may
> not emit a separate audit row in all builds; narrate the **live MCP failure**
> (`identity_invalid`) as the enforcement proof. The revocation audit events
> appear in the next step.

Confirm the demo interval is overlay-scoped (SC-007):

```bash
.cache/tools/bin/kustomize build deploy/kustomize/e2e/mcp-demo | grep -A2 'revalidation_interval'
grep revalidation_interval deploy/kustomize/dev/kind/configs/secret-broker-config.yaml
```

**Expected**: demo overlay shows `"5s"`; base dev/kind config shows `"60s"`.

### Step 12 — mcp-close-payments

Gracefully closes the MCP stdio session so the async audit emitter drains.

**Expected**: `mcp-demo: ✓ mcp-close-payments (session closed)`.

### Step 13 — audit-revocation-pair (US4)

Polls for B1 (`apikey.revoked` / session-manager) and B2
(`mcp.identity.revoked` / secret-broker).

**Expected**: `mcp-demo: ✓ audit-revocation-pair (B1=… B2=…)`.

> **Presenter — Dashboard UI (revocation audit)**: Return to the **Audit** tab.
> Show:
>
> 1. `apikey.revoked` from **session-manager** (operator revoked the API key).
> 2. `mcp.identity.revoked` from **secret-broker** with the payments-agent as
>    `actor_id` (broker invalidated the MCP session identity).
>
> These two events close the story: revocation in the control plane → enforced
> block on the next MCP read.

### Re-run on an already-up cluster

When the stack is already healthy, skip bring-up to iterate faster (avoids a
full image rebuild on every run):

```bash
MCP_DEMO_SKIP_BRINGUP=1 make mcp-demo
```

**Expected**: exit 0; `bring-up` step prints `skipped (MCP_DEMO_SKIP_BRINGUP set)`.

If `verify-seeds` fails because `job/secret-seeder` is missing, re-apply the
overlay first (see [Step 1](#step-1--bring-up)) — `MCP_DEMO_SKIP_BRINGUP` does
not recreate the seed Job.

---

## 5. Dashboard Audit view (presenter guidance)

The demo starts a dashboard port-forward on `http://localhost:8090/` (override
with `E2E_PORT_DASHBOARD`). If you need a standalone forward:

```bash
kubectl --context kind-agentkeeper -n agentkeeper port-forward svc/dashboard-web 8090:8080 &
```

Open the SPA root, then click **Audit** in the navigation sidebar.

| Moment in the demo | What to show in Audit view |
|--------------------|----------------------------|
| After `denied-reporting` | `secret.access.denied` / target `reporting/quarterly-report-key` |
| After `audit-access-pair` | `secret.access` success ×2 (`payments/db-password`, `payments/api-token`) plus the denial above |
| After `revoke-key` + `await-blocked` | Narrate the live `identity_invalid` MCP response |
| After `audit-revocation-pair` | `apikey.revoked` (session-manager) + `mcp.identity.revoked` (secret-broker) |

Use the time-range picker (last 5 minutes) if the table is noisy from prior runs.

---

## 6. Troubleshooting matrix

When `make mcp-demo` fails, the script prints a `✗` line with a reason and an
optional `next:` diagnostic command.

| Symptom | Cause | First step |
|---------|-------|------------|
| exit `2`, `preflight: … not found` | Missing host binary | Install the named tool; run `make tools` for kustomize |
| exit `2`, `preflight: … unreachable` | Port-forward not up (`MCP_DEMO_SKIP_BRINGUP`) | Run full `make mcp-demo` (without skip) or `make e2e-up` first |
| `bring-up` failed | Image not loaded, overlay missing, or pod not Ready | `kubectl --context kind-agentkeeper -n agentkeeper get pods`; `make kind-build && make kind-load` |
| `verify-seeds` / `secret-seeder Job not Complete` | Seed Job failed, still running, or deleted (e.g. after a regression test) | `kubectl --context kind-agentkeeper -n agentkeeper logs job/secret-seeder`; if the Job is missing, re-apply the overlay per [§4 Step 1](#step-1--bring-up) (`kubectl apply -k deploy/kustomize/e2e/mcp-demo && bash kind/scripts/wait.sh`) |
| `verify-seeds` / `demo secret(s) missing` | Stale PVC or seeds file drift | Re-apply overlay: `kubectl apply -k deploy/kustomize/e2e/mcp-demo`; check `deploy/kustomize/dev/kind/seeds.yaml` |
| `read-*` / `isError=true error=secret_not_found` | Secret not on broker PVC | Same as seed-job failure — inspect seeder logs |
| `denied-reporting` failed (not `authorization_denied`) | Path rules mis-applied | Confirm `onboard-payments` scoped `payments/*` only |
| `await-blocked` timeout | Revalidation interval not applied, or a genuinely slow/CPU-starved host | Check the `✗` diagnostic's `elapsed=`/`last_is_error=`/`last_error=` fields; then `kustomize build deploy/kustomize/e2e/mcp-demo \| grep revalidation_interval` → expect `"5s"` |
| `audit-*-pair` / HTTP 502 | Auditor unreachable through BFF | `kubectl --context kind-agentkeeper -n agentkeeper get pods -l app=client-auditor` |
| exit `124` | Overall wall-clock budget exceeded | Re-run; increase `MCP_DEMO_TIMEOUT_S` if the host is slow |

---

## 7. Teardown

```bash
make e2e-down    # alias to make kind-down; idempotent
```

Deletes the `agentkeeper` Kind cluster. To verify:

```bash
kind get clusters | grep -qx agentkeeper && echo "STILL THERE" || echo "GONE"
```

---

## 8. Doc-parity clause

The canonical executable walkthrough is [`kind/scripts/mcp-demo.sh`](../kind/scripts/mcp-demo.sh)
(`make mcp-demo`). This document MUST stay aligned with:

- Step names and order in `kind/scripts/mcp-demo.sh`
- Demo seed entries in `deploy/kustomize/dev/kind/seeds.yaml` **and**
  `examples/data/seeds.yaml` (SC-008)
- [`specs/033-mcp-secrets-demo/contracts/mcp-demo-scenario-contract.md`](../specs/033-mcp-secrets-demo/contracts/mcp-demo-scenario-contract.md)

When you change any of the above, update **both** the script and this document.

---

## 9. Automated tests

Per-story kind system tests (`//go:build kind`) cover US1–US5:

| Test file | Covers |
|-----------|--------|
| `tests/system/kind/us1_mcp_demo_happy_path_test.go` | US1 — allowed MCP reads + idempotency |
| `tests/system/kind/us2_mcp_demo_denial_test.go` | US2 — `authorization_denied` as passing step |
| `tests/system/kind/us3_mcp_demo_revocation_test.go` | US3 — `identity_invalid` within revalidation window + SC-007 |
| `tests/system/kind/us4_mcp_demo_audit_trail_test.go` | US4 — A1/A2/A3 + B1/B2 audit assertions |
| `tests/system/kind/us5_mcp_demo_doc_parity_test.go` | US5 — seed doc-parity + this document's cross-references |

```bash
make test-kind
# or a subset:
go test -tags kind ./tests/system/kind/... -run 'TestUS1MCPDemo|TestUS2MCPDemo|TestUS3MCPDemo|TestUS4MCPDemo|TestUS5MCPDemo' -v
```

**Recommended for CI / gating on this feature specifically:** prefer the
targeted invocation below over the full `make test-kind`. The full target
also runs pre-existing, unrelated kind-tagged tests (OpenBao + Calico
NetworkPolicy suites from other features, e.g. `TestE2EUS3_OpenBaoBringUpAndSmoke`,
`TestE2EUS4_NetworkPolicyMatrix/openbao`, `TestDashboardUS3_NetworkPolicyEnforcement`)
that are slow, install Calico, and can consume the package's 40-minute test
timeout budget before this feature's own tests get a chance to run:

```bash
go test -tags kind -run MCPDemo ./tests/system/kind/
```

Opt-in — not wired into `make test` / `make all`.
