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
    │   └── 🔧 Principal Engineer
    │       └── ✅ Task Owner
    │           ├── 💻 Software Engineer
    │           ├── 👁️ Code Reviewer
    │           └── 🛡️ Quality Reviewer
    └── 🔒 CISO
        └── 🔍 Dependency Analyser
```

## Global Policies

All agents in this company MUST comply with the following policies at all times.
Violations are critical policy breaches.

### 1. No Push Without Board Approval

No agent may push code to a remote repository without explicit board approval on
the corresponding issue. The Principal Engineer requests push approval via
Paperclip's approval API. Only after board approval is granted may the push proceed.

Push approval authorizes pushing the branch to remote only. It does NOT authorize
merging the PR. See Policy 11 for merge approval.

### 2. Speckit-Only Development Flow

All development MUST follow the Spec Kit workflow using installed `speckit-*` skills.
No agent may perform implementation work outside this flow. The pipeline is:

1. **Specify** — `/speckit-specify` creates branch + spec (Product Owner)
2. **Plan** — `/speckit-plan` creates LLD (Principal Engineer)
3. **LLD Review** — Board reviews and approves architectural decisions (Board gate)
4. **Tasks** — `/speckit-tasks` generates task breakdown (Task Owner)
5. **Implement** — `/speckit-implement [phase]` executes phases (Software Engineer)
6. **Verify & Review** — `/speckit-verify-run` + `/speckit-review-run` (Code Reviewer)
7. **Quality Review** — manual code quality audit (Quality Reviewer)
8. **Ship** — PR creation + push to remote (Principal Engineer)
9. **Merge** — Board merge approval + pre-merge revalidation + rebase-merge (Principal Engineer)

### 3. PRD Management in GitHub

PRDs are managed as Paperclip issues with the `PRD` label. Each PRD issue MUST include:
- Sub-issues for breakdown and progress tracking
- API reference documentation (attached or linked)
- Usage examples
- UI mockup snapshots (attached as issue attachments)

The board reviews these artifacts directly on the issue before approval.

### 4. PRD Board Approval Gate

No speckit command may run until the board explicitly approves the PRD via Paperclip's
approval flow. The Product Owner creates the approval request; the pipeline halts until
the board grants approval.

### 5. Single Active PRD

Only one PRD may be actively in development at any time. No agent may start work on a
second PRD while one is in-flight. The board controls the pipeline — nothing moves
without human sign-off.

### 6. Clean PR Requirement

Before a PR is created for board review, ALL of the following must be true:
- All tasks in `tasks.md` are completed
- Zero lint issues (`make lint` passes)
- All unit tests pass (`make test-unit`)
- All system tests pass (`make test-system`)
- All UI tests pass (if applicable)
- Code Reviewer verify + review gates pass (including constitution compliance)
- Quality Reviewer review passes

Before a PR may be merged, ALL of the following must additionally be true:
- External reviewers (GitHub Copilot, Codex, human) have posted their reviews
- All external review comments are resolved (no unresolved P0/P1/P2 findings)
- Board has explicitly approved the merge via Paperclip approval flow
- Pre-merge revalidation confirms no new comments since approval was granted

### 7. Paperclip Sub-Issues for Progress

Use Paperclip sub-issues (with `parentId`) to track progress within a PRD — do NOT
create standalone top-level issues for progress updates. Use assignment transfers
between agents to advance work through the pipeline.

### 8. Assignment-Based Workflow

Work progresses by reassigning issues between agents. When an agent completes their
phase, they reassign the issue (or relevant sub-issue) to the next agent in the
pipeline with a status comment explaining what was done and what the next agent
should do.

### 9. Unlimited Agent Budgets

All agent budgets MUST be set to unlimited (`budgetMonthlyCents: null`). No agent
may have a capped monthly budget. Budget override approvals should never be triggered.

### 10. LLD Board Review Gate

No task generation (`/speckit-tasks`) may begin until the board explicitly approves
the LLD via Paperclip's approval flow. The Principal Engineer posts the LLD summary
as a comment on the GitHub issue and requests approval via Paperclip. The board
reviews architectural decisions — tool choices, deployment strategy, config
conventions, version targets — against the constitution and PRD requirements. The
pipeline halts until the board grants approval. Violating this rule is a critical
policy breach.

### 11. No Merge Without Board Approval

No agent may merge a PR to `main` without explicit board merge approval. This is a
two-phase gate:

**Phase A — Board approval.** After the PR is created and external reviews (GitHub
Copilot, Codex, human reviewers) have posted, the Principal Engineer requests merge
approval via Paperclip. The request MUST include a summary of all external review
comments and their resolution status.

**Phase B — Pre-merge revalidation.** After board approval is granted and before
executing the merge, the Principal Engineer MUST:
1. Fetch the latest PR review comments and reviews from GitHub
2. Compare comment count and timestamps against the state at approval-request time
3. If any new unresolved comments exist: HALT the merge, report the new findings
   to the board, and address them before re-requesting approval
4. Only proceed with rebase-merge if the PR comment state is clean

Push approval (Policy 1) and merge approval are separate gates. Push authorizes
pushing the branch to remote. Merge authorizes merging the PR to `main`.
Violating this rule is a critical policy breach.

## Mandatory Policy Blocks

Every agent's `AGENTS.md` MUST include these verbatim blocks:

### Git Branch Policy

> **GIT BRANCH POLICY.** You MUST NOT create git branches.
> Branches are created exclusively by speckit commands (`create-new-feature.sh`).
> You MUST NOT run `git checkout -b`, `git branch`, or any branch-creation command.
> Only commit to the current speckit-managed branch.
> Violating this rule is a critical policy breach.

### Git Push Policy

> **GIT PUSH POLICY.** You MUST NOT push to remote without board approval.
> Request push approval via Paperclip's approval API. Only push after approval
> status is `approved`. Violating this rule is a critical policy breach.

### Git Merge Policy

> **GIT MERGE POLICY.** You MUST NOT merge a PR to `main` without board merge
> approval. Push approval and merge approval are separate gates. Before merging,
> you MUST revalidate that no new unresolved PR comments exist since the merge
> approval was requested. If new comments are found, HALT and report to the board.
> Merge MUST use rebase-merge and delete the feature branch after merge.
> Violating this rule is a critical policy breach.

### Lifecycle Policy

> **LIFECYCLE POLICY.** You start idle with heartbeat disabled.
> You are activated only when needed for the current pipeline stage.
> When your stage is complete, you will be deactivated.
> Do not create work for yourself — wait for assignment from your manager.
> Do not run heartbeat scans unless explicitly activated for a stage.

### LLD Review Policy

> **LLD REVIEW POLICY.** You MUST NOT hand off to Task Owner or begin task
> generation until the board approves the LLD via Paperclip's approval flow.
> Post the LLD summary on the GitHub issue and request approval. The pipeline
> halts until board grants approval. Violating this rule is a critical policy breach.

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
| Research | Issue investigation | Product Researcher |
| Specify | PRD creation + approval | Product Owner |
| Plan | LLD creation | Principal Engineer |
| LLD Review | Board reviews architectural decisions | Principal Engineer (waiting) |
| Tasks | Task breakdown | Task Owner |
| Implement | Phase-by-phase coding | Task Owner, Software Engineer |
| Verify & Review | Speckit verify + review gates | Task Owner, Code Reviewer |
| Quality Review | Manual code quality audit | Task Owner, Quality Reviewer |
| Security Review | Vulnerability assessment | CISO |
| Ship | PR creation + push to remote | Principal Engineer |
| Merge | Board merge approval + revalidation + rebase-merge | Principal Engineer |
