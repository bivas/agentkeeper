# Implementation Plan: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Branch**: `033-mcp-secrets-demo` | **Date**: 2026-07-05 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/033-mcp-secrets-demo/spec.md` (GitHub issue #44; closes the loop on the Operator Dashboard epic #16)

## Summary

Deliver a **one-command, fully-narrated demo** that proves the complete agentkeeper
flow end-to-end on a real kind cluster: bring up the file-provider full platform
(Postgres + four services + Operator Dashboard), seed three demo secrets across two
domains, onboard two agents through the real Dashboard-BFF onboarding flow, retrieve
secrets over the **MCP interface against the live in-cluster broker**, show a
**path-scoped authorization denial**, **revoke** an agent's API key and prove the
previously-working access is **now blocked**, and surface the whole story (success,
denial, revocation, blocked attempt) in the **audit trail via the Dashboard's audit
interface**.

**Technical approach** (from [research.md](./research.md)): this is an
**orchestration + narration** feature — **no service application code and no
secret-provider behaviour changes**. It reuses the shipped `030-e2e-aggregation-overlay`
`e2e/file` bring-up, the `007-caller-identity` broker MCP mode + revalidation loop, the
`012-kind-poc-demo` `secret-seeder`, and the `025-bff-audit` read path. The net-new
deliverables are: (1) a single `make mcp-demo` target + `kind/scripts/mcp-demo.sh`
orchestrator (with an MCP stdio helper lib) that follows the established
`example.sh`/`smoke.sh` narration and JSON-helper conventions; (2) a thin
`deploy/kustomize/e2e/mcp-demo/` overlay that adds exactly one delta — a
demo-only `identity.revalidation_interval: "5s"` merge on the broker config
(FR-011/FR-012); (3) three demo seeds added to the canonical seed source and mirrored
to the reference copy (doc-parity); (4) a presenter walkthrough doc; and (5) five
`//go:build kind` system tests, one per user story (US1–US5), covering the scenario.
Secret retrieval is driven by
**exec'ing a persistent `secret-broker --mode mcp` stdio session inside the running
broker pod**, pre-bound to each agent's API key, so revocation is observed live as the
revalidation loop degrades the identity to `identity_invalid`.

## Technical Context

**Language/Version**: **No new application language.** Go 1.26+ (per `go.mod`) is used
only for five `//go:build kind` system tests (`tests/system/kind/`, one per user story)
mirroring the existing `us*_e2e_*_test.go` files, and any tiny smoke helper. Primary
deliverables are **Bash
orchestration + one thin Kustomize overlay + one Make target + a Markdown walkthrough +
seed-YAML additions**.

**Primary Dependencies**: `kubectl` ≥ v1.29 (exec + port-forward), `kind` ≥ v0.20,
Kustomize `v5.7.1` (pinned in `Makefile`), GNU `make`, `bash` ≥ 4, `jq`, `curl`,
`base64`/coreutils. Reuses in-repo capabilities verbatim: secret-broker **MCP mode** and
the caller-identity **revalidation loop** (`007-caller-identity`), the `secret-seeder`
file-provider AES-GCM codec (`004`/`012`), the Dashboard **BFF** users/api-keys mutation
+ audit read endpoints (`022`–`026`, `025-bff-audit`), and the `e2e/file` overlay +
`e2e-*` orchestration (`030`). **No new Go module dependencies.**

**Storage**: **No new persistent data model.** Reuses the in-cluster Postgres
(`postgres:18-alpine` StatefulSet, DEV-only) used by the services and the
`secret-broker-secrets` PVC (encrypted file secrets). The three demo secrets are added
to the existing `deploy/kustomize/dev/kind/seeds.yaml` seed source and seeded by the
existing `secret-seeder` Job (encrypted at rest).

**Testing**: (1) an **offline render gate** — `kustomize build deploy/kustomize/e2e/mcp-demo`
exits 0 and asserts the broker config merge (`revalidation_interval: 5s`) and no
production-default leakage, mirroring `render-check.sh`; (2) **five `//go:build kind`
system tests** (`make test-kind`), one per user story — US1 (happy-path allowed reads +
idempotency), US2 (path-scoped denial), US3 (revoke → blocked within the shortened
revalidation window + production-default non-leakage), US4 (audit-trail access/denial/
revocation assertions via the BFF), and US5 (seed doc-parity + walkthrough-doc
discoverability) — satisfying Constitution Principle I's per-story system-test
requirement; (3) the **`make mcp-demo` script itself** is the executable acceptance
harness (per-step `✓`/`✗`, overall pass/fail, SC-002). Any new Go helper is unit-tested
first.

**Target Platform**: local `kind` Kubernetes cluster (single node), single replica per
workload. Not targeting cloud/production environments (out of scope).

**Project Type**: Demo / orchestration feature — Bash + Make + one Kustomize overlay +
docs + five kind system tests (one per user story). No web/mobile/library app structure.

**Performance Goals**: single-command run bounded by an overall wall-clock budget
(`MCP_DEMO_TIMEOUT_S`; `timeout` → exit `124`, mirroring `example.sh`); bring-up reaches
readiness within `KIND_TIMEOUT` (default 5m); the **revoke-to-blocked transition is
observable within ~5s** of revocation (SC-004) via the demo-only shortened
`identity.revalidation_interval`. Not latency/throughput-bound.

**Constraints**: file-provider only, **no OpenBao variant** (FR-013); **no new broker
secret-write API** — seeds only via the existing `secret-seeder` (FR-014); the shortened
revalidation interval + any demo tuning live **only in the demo overlay**, leaving
production defaults untouched (FR-011/FR-012/SC-007); MCP calls run against the **live
in-cluster broker via exec** (FR-018); **idempotent** re-runs with no manual cleanup
(FR-016/SC-003); seed **doc-parity** maintained (FR-020/SC-008); reuse the existing
bring-up and teardown surfaces; **secrets/tokens are never logged**.

**Scale/Scope**: one namespace (`agentkeeper`), ~7–8 **reused** workloads (dashboard-web
+ dashboard-api + 4 services + postgres + secret-seeder Job), 3 demo secrets, 2 demo
agents, 1 Make target, 1 orchestration script (+ MCP stdio helper lib), 1 thin overlay,
1 walkthrough doc, 5 kind system tests (one per user story). Single replica; no
HA/autoscaling.

## Constitution Check

*GATE: evaluated before Phase 0 and re-evaluated after Phase 1 design. Constitution v1.0.0.*

| Principle | Assessment | Verdict |
|-----------|------------|---------|
| **I. Test-First Delivery** | No new Go domain logic ⇒ the "unit-test-before-code" mandate is satisfied vacuously for the (essentially absent) production Go. The literal per-user-story MUST is honoured directly: **tasks.md carries one dedicated `//go:build kind` system test per user story** (US1 T019, US2 T022, US3 T027, US4 T032, US5 T036), each living inside its own story's phase — none are lumped into Polish. US5's test additionally covers the automatable half of SC-008 (seed doc-parity) and doc discoverability, with a human fresh-reader dry run (T037) covering the non-automatable half of SC-006. Plus an offline render gate for the overlay. The narrated `make mcp-demo` script is itself an executable pass/fail harness (SC-002). Any tiny Go helper is unit-first. | **PASS** (literal per-story requirement met, not just shape-justified) |
| **II. Simple, Production-Grade Design** | Maximal reuse: bring-up = existing `e2e/file`; MCP = existing broker mode; seeding = existing Job; audit = existing BFF read path. The only net-new artifacts are one orchestration script (+ helper), a **one-key** config-merge overlay, three seed lines, a doc, and one test. No speculative abstraction; no new services, binaries, APIs, or data model. | **PASS** |
| **III. Explicit Layer Boundaries** | No application code touched; the concern is isolated in the `kind/scripts/mcp-demo*` orchestration + `deploy/kustomize/e2e/mcp-demo/` overlay, kept separate from the frozen `kind-*`/`e2e-*` service bases. Business rules (authz, identity revalidation, audit) stay in their owning services; the demo only *drives* their public transports (BFF HTTP, broker MCP stdio, auditor query). | **PASS** |
| **IV. Interface-Driven Composition** | No new code interfaces. The demo composes existing, stable seams verbatim: the MCP `agentkeeper_secret_get` tool contract (#007), the caller-identity `IdentitySource` revalidation behaviour (#007), the BFF users/api-keys/audit HTTP contracts (#023/#025), and the deployment-time provider/overlay selection (#030). | **PASS** |
| **V. Security, Errors, Observability** | Security is the *subject* of the demo, not an afterthought: it proves **path-scoped authorization** (allow + explicit deny), **revocation enforcement** (revoke → blocked within ~5s), and encrypt-at-rest seeding; the raw API key, credential secret, and session token are **never** written to stdout/stderr/files (reuses `example.sh`'s rule + the broker's built-in key redaction). The demo-only revalidation override is isolated to the overlay so production defaults are unchanged (FR-012/SC-007). Errors: bring-up fails loudly if any pod is not Ready / dashboard unreachable; every step emits an actionable `✗ <step>: <reason>` + `response:` + `next:` block; an overall `timeout` bounds hangs (exit 124); the post-revocation retry polls a **bounded** window before failing. Observability: the audit trail **is** the payoff — verified programmatically through the Dashboard BFF audit query and shown visually in the UI. | **PASS** |

**Technical Standards**: Go latest / `make` build system / Kustomize pinned — honoured.
The new `mcp-demo` target is added to `.PHONY` and kept **out of `make all`** (it needs a
live cluster, exactly like `test-kind` and the `e2e-*` targets). The scenario is
Kubernetes-native by construction (runs on kind). No changes to the existing
`make kustomize-check` golden gate (the new overlay gets its own render assertion).
**No gate violations. Complexity Tracking is empty.**

### Post-Design Re-Check (after Phase 1)

Re-evaluated after `research.md`, `data-model.md`, `contracts/`, and `quickstart.md`. The
Phase 1 design **introduces no new violations**:

- Design stayed within **reuse-existing-artifacts**: bring-up overlay composes
  `e2e/file`; onboarding/revocation use existing BFF endpoints; MCP uses the shipped
  broker mode; seeding uses the shipped Job — no re-authoring (II).
- The only net-new code path is the **bash MCP stdio driver** (Decision 2); it is
  covered by the per-story kind system tests (tasks.md T019/T022/T027/T032/T036) and
  driven entirely over the existing, unchanged MCP JSON-RPC contract — no new Go
  interface or domain rule emerges (III/IV remain N/A for new code; I's literal
  per-story system-test requirement is satisfied by the five dedicated tests).
- Contracts pin **loud-failure** semantics (preflight → 2, step/assertion → 1, overall
  timeout → 124, not-ready → early diagnostic) and the **secrets-never-logged** rule,
  satisfying the "no silent failure / security-first" mandate (V).
- The demo-only `revalidation_interval: 5s` is confined to the overlay's broker config
  merge; production defaults and the frozen service bases are untouched (FR-012/SC-007).
- Seed additions are mirrored across the deployed source and the reference copy, keeping
  doc-parity green (FR-020/SC-008).

**Verdict: all gates PASS post-design. Complexity Tracking remains empty.**

## Project Structure

### Documentation (this feature)

```text
specs/033-mcp-secrets-demo/
├── plan.md              # This file (/speckit-plan output)
├── research.md          # Phase 0 output — 8 design decisions resolved
├── data-model.md        # Phase 1 output — demo entities, config & audit contract
├── quickstart.md        # Phase 1 output — run make mcp-demo + validate the scenario
├── contracts/           # Phase 1 output
│   ├── make-target-contract.md        # make mcp-demo: inputs, env, exit codes, idempotency, narration
│   ├── mcp-demo-scenario-contract.md  # ordered step sequence + pass/fail semantics
│   ├── mcp-stdio-contract.md          # exec invocation + JSON-RPC message sequence for MCP secret-get
│   ├── audit-verification-contract.md # GET /api/audit/events assertions (action/actor/result)
│   └── demo-overlay-contract.md       # e2e/mcp-demo overlay + seed additions + doc-parity
├── checklists/
│   └── requirements.md  # (pre-existing — spec quality checklist)
└── tasks.md             # Phase 2 output (/speckit-tasks — NOT created here)
```

### Source Code (repository root)

```text
deploy/kustomize/
├── e2e/
│   └── mcp-demo/                 # NEW — thin demo overlay (bring-up target for the demo)
│       ├── kustomization.yaml         # resources: [../file]; configMapGenerator merge (disableNameSuffixHash: true)
│       └── configs/
│           └── secret-broker-config.yaml  # full broker config re-render, only delta: identity.revalidation_interval: "5s"
│   # (reused UNCHANGED) deploy/kustomize/e2e/file/            ← #030 file aggregation (dev/kind + dashboard/base)
└── dev/kind/
    └── seeds.yaml                # MODIFIED — append 3 demo secrets (payments/db-password, payments/api-token, reporting/quarterly-report-key)

examples/data/
└── seeds.yaml                    # MODIFIED — mirror the 3 demo secrets (doc-parity, FR-020/SC-008)

kind/scripts/
├── mcp-demo.sh                   # NEW — single orchestrator (FR-001); reuses example.sh/smoke.sh narration + curl_json idioms
└── mcp-demo/
    └── lib.sh                    # NEW — MCP stdio helpers (mcp_open / mcp_secret_get / mcp_close over kubectl exec -i)
    # (reused) kind/scripts/lib.sh, kind/scripts/e2e/lib.sh, kind/scripts/wait.sh, kind/scripts/diagnose.sh

Makefile                         # MODIFIED — add `mcp-demo` target + .PHONY entry (out of `make all`)

tests/system/kind/
├── us1_mcp_demo_happy_path_test.go   # NEW — //go:build kind; US1 allowed reads + idempotency
├── us2_mcp_demo_denial_test.go       # NEW — //go:build kind; US2 path-scoped denial
├── us3_mcp_demo_revocation_test.go   # NEW — //go:build kind; US3 revoke → blocked + non-leakage
├── us4_mcp_demo_audit_trail_test.go  # NEW — //go:build kind; US4 audit-trail access/denial/revocation
└── us5_mcp_demo_doc_parity_test.go   # NEW — //go:build kind; US5 seed doc-parity + doc discoverability

docs/
└── mcp-demo.md                   # NEW — presenter walkthrough (mirrors docs/kind.md §4 / docs/e2e.md): copy-paste commands,
                                  #        expected output per step, and where to look in the Dashboard UI Audit view (FR-019)
```

**Structure Decision**: Demo/orchestration layout. The single presenter entrypoint is
`make mcp-demo` → `kind/scripts/mcp-demo.sh`, which brings up the file-provider platform
via the reused `e2e/file` aggregation **under the thin `deploy/kustomize/e2e/mcp-demo/`
overlay** (adding only the demo-scoped 5s revalidation interval), then runs the narrated
scenario, driving onboarding/revocation through the **Dashboard BFF** and secret
retrieval through a **persistent `secret-broker --mode mcp` stdio session exec'd into the
live broker pod**. Audit verification queries the **BFF audit read path**
(`GET /api/audit/events`). Teardown reuses `make e2e-down`. The existing service bases,
the `e2e/file` overlay, the `kind-*`/`e2e-*` targets, and their golden/system tests are
**not modified** (research Decisions 1, 4, 7).

## Complexity Tracking

> No Constitution Check violations. No entries required.

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|--------------------------------------|
| — | — | — |
