# Contract: `make mcp-demo` Target

**Feature**: `033-mcp-secrets-demo` | **Service**: demo orchestration (Bash + Make)

The single presenter entrypoint (FR-001). One Make target invokes one orchestration
script that runs the entire scenario end-to-end. Modeled on the ratified
`make kind-example` / `make e2e-up` / `make e2e-smoke` target contracts
(`010-kind-up-dev`, `030-e2e-aggregation-overlay`).

## Target

```make
# mcp-demo — one-command MCP secret access + audit + revocation demo (033).
# Brings up the file-provider full platform under the demo overlay, seeds the
# 3 demo secrets, onboards the 2 demo agents, runs the allowed/denied MCP reads,
# asserts the audit trail via the Dashboard BFF, revokes the payments-agent key,
# and proves the retried read is blocked. NOT wired into `make all` (needs a live
# cluster, like test-kind / e2e-*).
mcp-demo:
	@$(MCP_DEMO_ENV) bash kind/scripts/mcp-demo.sh
```

Added to `.PHONY`. **Not** a dependency of `make all`.

## Inputs (environment variables — all defaulted, no args required)

| Variable | Default | Purpose |
|----------|---------|---------|
| `KIND_CLUSTER_NAME` | `agentkeeper` | kind cluster / kubectl context |
| `KB_NAMESPACE` | `agentkeeper` | namespace |
| `KIND_TIMEOUT` | `5m` | per-workload rollout budget (bring-up) |
| `E2E_PORT_DASHBOARD` | `8090` | host port for the dashboard entrypoint (BFF) |
| `KIND_PORT_SESSION` | `8082` | host port for session-manager (fallback path) |
| `KIND_PORT_AUDITOR` | `8088` | host port for client-auditor (audit query fallback) |
| `MCP_DEMO_REVALIDATION_INTERVAL` | `5s` | documents the demo overlay's broker interval (SC-004) |
| `MCP_DEMO_REVOKE_WAIT_S` | `15` | bounded poll budget for the blocked-state retry after revocation |
| `MCP_DEMO_TIMEOUT_S` | `900` | overall wall-clock budget for the whole run (bring-up + scenario) |
| `MCP_DEMO_SKIP_BRINGUP` | *(unset)* | when set, assume the stack is already up (dev inner-loop / test reuse) |

Presenter-facing fixture names (`payments-agent`, `reporting-agent`, the three secret
paths, and the `payments/*` / `reporting/*` patterns) are **fixed constants** in the
script; per-run uniqueness is achieved by suffixing `displayName`s (FR-016).

## Behaviour (ordered)

1. **Preflight** — verify `jq`, `curl`, `kubectl`, `kind`, `base64` present; verify the
   kind cluster exists (or bring it up, see step 2).
2. **Bring-up** (unless `MCP_DEMO_SKIP_BRINGUP`) — bring up the file-provider full
   platform under `deploy/kustomize/e2e/mcp-demo` (reuses the `e2e/file` composition +
   the demo revalidation overlay; research Decisions 1 & 4), then **gate on readiness**:
   all required pods Ready and the dashboard reachable (FR-002). Fail early with a
   component-named diagnostic otherwise.
3. **Scenario** — run the ordered steps defined in
   [mcp-demo-scenario-contract.md](./mcp-demo-scenario-contract.md).
4. **Summary** — print `mcp-demo: ✓ all steps complete (<elapsed>ms)` on success.

Teardown is **not** part of this target (spec Assumptions): the presenter runs
`make e2e-down` afterward.

## Exit codes (mirror `example.sh` / `smoke.sh`)

| Code | Meaning |
|------|---------|
| `0` | full scenario succeeded — every step passed as expected (incl. the denial and the block as *expected* outcomes) |
| `1` | a step failed / an assertion failed (unexpected HTTP status, missing field, missing audit event, block not observed within budget) |
| `2` | preflight failed (missing binary, cluster absent, dashboard/port-forward unreachable) |
| `64` | invalid provider/usage (defensive; the demo is file-only, FR-013) |
| `124` | overall wall-clock budget (`MCP_DEMO_TIMEOUT_S`) exceeded |

## Narration (FR-015 / SC-005)

Every step emits:
- start: `mcp-demo: ▶ <step> (<context>)`
- pass: `mcp-demo: ✓ <step> (<detail>)`
- fail: `mcp-demo: ✗ <step>: <reason>` then indented `response: <≤1KiB truncated body>`
  and `next: <diagnostic hint>` on stderr.

The **denied read** and the **post-revocation blocked read** are narrated as
**passing** steps (they are the intended demonstration, not failures) — see the
scenario contract.

## Idempotency (FR-016 / SC-003)

Re-running `make mcp-demo` immediately after a successful run MUST succeed again with no
manual cleanup: agent `displayName`s carry a unique per-run suffix; the seeder overwrites
seeds; onboarding creates fresh clients/keys each run.

## Security (secrets-never-logged)

The raw API key, credential secret, and MCP session token are held in shell variables
only and are NEVER written to stdout, stderr, or any file. When passed to the in-pod MCP
process they travel via `kubectl exec` environment (not printed); this /proc exposure is
acknowledged as acceptable for the DEV-only demo (matches the broker's own
`--caller-identity` guidance).
