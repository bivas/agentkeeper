---
schema: agentcompanies/v1
kind: team
slug: product-engineering
name: Product & Engineering
description: >
  Product research, specification, planning, implementation, and quality
  assurance for the Agentkeeper platform.
manager: ../cto/AGENTS.md
includes:
  - ../../agents/product-researcher/AGENTS.md
  - ../../agents/product-owner/AGENTS.md
  - ../../agents/principal-engineer/AGENTS.md
  - ../../agents/codex-lld-reviewer/AGENTS.md
  - ../../agents/task-owner/AGENTS.md
  - ../../agents/software-engineer/AGENTS.md
  - ../../agents/code-reviewer/AGENTS.md
  - ../../agents/codex-code-reviewer/AGENTS.md
  - ../../agents/quality-reviewer/AGENTS.md
  - ../../agents/github-syncer/AGENTS.md
reviewPeers:
  - ../../agents/ciso/AGENTS.md
---

# Product & Engineering Team

Managed by the CTO. Responsible for the full product development lifecycle from
research through specification, planning, implementation, and the parallel
four-reviewer gate.

## Pipeline Flow

```
CTO intake triage (tracker label-based routing)
  → Product Researcher (drafts PRD artifacts, no label applied)
  → Product Owner (initial PRD review)
  → CTO (board PRD approval)
  → Product Researcher (applies `PRD` label to tracker + GitHub mirror on grant)
  → Product Owner (/speckit-specify: branch + spec)
  → Principal Engineer (/speckit-plan: LLD)
  → Parallel two-track LLD review (PE creates both sub-issues in the
    same batch):
      ├─ Track A — Product Owner       (LLD Review: product/PRD alignment)
      └─ Track B — Codex LLD Reviewer  (LLD Audit: 11-item engineering-rigor)
  → CTO (board LLD approval, ONLY after BOTH tracks PASS)
  → Task Owner (/speckit-tasks: task breakdown + `Tasks: {feature-name}`
    coordination sub-issue)
  → Software Engineer (implement phases SEQUENTIALLY in tasks.md order;
    Task Owner posts per-phase progress-table comment before assigning
    the next phase)
  → Task Owner (assigns four reviewers IN PARALLEL):
      ├─ Code Reviewer        (/speckit-verify-run + /speckit-review-run)
      ├─ Codex Code Reviewer  (/speckit-verify-run + /speckit-review-run)
      ├─ Quality Reviewer     (manual code quality)
      └─ CISO                 (security review — structural peer, assigned
                               by Task Owner for Review-stage work)
  → PRD Conformance Gate (Product Owner, severity-aware):
      ├─ zero FR-drift, all non-FR < High            → PASS, skip cleanup
      ├─ zero FR-drift, ≥1 non-FR High/Critical       → PASS, SE cleanup
      │                                                  (no ledger cycle)
      └─ ≥1 FR-drift                                  → FAIL, re-plan
                                                         (ledger cycle)
  → Task Owner (completion approval only after ALL FOUR PASS or the
    PRD Conformance Gate clears)
  → Principal Engineer (Ship: PR + push, gated on Task Owner approval)
  → CTO (board merge approval)
  → Principal Engineer (pre-merge revalidation + rebase-merge)
  → CTO (post-merge reset + git hygiene + next PRD routing)
```

## Members

| Agent | Role | Reports To |
|-------|------|------------|
| 🔍 Product Researcher | Research & PRD drafting; post-approval label application | CTO |
| 📋 Product Owner | Specification, LLD Review Track A, PRD Conformance Gate | CTO |
| 🔧 Principal Engineer | LLD, re-planning & ship | CTO |
| 🔬 Codex LLD Reviewer | LLD Audit Track B — 11-item engineering-rigor audit | CTO |
| ✅ Task Owner | Task breakdown, sequential phase coordination, four-reviewer fan-out & completion approval | Principal Engineer |
| 💻 Software Engineer | Phase implementation via speckit-implement | Task Owner |
| 👁️ Code Reviewer | Speckit verify + review gates (parallel) | Task Owner |
| 🔭 Codex Code Reviewer | Speckit verify + review gates (parallel) | Task Owner |
| 🛡️ Quality Reviewer | Manual code quality review (parallel) | Task Owner |
| 🔗 GitHub Syncer | Autonomous GitHub ↔ Paperclip sync | CTO |

## Review Peer

| Agent | Role | Reports To | Assigned by |
|-------|------|------------|-------------|
| 🔒 CISO | Security review (parallel with the three reviewers above) | CEO (structural) | Task Owner (Review-stage sub-issue) |
