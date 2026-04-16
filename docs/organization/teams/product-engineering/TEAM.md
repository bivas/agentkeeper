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
Product Researcher
  → Product Owner (initial PRD review)
  → CTO (board PRD approval)
  → Product Owner (/speckit-specify: branch + spec)
  → Principal Engineer (/speckit-plan: LLD)
  → Product Owner (LLD review vs PRD)
  → CTO (board LLD approval, after PO PASS)
  → Task Owner (/speckit-tasks: task breakdown)
  → Software Engineer (implement phases)
  → Task Owner (assigns four reviewers IN PARALLEL):
      ├─ Code Reviewer        (/speckit-verify-run + /speckit-review-run)
      ├─ Codex Code Reviewer  (/speckit-verify-run + /speckit-review-run)
      ├─ Quality Reviewer     (manual code quality)
      └─ CISO                 (security review — structural peer, assigned
                               by Task Owner for Review-stage work)
  → Task Owner (completion approval only after ALL FOUR PASS)
  → Principal Engineer (Ship: PR + push, gated on Task Owner approval)
  → CTO (board merge approval)
  → Principal Engineer (pre-merge revalidation + rebase-merge)
```

## Members

| Agent | Role | Reports To |
|-------|------|------------|
| 🔍 Product Researcher | Research & PRD drafting | CTO |
| 📋 Product Owner | Specification, LLD review & validation | CTO |
| 🔧 Principal Engineer | LLD, re-planning & ship | CTO |
| ✅ Task Owner | Task breakdown, execution coordination, four-reviewer fan-out & completion approval | Principal Engineer |
| 💻 Software Engineer | Phase implementation via speckit-implement | Task Owner |
| 👁️ Code Reviewer | Speckit verify + review gates (parallel) | Task Owner |
| 🔭 Codex Code Reviewer | Speckit verify + review gates (parallel) | Task Owner |
| 🛡️ Quality Reviewer | Manual code quality review (parallel) | Task Owner |
| 🔄 GitHub Syncer | Autonomous GitHub ↔ Paperclip sync | CTO |

## Review Peer

| Agent | Role | Reports To | Assigned by |
|-------|------|------------|-------------|
| 🔒 CISO | Security review (parallel with the three reviewers above) | CEO (structural) | Task Owner (Review-stage sub-issue) |
