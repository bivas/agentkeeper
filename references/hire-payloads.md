---
schema: agentcompanies/v1
kind: reference
slug: hire-payloads
name: Paperclip Hire Payloads
description: >
  Ready-to-use API payloads for hiring all Agentkeeper agents via Paperclip.
  Execute sequentially, top-down. Replace {placeholders} with actual IDs.
---

# Paperclip Hire Payloads

Execute these in order. Each hire returns an agent ID — use it in subsequent
`reportsTo` fields. All agents use `adapterType: "cursor"`.

**API endpoint:** `POST /api/companies/{companyId}/agent-hires`

**Headers:**
```
Authorization: Bearer $PAPERCLIP_API_KEY
Content-Type: application/json
X-Paperclip-Run-Id: $PAPERCLIP_RUN_ID
```

**Post-hire:** Set instructions path for EVERY agent:
```
PATCH /api/agents/{agentId}/instructions-path
{ "path": "agents/{role-dir}/AGENTS.md" }
```

---

## Pre-Setup: Company Goal + Project

### Create Goal

```
POST /api/companies/{companyId}/goals
```

```json
{
  "title": "Best Agent First Secret Manager",
  "description": "Build the definitive secret management platform purpose-built for AI agent workflows with zero-trust access control, audit-grade observability, and seamless integration.",
  "level": "company",
  "status": "active"
}
```

### Create Project

```
POST /api/companies/{companyId}/projects
```

```json
{
  "name": "Secret Manager Platform",
  "description": "Core secret management platform for AI agents — brokered access via MCP, Skills, and API with zero-trust security, audit-grade observability, and multi-provider secret backends.",
  "goalIds": ["{goal-id}"],
  "status": "in_progress",
  "workspace": {
    "name": "agentkeeper",
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "repoUrl": "https://github.com/eliran-bivas/agentkeeper",
    "repoRef": "main",
    "isPrimary": true
  }
}
```

### Create PRD Label

```
POST /api/companies/{companyId}/labels
```

```json
{
  "name": "PRD",
  "color": "#7C3AED"
}
```

### Set Company Budget

```
PATCH /api/companies/{companyId}
```

```json
{
  "budgetMonthlyCents": 9999999
}
```

---

## 1. CEO

```json
{
  "name": "CEO",
  "role": "ceo",
  "title": "Chief Executive Officer",
  "icon": "crown",
  "reportsTo": null,
  "capabilities": "Company oversight, agent health monitoring, pipeline orchestration, stage-based agent activation/deactivation, board communication, escalation handling, hiring coordination",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "gpt-5.4-xhigh"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 14400,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/ceo/AGENTS.md`

---

## 2. CTO

```json
{
  "name": "CTO",
  "role": "cto",
  "title": "Chief Technology Officer",
  "icon": "brain",
  "reportsTo": "{ceo-agent-id}",
  "capabilities": "Product and engineering pipeline oversight, speckit flow enforcement, agent coordination, technical architecture review, PRD routing, cross-artifact consistency analysis",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-max-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 7200,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/cto/AGENTS.md`

---

## 3. Product Researcher

```json
{
  "name": "Product Researcher",
  "role": "researcher",
  "title": "Product Researcher",
  "icon": "microscope",
  "reportsTo": "{cto-agent-id}",
  "capabilities": "Issue research, system state analysis, PRD drafting with UI mockups, requirements gathering, API reference documentation, usage examples, gap analysis against current codebase",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-max-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 7200,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/product-researcher/AGENTS.md`

---

## 4. Product Owner

```json
{
  "name": "Product Owner",
  "role": "pm",
  "title": "Product Owner",
  "icon": "target",
  "reportsTo": "{cto-agent-id}",
  "capabilities": "PRD preparation for development, speckit specification creation, branch and spec folder setup, implementation verification, comprehensive review orchestration, quality gate validation, gap analysis and re-assignment",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-max-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/product-owner/AGENTS.md`

---

## 5. Principal Engineer

```json
{
  "name": "Principal Engineer",
  "role": "engineer",
  "title": "Principal Engineer",
  "icon": "hammer",
  "reportsTo": "{cto-agent-id}",
  "capabilities": "Low-level design creation via speckit-plan, architecture review, plan-to-requirement alignment verification, code validation oversight, ship phase coordination, PR creation and merge approval requests",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-max-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/principal-engineer/AGENTS.md`

---

## 6. Task Owner

```json
{
  "name": "Task Owner",
  "role": "pm",
  "title": "Task Owner",
  "icon": "puzzle",
  "reportsTo": "{principal-engineer-id}",
  "capabilities": "Task breakdown from plan via speckit-tasks, parallel phase identification, Software Engineer hiring and termination, execution coordination, progress tracking via sub-issues, task-to-issue conversion",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-high-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/task-owner/AGENTS.md`

---

## 7. Quality Reviewer

```json
{
  "name": "Quality Reviewer",
  "role": "qa",
  "title": "Quality Reviewer",
  "icon": "shield",
  "reportsTo": "{principal-engineer-id}",
  "capabilities": "Code quality review, complexity analysis, security concern identification, error handling review, type design analysis, test coverage evaluation, code simplification suggestions, comment accuracy verification",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-high-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/quality-reviewer/AGENTS.md`

---

## 8. CISO

```json
{
  "name": "CISO",
  "role": "general",
  "title": "Chief Information Security Officer",
  "icon": "lock",
  "reportsTo": "{ceo-agent-id}",
  "capabilities": "Security vulnerability assessment, code security review, dependency scanning, secret handling audit, OWASP compliance check, security finding summarization, GitHub issue creation for board review",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-high-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 14400,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/ciso/AGENTS.md`

---

## 9. Software Engineer

```json
{
  "name": "Software Engineer",
  "role": "engineer",
  "title": "Software Engineer",
  "icon": "code",
  "reportsTo": "{task-owner-id}",
  "capabilities": "Go implementation via speckit-implement, TDD execution, unit and system test writing, phase-by-phase implementation following tasks.md",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-high-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/software-engineer/AGENTS.md`

---

## 10. Code Reviewer

```json
{
  "name": "Code Reviewer",
  "role": "qa",
  "title": "Code Reviewer",
  "icon": "eye",
  "reportsTo": "{task-owner-id}",
  "capabilities": "Implementation verification against spec via speckit-verify-run, comprehensive code review via speckit-review-run, gap identification, structured finding reports for Principal Engineer re-planning",
  "adapterType": "cursor",
  "adapterConfig": {
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "model": "claude-4.6-opus-high-thinking"
  },
  "runtimeConfig": {
    "heartbeat": {
      "enabled": false,
      "intervalSec": 3600,
      "wakeOnDemand": true
    }
  }
}
```

**Instructions path:** `agents/code-reviewer/AGENTS.md`

---

## Hiring Order (Sequential)

| # | Agent | `reportsTo` | Instructions Path |
|---|-------|-------------|-------------------|
| 1 | CEO | `null` | `agents/ceo/AGENTS.md` |
| 2 | CTO | `{ceo-id}` | `agents/cto/AGENTS.md` |
| 3 | CISO | `{ceo-id}` | `agents/ciso/AGENTS.md` |
| 4 | Product Researcher | `{cto-id}` | `agents/product-researcher/AGENTS.md` |
| 5 | Product Owner | `{cto-id}` | `agents/product-owner/AGENTS.md` |
| 6 | Principal Engineer | `{cto-id}` | `agents/principal-engineer/AGENTS.md` |
| 7 | Task Owner | `{principal-engineer-id}` | `agents/task-owner/AGENTS.md` |
| 8 | Software Engineer | `{task-owner-id}` | `agents/software-engineer/AGENTS.md` |
| 9 | Code Reviewer | `{task-owner-id}` | `agents/code-reviewer/AGENTS.md` |
| 10 | Quality Reviewer | `{task-owner-id}` | `agents/quality-reviewer/AGENTS.md` |

## Post-Hire Verification

```bash
# Verify all agents and their instructions paths
curl -sS "$PAPERCLIP_API_URL/api/companies/$PAPERCLIP_COMPANY_ID/agents" \
  -H "Authorization: Bearer $PAPERCLIP_API_KEY" | python3 -c "
import sys, json
agents = json.load(sys.stdin)
for a in sorted(agents, key=lambda x: x.get('name','')):
    ac = a.get('adapterConfig', {})
    path = ac.get('instructionsFilePath', 'NOT SET')
    name = a.get('name', '?')
    status = a.get('status', '?')
    print(f'{name:<25} status={status:<10} path={path}')
"
```

## Reporting Chain Changes (vs v0.1)

Quality Reviewer and the new Software Engineer + Code Reviewer all report to the
Task Owner (not directly to Principal Engineer). This gives the Task Owner full
orchestration authority over the implementation-to-review pipeline.
