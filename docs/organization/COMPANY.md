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
    │   └── 🔄 GitHub Syncer
    └── 🔒 CISO
        └── 🔍 Dependency Analyser
```

**Review fan-out (Review stage):** the Task Owner assigns four reviewers in
**parallel** — Code Reviewer, Codex Code Reviewer, Quality Reviewer, and CISO.
The CISO structurally reports to the CEO but receives Review-stage sub-issues
from the Task Owner alongside the other three reviewers.

## Global Policies

All agents in this company MUST comply with the following policies at all times.
Violations are critical policy breaches.

### 1. Speckit-Only Development Flow

All development MUST follow the Spec Kit workflow using installed `speckit-*` skills.
No agent may perform implementation work outside this flow. The pipeline is:

1. **Research** — Product Researcher drafts PRD; hands off to Product Owner for initial PRD review. After PO PASS, PO hands off to CTO (Product Researcher)
2. **PRD Review & Approval** — CTO requests board PRD approval; pipeline halts until board approves (CTO)
3. **Specify** — `/speckit-specify` creates branch + spec (Product Owner)
4. **Plan** — `/speckit-plan` creates LLD (Principal Engineer)
5. **LLD Review (Product Owner)** — Product Owner reviews the LLD against the PRD and spec. PASS or return comments for re-planning (Product Owner)
6. **LLD Approval (Board)** — after PO PASS, CTO requests board LLD approval using `approve_ceo_strategy`. Pipeline halts until board approves (CTO)
7. **Tasks** — `/speckit-tasks` generates task breakdown (Task Owner)
8. **Implement** — `/speckit-implement [phase]` executes phases (Software Engineer)
9. **Review (parallel four-reviewer gate)** — Task Owner assigns four reviewers **in parallel**: Code Reviewer (`/speckit-verify-run` + `/speckit-review-run`), Codex Code Reviewer (same speckit gates), Quality Reviewer (manual code quality audit), CISO (security assessment). All four must PASS with zero findings at any severity before the pipeline advances (Task Owner coordinates)
10. **Ship** — PR creation + push to remote (Principal Engineer)
11. **Merge** — CTO requests board merge approval; Principal Engineer performs pre-merge revalidation + rebase-merge (CTO + Principal Engineer)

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
creation until re-planned by the Principal Engineer and fixed by the Software
Engineer. No finding may be deferred.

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

### 9. LLD Review Gate (Two-Step)

The LLD has a **two-step** gate that must complete before task generation
(`/speckit-tasks`) may begin:

**Step 1 — Product Owner review.** The Principal Engineer posts the LLD summary
on the GitHub issue and creates an `LLD Review: {feature}` sub-issue assigned
to the Product Owner. The PO reviews `plan.md` against the PRD and spec —
every user story addressed, every acceptance criterion mapped, security
impact documented, test strategy covering unit + system tests, architectural
decisions aligned with the constitution. PO posts PASS or returns comments
for re-planning. Re-planning loops back on the same sub-issue until PO PASS.

**Step 2 — Board approval.** After — and only after — the Product Owner has
posted PASS, the **CTO** creates a Paperclip board approval request for the
LLD gate (type `approve_ceo_strategy`), linking the approval to the PRD
issue. The board reviews architectural decisions against the constitution
and PRD requirements.

Handoff to the Task Owner happens only after **both** PO PASS and board LLD
approval are recorded. Violating either step is a critical policy breach.

### 10. No Merge Without Board Approval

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

> **LLD REVIEW POLICY.** The LLD gate has **two** sequential approvals that must
> both pass before you hand off to Task Owner or begin task generation:
>
> 1. **Product Owner review (first).** The Principal Engineer assigns an
>    `LLD Review: {feature}` sub-issue to the Product Owner with links to
>    spec.md, plan.md, and the parent PRD. The PO reviews the plan against the
>    PRD requirements. If the PO returns comments, the PE re-plans and
>    re-requests review on the same sub-issue. Proceed only once the PO has
>    posted a PASS comment.
> 2. **Board approval (second).** After — and only after — the PO has PASSed,
>    the **CTO** submits a board approval request for the LLD gate using
>    `type: approve_ceo_strategy`, linked to the PRD issue. Wait for the board
>    decision.
>
> No agent may request board approval before the PO PASS, and no agent may hand
> off to Task Owner before the board has granted LLD approval. Only the CTO may
> create PRD/LLD/merge approvals. Violating this rule is a critical policy breach.

### Commit Co-Author

All git commits MUST include:
```
Co-Authored-By: Paperclip <noreply@paperclip.ing>
```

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
| Idle | No active PRD | CEO, CTO (monitoring only) |
| Research | PRD drafting; initial PO review; handoff to CTO | Product Researcher, Product Owner |
| PRD Approval | CTO requests board PRD approval | CTO (waiting) |
| Specify | Branch + spec creation via `/speckit-specify` | Product Owner |
| Plan | LLD creation via `/speckit-plan` | Principal Engineer |
| LLD Review (PO) | Product Owner reviews LLD vs PRD/spec | Principal Engineer, Product Owner |
| LLD Approval (Board) | CTO requests board LLD approval after PO PASS | CTO (waiting) |
| Tasks | Task breakdown via `/speckit-tasks` | Task Owner |
| Implement | Phase-by-phase coding | Task Owner, Software Engineer |
| Review | Task Owner assigns four reviewers in parallel; all four must PASS | Task Owner, Code Reviewer, Codex Code Reviewer, Quality Reviewer, CISO |
| Ship | Push to remote + PR creation (gated on Task Owner completion approval listing all four PASSes) | Principal Engineer, Task Owner |
| Merge | CTO requests board merge approval; PE performs pre-merge revalidation + rebase-merge | CTO, Principal Engineer |

**Autonomous agents (not stage-gated):**
- GitHub Syncer — background issue/PR sync (CTO direct report)
- Dependency Analyser — daily autonomous CVE and version-currency audit; silent exit on zero findings, escalates to CISO via sub-issue when findings exist
