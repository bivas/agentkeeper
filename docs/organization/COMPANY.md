---
schema: agentcompanies/v1
kind: company
slug: agentkeeper
name: Agentkeeper
description: Best Agent First Secret Manager
version: 0.1.0
tags:
  - secret-management
  - ai-agents
  - security
  - mcp
---

# Agentkeeper

Best Agent First Secret Manager — a security-sensitive platform for brokered secret
access by AI agents via MCP, Skills, and API integrations.

## Company Goal

Build the definitive secret management platform purpose-built for AI agent workflows,
with zero-trust access control, audit-grade observability, and seamless integration
across MCP servers, agent skills, and brokered APIs.

## Org Chart

```
Board (Human Operator)
└── 👑 CEO
    ├── 🧠 CTO
    │   ├── 🔍 Product Researcher
    │   ├── 📋 Product Owner
    │   ├── 🔧 Principal Engineer
    │   │   └── ✅ Task Owner
    │   │       ├── 💻 Software Engineer
    │   │       ├── 👁️ Code Reviewer
    │   │       ├── 🔭 Codex Code Reviewer
    │   │       └── 🛡️ Quality Reviewer
    │   ├── 🔬 Codex LLD Reviewer
    │   └── 🔗 GitHub Syncer
    └── 🔒 CISO
        └── 🔍 Dependency Analyser
```

## Global Policies

All agents in this company MUST comply with the following policies at all times.
Violations are critical policy breaches.

### 1. Speckit-Only Development Flow

All development MUST follow the Spec Kit workflow using installed `speckit-*` skills.
No agent may perform implementation work outside this flow. The pipeline is:

1. **Intake** — CTO monitors the issue tracker on every heartbeat. An issue without the `PRD` label is routed to the Product Researcher for drafting. An issue that already carries the `PRD` label is board-approved and ready for `/speckit-specify`, subject to the Single Active PRD rule (CTO)
2. **Research** — Product Researcher drafts PRD artifacts (user stories, acceptance criteria, API reference, usage examples, UI mockups, sub-issues) directly on the issue. No label is applied yet. Hands off to Product Owner for initial PRD review (Product Researcher)
3. **PRD Initial Review** — Product Owner reviews artifacts against user stories, acceptance criteria, API completeness, and UI mockup coverage. PASS → hands off to CTO. FAIL → returns to Researcher with specific gaps (Product Owner)
4. **PRD Board Approval** — CTO requests board PRD approval via `approve_ceo_strategy`. Pipeline halts until board approves. On approval, the Product Researcher applies the `PRD` label to both the tracker issue and its mirror — the label is the signal that an issue is ready for development (CTO + Product Researcher)
5. **Specify** — `/speckit-specify` creates branch + spec. PO creates a `Specify: {feature-name}` sub-issue of the PRD for visibility (Product Owner)
6. **Plan** — `/speckit-plan` creates LLD. PE creates a `Plan: {feature-name}` sub-issue of the PRD for visibility (Principal Engineer)
7. **LLD Review (parallel two-track)** — PE creates two sub-issues under the PRD in parallel: `LLD Review: {feature-name}` for the **Product Owner** (Track A — product/PRD alignment) and `LLD Audit: {feature-name}` for the **Codex LLD Reviewer** (Track B — engineering-rigor audit against plan-template and constitution). Both tracks must independently PASS with zero findings before the PE posts a readiness comment and hands the PRD to the CTO (Principal Engineer, Product Owner, Codex LLD Reviewer)
8. **LLD Board Approval** — CTO requests board LLD approval via `approve_ceo_strategy`. Pipeline halts until board approves (CTO)
9. **Tasks** — `/speckit-tasks` generates task breakdown. Task Owner creates a `Tasks: {feature-name}` coordination sub-issue of the PRD. Every implementation phase sub-issue is created as a child of the `Tasks: {feature-name}` coordination sub-issue and owned by the Task Owner (Task Owner)
10. **Implement** — `/speckit-implement [phase]` executes phases. Phases are assigned to the Software Engineer **sequentially**, one at a time in `tasks.md` order. Each completed phase triggers a progress-table comment on the Tasks coordination sub-issue before the next phase is assigned (Task Owner, Software Engineer)
11. **Review (parallel four-reviewer gate)** — Task Owner assigns four reviewers **in parallel**: Code Reviewer (`/speckit-verify-run` + `/speckit-review-run`), Codex Code Reviewer (same speckit gates), Quality Reviewer (manual code quality audit), CISO (security assessment). The pipeline advances only when one of these clears: (a) all four PASS with zero findings any severity, (b) §10.0 Fast-Path Fix completes and the re-run fan-out PASSes, or (c) §10.1 PRD Conformance Gate clears (PO PASS, or PE re-plan + re-run PASS). (Task Owner coordinates)
11.5. **Fast-Path Fix or PRD Conformance Gate** — when any of the four reviewers reports findings, Task Owner merges them and evaluates fast-path eligibility (`<10` items AND no `Complexity: large`). **Eligible batches** → Task Owner opens a `Fast-path fix: {feature-name}` SE sub-issue and SE applies fixes directly on the same branch; PO runs an async audit-only classification in parallel (FR-drift tag list, no verdict); PE is not involved; no `/speckit-plan`; no `re-plan-ledger` cycle (§10.0). **Ineligible batches** (`≥10` items OR any `large`) → standard PO gate: PO classifies each finding as **FR-drift** or **non-FR**; severity-aware outcomes drive PE re-plan vs SE cleanup (§10.1).
12. **Ship** — PR creation + push to remote (Principal Engineer)
13. **Merge** — CTO requests board merge approval; Principal Engineer performs pre-merge revalidation + rebase-merge (CTO + Principal Engineer)
14. **Post-Merge Reset** — CTO verifies `main` is updated, runs git hygiene (no merged branches remain locally or on remote), and routes the next `PRD`-labelled issue if one exists (CTO)

### 2. PRD Management in GitHub

PRDs are managed as Paperclip issues with the `PRD` label. Each PRD issue MUST include:
- Sub-issues for breakdown and progress tracking
- API reference documentation (attached or linked)
- Usage examples
- UI mockup snapshots (attached as issue attachments)

The board reviews these artifacts directly on the issue before approval.

### 3. PRD Board Approval Gate

No speckit command may run until the board explicitly approves the PRD via Paperclip's
approval flow. The **CTO** owns creation of board approval requests for the PRD gate
(as well as the LLD and merge gates). The pipeline halts until the board grants
approval. No agent other than the CTO may `POST /api/companies/{companyId}/approvals`
for PRD, LLD, or merge gates.

### 4. Single Active PRD

Only one PRD may be actively in development at any time. No agent may start work on a
second PRD while one is in-flight. The board controls the pipeline — nothing moves
without human sign-off.

### 5. Clean PR Requirement

Before a PR is created, ALL of the following must be true. The Task Owner is
responsible for assigning and collecting the four reviewer verdicts; the
Principal Engineer verifies them before running any ship command:

- All tasks in `tasks.md` are completed
- Zero lint issues (`make lint` passes)
- All unit tests pass (`make test-unit`)
- All system tests pass (`make test-system`)
- All UI tests pass (if applicable)
- Task Owner posted a completion-approval comment that references **all four**
  parallel reviewer sub-issues, each with a PASS verdict and zero findings at
  any severity:
  - Code Reviewer — `/speckit-verify-run` + `/speckit-review-run` PASS
  - Codex Code Reviewer — `/speckit-verify-run` + `/speckit-review-run` PASS
  - Quality Reviewer — manual code quality audit PASS
  - CISO — security review (vulnerability, secret handling, dependency CVEs) PASS

Any finding from any of the four reviewers — at any severity — blocks PR
creation until resolved through one of the §10 routing paths:

- **Fast-Path Fix (§10.0)** — merged batch has `<10` findings AND no
  finding is `Complexity: large`. Task Owner routes findings to the
  Software Engineer directly; PE is **not** invoked, `/speckit-plan`
  does **not** run, the re-plan ledger is **not** appended. The four
  reviewers re-run after the SE fix and must PASS before PR creation.
- **Non-FR cleanup (§10.1 PASS with non-FR High+ subset)** — Software
  Engineer fixes the High/Critical non-FR subset on the same branch;
  PE is **not** invoked.
- **PE re-plan (§10.1 FAIL with FR-drift)** — Principal Engineer
  re-plans against the FR-drift subset; consumes a re-plan ledger
  cycle.

In every routing path, no finding may be deferred — the re-run
four-reviewer fan-out must PASS with zero findings any severity before
the PR is created.

Before a PR may be merged, ALL of the following must additionally be true:
- External reviewers (GitHub Copilot, Codex, human) have posted their reviews
- All external review comments are resolved (no unresolved P0/P1/P2 findings)
- Board has explicitly approved the merge via Paperclip approval flow (**CTO
  requests**, Principal Engineer executes after grant)
- Pre-merge revalidation confirms no new comments since approval was granted

### 6. Paperclip Sub-Issues for Progress

Use Paperclip sub-issues (with `parentId`) to track progress within a PRD — do NOT
create standalone top-level issues for progress updates. Use assignment transfers
between agents to advance work through the pipeline.

### 7. Assignment-Based Workflow

Work progresses by reassigning issues between agents. When an agent completes their
phase, they reassign the issue (or relevant sub-issue) to the next agent in the
pipeline with a status comment explaining what was done and what the next agent
should do.

### 8. Unlimited Agent Budgets

All agent budgets MUST be set to unlimited (`budgetMonthlyCents: null`). No agent
may have a capped monthly budget. Budget override approvals should never be triggered.

### 9. LLD Review Gate (Parallel Two-Track + Board)

The LLD has a **parallel two-track review** that must both pass, followed
by a board approval, before task generation (`/speckit-tasks`) may begin:

**Tracks A and B run in parallel.** Immediately after the Principal
Engineer creates `plan.md` via `/speckit-plan`, they post the LLD summary
on the tracker issue and create **two** sub-issues under the PRD in the
same assignment batch:

- **Track A — Product Owner (product/PRD alignment).** `LLD Review:
  {feature}` assigned to the Product Owner. The PO reviews `plan.md`
  against the PRD and spec — every user story addressed, every acceptance
  criterion mapped, security impact documented, test strategy covering
  unit + system tests, architectural decisions aligned with the
  constitution. PO posts PASS or returns comments for re-planning.
- **Track B — Codex LLD Reviewer (engineering rigor).** `LLD Audit:
  {feature}` assigned to the Codex LLD Reviewer. The Codex LLD Reviewer
  runs the 11-item engineering-rigor audit (Traceability, Consistency,
  Test Coverage, Scope Discipline, Hygiene) against `plan.md`, `spec.md`,
  and supporting artifacts, using `.specify/memory/constitution.md` and
  `.specify/templates/plan-template.md` as schema references. The Codex
  LLD Reviewer posts PASS (zero findings) or NEEDS RE-PLANNING.

Both tracks run independently. Re-planning loops back on the same
sub-issue until the track PASSes — LLD-stage re-plans are **not** counted
against the 5-cycle post-implementation cap.

**Board approval.** After — and only after — **both** Track A and Track B
have returned PASS with zero findings, the Principal Engineer posts a
readiness comment on the parent PRD issue and reassigns it to the **CTO**.
The CTO creates a Paperclip board approval request for the LLD gate (type
`approve_ceo_strategy`), linking the approval to the PRD issue. The board
reviews architectural decisions against the constitution and PRD
requirements.

Handoff to the Task Owner happens only after **both** tracks PASS **and**
board LLD approval is recorded. Violating any step — skipping Track B,
requesting board approval before both tracks PASS, handing off to Task
Owner before board grant — is a critical policy breach.

### 10. PRD Conformance Gate (Post-Implementation)

When the four-reviewer fan-out (§11 of the development flow) produces one
or more findings at any severity, the merged findings MUST pass through
either the **Fast-Path** (§10.0) or the **Product Owner** (§10.1) before
any re-plan cycle is consumed.

#### 10.0 Fast-Path Fix Branch (preempts the Product Owner gate)

Every finding from every reviewer MUST carry both a `Severity` and a
`Complexity` field (`trivial | small | medium | large`). The Complexity
rubric, identical across all four reviewers:

- **trivial** — typo, comment fix, 1–2 LOC change, no logic impact.
- **small** — single function/method, <30 LOC, no API/contract change,
  no test rewrite.
- **medium** — touches 2–3 files; minor refactor; no `spec.md` /
  `plan.md` / `tasks.md` update needed.
- **large** — multi-file refactor, new API/contract, OR requires a
  spec/plan/tasks update. **`large` always forces the §10.1 PE
  re-plan path; it is never fast-path-eligible.**

After the four-reviewer fan-out, the Task Owner merges the findings and
evaluates fast-path eligibility:

- **Eligible** ⇔ merged findings count `< 10` AND every finding has
  `Complexity ∈ {trivial, small, medium}`.

When eligible, the Task Owner creates a single SE-owned
`Fast-path fix: {feature-name}` sub-issue (parent = Task Owner's
coordination issue) bundling every finding — FR-drift and non-FR alike.
The Software Engineer applies the fixes on the same feature branch:

- Commit type `fix` for FR-drift findings (the PO's parallel audit
  classification tags these with `FR-###` refs). Scope
  `{NNN}-{feature-name}`; description `fix {short-desc} - {FR-###}`.
- Commit type `chore` / `docs` / `test` for non-FR findings.
  Scope `{NNN}-{feature-name}`.

In parallel with the SE fix, the Task Owner creates a
`PRD Conformance Review: {feature-name}` sub-issue assigned to the
Product Owner in **audit-only** mode: the PO posts a classification
comment listing every finding tagged FR-drift (with `FR-###` references)
or non-FR. The PO does **not** post a PASS/FAIL verdict, does **not**
gate the SE fix, and does **not** trigger PE re-plan. This preserves
the FR-drift audit trail without blocking velocity.

The Principal Engineer is **not** involved in fast-path. `/speckit-plan`
is **not** run. The `re-plan-ledger` is **not** appended (fast-path is
below the cycle gate, identical to today's non-FR High+ cleanup
treatment). When the SE marks the sub-issue `done`, the Task Owner
re-runs the four-reviewer fan-out (§11 of the development flow); the
new merged batch is re-evaluated through the same eligibility check, so
repeated fast-paths are possible.

Skipping the eligibility check — letting Task Owner default to the
§10.1 PO gate when the batch is fast-path-eligible, or routing a batch
with `≥10` items or any `large` finding through the fast-path — is a
critical policy breach.

#### 10.1 PRD Conformance Gate (Standard Path)

Triggered when the batch is **not** fast-path-eligible (`≥10` items OR
any finding has `Complexity: large`). The Product Owner runs the
verdict-bearing classification:

- The Task Owner reassigns a `PRD Conformance Review: {feature-name}`
  sub-issue to the Product Owner with the merged findings table (every
  finding tagged by reviewer, severity, **and complexity**).
- The Product Owner reads each finding against the PRD's Functional
  Requirements (`FR-###`) and classifies it:
  - **FR-drift** — the finding says a declared FR is not implemented,
    is implemented incorrectly, or violates a derived invariant of an
    FR (e.g., a security binding added on top of a TLS FR).
  - **Non-FR** — the finding is about commit/governance policy,
    test-harness hygiene, planning-artifact drift (tasks.md checkboxes),
    workspace hygiene, operator-UX error-message polish, code comments,
    or docstrings. These are real defects but they do not drift the PRD.
- Outcome (severity-aware — the gate optimises for merge velocity when
  no FR has drifted):
  - **Zero FR-drift AND every non-FR finding is below High severity**
    → PO posts PASS with a short rationale listing every skipped
    finding. No cleanup sub-issue is created, no re-plan ledger cycle
    is consumed, the four-reviewer sub-issues do NOT need to be
    re-run, and the flow continues straight to Ship. These are
    accepted residual findings on the feature branch.
  - **Zero FR-drift AND at least one non-FR finding is High or
    Critical** → PO posts PASS with the High/Critical non-FR subset
    flagged. The Task Owner creates a single SE-owned follow-up
    sub-issue (`Non-FR cleanup: {feature-name}`) bundling every
    High/Critical non-FR finding; it is fixed on the same branch in
    `chore`/`docs`/`test` commits and does NOT consume a re-plan
    ledger cycle. Below-High non-FR findings may be bundled along for
    cleanup but do not themselves block Ship.
  - **≥1 FR-drift** → PO posts FAIL listing the FR-drift subset (with
    `FR-###` refs). Task Owner then runs the re-plan ledger gate (§10
    of CTO AGENTS.md) and routes the FR-drift subset to the Principal
    Engineer for re-plan. Non-FR findings of any severity ride along
    in the same remediation cycle but do not themselves drive cycles.
- Ambiguous classifications (derived-FR invariants) default to FR-drift
  with the PO's rationale recorded in the PASS/FAIL comment.
- Severity thresholds are reviewer-assigned. The PO does not upgrade a
  Medium finding to High to force cleanup, and does not downgrade a
  High finding to Medium to skip it.

Skipping this gate — letting Task Owner hand merged findings straight to
the Principal Engineer without PO classification — is a critical policy
breach.

### 11. No Merge Without Board Approval

No agent may merge a PR to `main` without explicit board merge approval. This is a
two-phase gate:

**Phase A — Board approval.** After the PR is created and external reviews (GitHub
Copilot, Codex, human reviewers) have posted, the Principal Engineer hands off to
the **CTO** with a comment summarizing all external review comments and their
resolution status. The CTO creates the Paperclip merge approval request
(type `approve_ceo_strategy`). No agent other than the CTO may create merge
approval requests.

**Phase B — Pre-merge revalidation.** After board approval is granted and before
executing the merge, the Principal Engineer MUST:
1. Fetch the latest PR review comments and reviews from GitHub
2. Compare comment count and timestamps against the state at approval-request time
3. If any new unresolved comments exist: HALT the merge, report the new findings
   to the board, and address them before re-requesting approval
4. Only proceed with rebase-merge if the PR comment state is clean

Pushing the branch to remote and creating a PR does NOT require board approval.
Only the merge to `main` is a board gate.
Violating this rule is a critical policy breach.

## Mandatory Policy Blocks

Every agent's `AGENTS.md` MUST include these verbatim blocks:

### Git Branch Policy

> **GIT BRANCH POLICY.** You MUST NOT create git branches.
> Branches are created exclusively by speckit commands (`create-new-feature.sh`).
> You MUST NOT run `git checkout -b`, `git branch`, or any branch-creation command.
> Only commit to the current speckit-managed branch.
> Violating this rule is a critical policy breach.

### Git Merge Policy

> **GIT MERGE POLICY.** You MUST NOT merge a PR to `main` without board merge
> approval. Before merging, you MUST revalidate that no new unresolved PR
> comments exist since the merge approval was requested. If new comments are
> found, HALT and report to the board.
> Merge MUST use rebase-merge and delete the feature branch after merge.
> Violating this rule is a critical policy breach.

### Lifecycle Policy

> **LIFECYCLE POLICY.** You start idle with heartbeat disabled.
> You are activated only when needed for the current pipeline stage.
> When your stage is complete, you will be deactivated.
> Do not create work for yourself — wait for assignment from your manager.
> Do not run heartbeat scans unless explicitly activated for a stage.

### LLD Review Policy

> **LLD REVIEW POLICY.** The LLD gate runs **Track A and Track B in parallel**
> and then requires board approval before any handoff to Task Owner or task
> generation:
>
> 1. **Track A — Product Owner (product/PRD alignment).** The Principal
>    Engineer assigns an `LLD Review: {feature-name}` sub-issue to the Product
>    Owner with links to spec.md, plan.md, and the parent PRD. The PO reviews
>    the plan against the PRD requirements.
> 2. **Track B — Codex LLD Reviewer (engineering rigor).** In the same
>    assignment batch, the Principal Engineer assigns an `LLD Audit:
>    {feature}` sub-issue to the Codex LLD Reviewer. The Codex LLD Reviewer
>    runs the 11-item engineering-rigor audit.
> 3. **Re-planning.** If either reviewer returns findings, the PE re-plans
>    and re-requests review on the same sub-issue. Track A and Track B
>    re-plans are independent and do NOT count against the 5-cycle
>    post-implementation cap.
> 4. **Board approval.** After — and only after — **both** Track A and
>    Track B have PASSed with zero findings, the PE posts a readiness
>    comment on the PRD and reassigns to the **CTO**. The CTO submits a
>    board approval request for the LLD gate using `type:
>    approve_ceo_strategy`, linked to the PRD issue. Wait for the board
>    decision.
>
> No agent may request board approval before both tracks PASS, and no agent
> may hand off to Task Owner before the board has granted LLD approval. Only
> the CTO may create PRD/LLD/merge approvals. Violating this rule is a
> critical policy breach.

## Technical Stack

- **Language:** Go (latest stable release)
- **Build:** `make`
- **CLI:** cobra + viper
- **Logging:** zap (structured)
- **Observability:** OpenTelemetry
- **Testing:** testify + Testcontainers
- **Linting:** golangci-lint
- **Constitution:** See `.specify/memory/constitution.md`

## Pipeline Stages and Active Agents

| Stage | Description | Active Agents |
|-------|-------------|---------------|
| Idle | No active PRD; CEO posts daily board report; CTO runs heartbeat intake scan | CEO, CTO (monitoring only) |
| Intake | CTO routes unlabelled issues to Product Researcher; routes `PRD`-labelled issues to Product Owner for `/speckit-specify` | CTO |
| Research | PRD drafting; initial PO review; handoff to CTO | Product Researcher, Product Owner |
| PRD Approval | CTO requests board PRD approval; on grant, Product Researcher applies `PRD` label to tracker issue and its mirror | CTO, Product Researcher |
| Specify | Branch + spec creation via `/speckit-specify`; `Specify: {feature-name}` sub-issue of the PRD | Product Owner |
| Plan | LLD creation via `/speckit-plan`; `Plan: {feature-name}` sub-issue of the PRD | Principal Engineer |
| LLD Review (parallel two-track) | `LLD Review: {feature-name}` to Product Owner (Track A) and `LLD Audit: {feature-name}` to Codex LLD Reviewer (Track B); both must PASS independently | Principal Engineer, Product Owner, Codex LLD Reviewer |
| LLD Approval (Board) | CTO requests board LLD approval after both tracks PASS | CTO (waiting) |
| Tasks | Task breakdown via `/speckit-tasks`; `Tasks: {feature-name}` coordination sub-issue of the PRD is created by the Task Owner and owns every downstream implementation sub-issue | Task Owner |
| Implement | Phase-by-phase coding in `tasks.md` order; each completed phase triggers a progress-table comment on the Tasks coordination sub-issue | Task Owner, Software Engineer |
| Review | Task Owner assigns four reviewers in parallel; all four must PASS (or the PRD Conformance Gate must clear) | Task Owner, Code Reviewer, Codex Code Reviewer, Quality Reviewer, CISO |
| Fast-Path Fix / PRD Conformance | Task Owner evaluates fast-path eligibility (`<10` items AND no `Complexity: large`). Eligible → TO routes merged findings to SE as `Fast-path fix` sub-issue; PO posts async audit-only classification; no PE, no ledger cycle. Ineligible → PO runs the full Conformance Gate (FR-drift vs non-FR with severity-aware outcomes). | Task Owner, Software Engineer, Product Owner |
| Ship | Push to remote + PR creation (gated on Task Owner completion approval — four-reviewer PASSes OR PO PRD-Conformance PASS) | Principal Engineer, Task Owner |
| Merge | CTO requests board merge approval; PE performs pre-merge revalidation + rebase-merge | CTO, Principal Engineer |
| Post-Merge | CTO switches to `main`, runs git hygiene (no merged branches on remote or local), and routes the next `PRD`-labelled issue if one exists | CTO |

**Autonomous agents (not stage-gated):**
- GitHub Syncer — background issue/PR sync and merged-branch pruning (CTO direct report)
- Dependency Analyser — daily autonomous CVE and version-currency audit; silent exit on zero findings, escalates to CISO via sub-issue when findings exist
- CISO — daily autonomous security posture review (runs independently of the Review-stage fan-out; also receives Review sub-issues from Task Owner)
