---
schema: agentcompanies/v1
kind: project
slug: secret-manager-platform
name: Secret Manager Platform
description: >
  Core secret management platform for AI agents — brokered access via MCP,
  Skills, and API with zero-trust security, audit-grade observability, and
  multi-provider secret backends.
status: in_progress
metadata:
  paperclip:
    workspace:
      name: agentkeeper
      cwd: /Users/eliran.bivas/projects/personal/agentkeeper
      repoUrl: https://github.com/eliran-bivas/agentkeeper
      repoRef: main
      isPrimary: true
    goal:
      title: Best Agent First Secret Manager
      description: >
        Build the definitive secret management platform purpose-built for AI
        agent workflows with zero-trust access control, audit-grade
        observability, and seamless integration.
      level: company
      status: active
---

# Secret Manager Platform

The primary project for Agentkeeper — building the secret management platform
from the ground up following Spec Kit workflow with board-gated approvals.

## Scope

- Secret storage and retrieval with pluggable backends
- MCP server for agent secret access
- Agent Skills integration for secret operations
- REST API for programmatic access
- Role-based access control (RBAC) for agents and services
- Audit logging for all secret operations
- Multi-provider support (Vault, AWS Secrets Manager, local encrypted store)
- Kubernetes-native deployment with operator support

## Workspace

| Field | Value |
|-------|-------|
| Path | `/Users/eliran.bivas/projects/personal/agentkeeper` |
| Repo | `https://github.com/eliran-bivas/agentkeeper` |
| Branch | `main` |
| Primary | Yes |

## Paperclip API — Project Creation

```json
{
  "name": "Secret Manager Platform",
  "description": "Core secret management platform for AI agents — brokered access via MCP, Skills, and API with zero-trust security, audit-grade observability, and multi-provider secret backends.",
  "status": "active",
  "workspace": {
    "name": "agentkeeper",
    "cwd": "/Users/eliran.bivas/projects/personal/agentkeeper",
    "repoUrl": "https://github.com/eliran-bivas/agentkeeper",
    "repoRef": "main",
    "isPrimary": true
  }
}
```

## Paperclip API — Goal Creation

```json
{
  "title": "Best Agent First Secret Manager",
  "description": "Build the definitive secret management platform purpose-built for AI agent workflows with zero-trust access control, audit-grade observability, and seamless integration.",
  "level": "company",
  "status": "active"
}
```
