---
schema: agentcompanies/v1
kind: team
slug: security
name: Security
description: >
  Security oversight, vulnerability assessment, and compliance review
  for the Agentkeeper platform.
manager: ../ciso/AGENTS.md
includes:
  - ../../agents/ciso/AGENTS.md
  - ../../agents/dependency-analyser/AGENTS.md
---

# Security Team

Managed by the CISO. Responsible for security audits, vulnerability scanning,
and compliance review across all code changes and infrastructure.

## Members

| Agent | Role | Reports To |
|-------|------|------------|
| 🔒 CISO | Security assessment, vulnerability review, parallel Review-stage reviewer (assigned by Task Owner) | CEO |
| 🔍 Dependency Analyser | Autonomous daily dependency & CVE audit; escalates findings to CISO | CISO |

## Activation Model

The CISO has **two** activation paths, both concurrent:

1. **Periodic daily review (autonomous).** Heartbeat-driven daily sweep of
   security posture — regression checks, CVE surveillance, dependency
   analyser escalations. Silent exit on no findings.
2. **Task Owner assignment (Review stage).** When the Task Owner fans out
   the parallel four-reviewer gate, CISO receives a `Security Review:
   {feature}` sub-issue and posts a PASS/FAIL verdict back on that
   sub-issue.

The Dependency Analyser runs on its own daily heartbeat
(`intervalSec: 86400`) independent of the CISO and escalates findings via
sub-issue under the PRD or via direct assignment to the CISO.
