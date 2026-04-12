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
  - ../../agents/quality-reviewer/AGENTS.md
---

# Product & Engineering Team

Managed by the CTO. Responsible for the full product development lifecycle from
research through specification, planning, implementation, and quality review.

## Pipeline Flow

```
Product Researcher → Product Owner → Principal Engineer → Task Owner
  → Software Engineer (implement phases)
  → Code Reviewer (speckit verify + review)
  → Quality Reviewer (manual code quality)
  → Principal Engineer (PR + push)
```

## Members

| Agent | Role | Reports To |
|-------|------|------------|
| 🔍 Product Researcher | Research & PRD drafting | CTO |
| 📋 Product Owner | Specification & validation | CTO |
| 🔧 Principal Engineer | LLD, re-planning & ship | CTO |
| ✅ Task Owner | Task breakdown, execution coordination & completion approval | Principal Engineer |
| 💻 Software Engineer | Phase implementation via speckit-implement | Task Owner |
| 👁️ Code Reviewer | Speckit verify + review gates | Task Owner |
| 🛡️ Quality Reviewer | Manual code quality review | Task Owner |
