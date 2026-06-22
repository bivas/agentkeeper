---
name: regression-testing
description: >-
  Assess Agentkeeper platform stability by running the full validation flow
  from docs/testing.md via parallel sub-agents — static gates (lint, build,
  vulncheck, ui-lint), unit gates (Go + UI), the Testcontainers system suite,
  and the fresh-kind end-to-end suite — then aggregate every result into one
  pass/fail stability report. Use when the user asks to run regression testing,
  assess platform or product stability, validate a release candidate, or run
  the full test/validation flow.
disable-model-invocation: true
---

# Regression Testing — Platform Stability Assessment

Orchestrate the validation flow defined in `docs/testing.md`. **Every phase
runs in its own sub-agent**; within a phase, launch **multiple sub-agents in
parallel** wherever the work is independent (Phase 1 runs one sub-agent per
gate). You — the top-level agent — act only as the **conductor**: launch each
phase's sub-agent(s), wait for them, carry results forward, and finally hand
everything to the report sub-agent.

`docs/testing.md` is the **source of truth** for commands, stage ordering, and
prerequisites. The Phase 0 sub-agent reads it first; if it and this skill ever
disagree, follow the doc and flag the drift in the report.

**Do not fix or commit anything.** This skill *assesses* stability. If a gate
fails, capture the root cause in the report and offer to fix it only if the
user asks.

## When to use

The user asks to run regression testing, assess platform/product stability,
validate a release candidate, or "run the full validation flow." This is a
**heavy, long-running** workflow (Docker + kind + a multi-minute system suite),
so it is named-invocation only — never trigger it from ambient context.

## Orchestration model

| Phase | Sub-agent(s) | Parallel within phase? | `subagent_type` | `model` |
|-------|--------------|------------------------|-----------------|---------|
| 0 — Preflight | 1 | — | `shell` | `composer-2.5-fast` |
| 1 — Static + unit gates | up to **7** (one per gate) | **Yes** — launch in a single message | `shell` | `composer-2.5-fast` |
| 2 — System suite | 1 | — | `shell` | `composer-2.5-fast` |
| 3 — Fresh-kind e2e | 1 | — | `shell` | `composer-2.5-fast` |
| 4 — Report | 1 | — | `generalPurpose` | `composer-2.5-fast` |

Rules of the conductor:

- **Every sub-agent MUST be launched with `model: composer-2.5-fast`** (Composer
  2.5) — pass it on every `Task` call, in all five phases. No sub-agent inherits
  the parent's model.
- Run the phases **strictly in order** (0 → 1 → 2 → 3 → 4); a phase starts only
  after the previous phase's sub-agent(s) have all returned.
- Phase 1 is the only phase that **fans out**: send one message containing all
  the gate sub-agent calls (each with `model: composer-2.5-fast`) so they run
  concurrently.
- The parent holds every sub-agent's returned result and passes the full set
  into the Phase 4 report sub-agent (sub-agents do not share context).
- Every sub-agent runs from the **absolute repo root** and is told **not** to
  modify files or attempt fixes.

## Workflow checklist

Copy this and track progress:

```
Regression run (each phase = its own sub-agent):
- [ ] Phase 0 sub-agent: read docs/testing.md, probe env, warm caches → env report
- [ ] Phase 1 sub-agents (parallel, one per gate): no-Docker gates + docker-build
- [ ] Phase 2 sub-agent: Testcontainers system suite (Docker)
- [ ] Phase 3 sub-agent: fresh-kind e2e suite (Docker + kind)
- [ ] Phase 4 sub-agent: aggregate all results into the stability report
```

## Phase 0 — Preflight sub-agent

Launch **one `shell` sub-agent** to read the doc, probe the environment, and
warm the shared caches. The parent uses its returned report to decide which
gates Phase 1–3 can run. Prompt (substitute `<REPO_ROOT>`):

```
Preflight for the Agentkeeper regression run. From <REPO_ROOT>:
1. Read docs/testing.md and confirm the Stage 1–4 make commands match this
   skill; note any drift.
2. Probe and record versions: `go version`, `node --version`, `npm --version`,
   `docker info` (daemon running?), `kind version`, `kubectl version --client`.
3. Warm the shared caches ONCE so the parallel Phase 1 agents do not race:
   `make tools ui-deps`
Do NOT modify source files. Return:
- the version/daemon report
- a runnable matrix: which gates can run vs SKIPPED and why
  (no Docker → test-system + fresh-kind skipped; no kind → fresh-kind skipped)
- confirmation that `make tools ui-deps` succeeded (or the error)
- any doc/skill drift you noticed
```

Caches and `node_modules` live on the shared workspace filesystem, so warming
them in this sub-agent makes them available to every later sub-agent.

## Phase 1 — Parallel gate sub-agents (no Docker)

Once the Phase 0 sub-agent returns, launch these as **parallel `shell`
sub-agents in a single message** (one gate per agent for clean attribution).
None of the non-Docker gates conflict, so they run concurrently; include
`docker-build` only if Phase 0 reported a running Docker daemon.

| Sub-agent | Command | Requires |
|-----------|---------|----------|
| lint | `make lint` | Go tools |
| build | `make build` | Go |
| vulncheck | `make vulncheck` | Go tools |
| ui-lint | `make ui-lint` | npm |
| test-unit | `make test-unit` | Go |
| ui-test | `make ui-test` | npm |
| docker-build | `make docker-build` | Docker |

Use this prompt for each sub-agent (substitute `<GATE>`, `<COMMAND>`, `<REPO_ROOT>`):

```
Run the Agentkeeper "<GATE>" stability gate. From the repository root
<REPO_ROOT>, run exactly:

    <COMMAND>

Do NOT modify any source files and do NOT attempt fixes. Report back:
- result: PASS (exit 0) or FAIL (non-zero)
- duration (approx)
- on FAIL: the failing package/test/rule names and the last ~40 lines of output
- on PASS: the one-line summary (counts) if the tool prints one
```

## Phase 2 — System suite (Docker)

After Phase 1 completes, run the Testcontainers suite in a **single** sub-agent
(it is resource-intensive; do not run it concurrently with Phase 1 or Phase 3):

```bash
make test-system   # runs kustomize-check, then go test -tags=system -timeout=20m
```

Same reporting contract as Phase 1. Note: a sandbox that kills the run early is
**not** a pass — record it as `INCONCLUSIVE (terminated early)` and recommend a
host with enough wall-clock budget.

## Phase 3 — Fresh-kind end-to-end (Docker + kind)

Run **after** Phase 2 (both are heavy Docker consumers — never simultaneously).
Use one sub-agent that runs the full lifecycle sequence from a clean cluster:

```bash
make kind-down                 # discard any existing cluster (idempotent)
make kind-up                   # fresh bring-up: build + load + deploy + wait
make kind-port-forward-bg      # background forwards (returns once /healthz 2xx)
make test-kind                 # //go:build kind e2e suite (40m timeout)
make kind-port-forward-stop    # stop forwards
make kind-down                 # tear down
```

Tell the sub-agent to **always run the teardown** (`kind-port-forward-stop` +
`kind-down`) even if `test-kind` fails, so the next run starts fresh, and to
report which step failed plus the `kind-wait` / `test-kind` diagnostic. This
stage validates the **HTTP API** flow only — there is **no UI/browser e2e**
(the dashboard is a static mockup, not deployed). State that explicitly so the
verdict is not misread as UI coverage.

## Phase 4 — Report sub-agent

Launch **one `generalPurpose` sub-agent** to synthesize the final report. The
parent must paste **all** prior results into its prompt (Phase 0 env report +
every Phase 1/2/3 gate result), because the sub-agent has none of that context.
Prompt:

```
Produce the Agentkeeper stability report from these results. Do NOT run any
commands or modify files — only synthesize what is given.

<paste: Phase 0 env report>
<paste: each Phase 1 gate result>
<paste: Phase 2 test-system result>
<paste: Phase 3 fresh-kind e2e result>

Apply the verdict rules and emit the report in the template below.
```

Verdict rules:

- **PASS** — every gate that ran passed, and nothing critical was skipped.
- **PARTIAL** — all executed gates passed but one or more were `SKIPPED`
  (missing Docker/kind) or `INCONCLUSIVE`. Name what was not validated.
- **FAIL** — any executed gate failed.

Report template:

```markdown
## Agentkeeper Stability Report — <commit short-sha> · <date>

**Verdict: PASS | PARTIAL | FAIL** — <one-line rationale>

| Stage | Gate | Status | Duration | Evidence / root cause |
|-------|------|--------|----------|-----------------------|
| 1 | lint | ✅ PASS | 0m42s | |
| 1 | build | ✅ PASS | 0m31s | |
| 1 | vulncheck | ✅ PASS | 1m05s | |
| 1 | ui-lint | ✅ PASS | 0m06s | |
| 2 | docker-build | ✅ PASS | 1m50s | |
| 3 | test-unit | ✅ PASS | 2m10s | coverage.out written |
| 3 | ui-test | ✅ PASS | 0m05s | 12 passed |
| 3 | test-system | ❌ FAIL | 9m12s | <failing pkg/test + cause> |
| 4 | fresh-kind e2e | ⏭️ SKIPPED | — | no Docker daemon |

### Failures
- **test-system** — <root-cause summary>. Suggested next step: <command>.

### Skipped / inconclusive
- **fresh-kind e2e** — Docker not running; HTTP-flow e2e not validated.

### Environment
- go <ver> · node <ver> · npm <ver> · docker <running?> · kind <ver>

### Notes
- UI coverage = lint + jsdom unit tests only; no browser e2e exists.
```

## Concurrency rules (important)

- Phases run **strictly in order** 0 → 1 → 2 → 3 → 4; the parent never starts a
  phase until the previous phase's sub-agent(s) have returned.
- **Phase 1 is the only phase that fans out** — its gate sub-agents run in
  parallel (no Docker, no conflicts).
- Phase 2 (`test-system`) and Phase 3 (fresh-kind) are **each a single
  sub-agent that runs alone** — both saturate Docker; never overlap them with
  each other or with Phase 1.
- The Phase 0 sub-agent warms caches **before** the Phase 1 fan-out.

## Notes

- `PROVIDER=file` only — `PROVIDER=openbao` is out of scope for kind (see
  `docs/kind.md` §8).
- If the user only wants a quick signal, run Phases 0–1 and skip the Docker
  stages, then report a `PARTIAL` verdict naming what was not validated.
