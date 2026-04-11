<!--
Sync Impact Report
Version change: template -> 1.0.0
Modified principles:
- Template Principle 1 -> I. Test-First Delivery
- Template Principle 2 -> II. Simple, Production-Grade Design
- Template Principle 3 -> III. Explicit Layer Boundaries
- Template Principle 4 -> IV. Interface-Driven Composition
- Template Principle 5 -> V. Security, Errors, and Observability
Added sections:
- Technical Standards
- Delivery Workflow & Quality Gates
Removed sections:
- None
Templates requiring updates:
- ✅ updated /Users/bivas/projects/agentkeeper/.specify/templates/plan-template.md
- ✅ updated /Users/bivas/projects/agentkeeper/.specify/templates/spec-template.md
- ✅ updated /Users/bivas/projects/agentkeeper/.specify/templates/tasks-template.md
- ⚠ pending .specify/templates/commands/*.md (directory not present in repository)
- ⚠ pending /Users/bivas/projects/agentkeeper/README.md (no principle references required)
- ⚠ pending /Users/bivas/projects/agentkeeper/docs/issue-1-architecture.md (architecture remains aligned; no principle references required)
Follow-up TODOs:
- None
-->
# Agentkeeper Constitution

## Core Principles

### I. Test-First Delivery
All feature work MUST follow TDD. Unit tests MUST be written before production code,
must fail before implementation begins, and must pass before the change is considered
complete. Every user story MUST also have at least one system test that exercises the
story end-to-end with Testcontainers using realistic runtime dependencies. This is
non-negotiable because Agentkeeper is a security-sensitive distributed system and
regressions must be caught at the contract, unit, and system levels.

### II. Simple, Production-Grade Design
Implementations MUST start with the simplest design that satisfies the current
requirements. Additional abstraction, indirection, or infrastructure MAY be added only
when justified by a concrete need that is documented in the feature plan. YAGNI applies
by default, but simplicity does not excuse poor reliability; code MUST remain
production-grade in correctness, maintainability, and operational behavior.

### III. Explicit Layer Boundaries
Services MUST maintain clear separation of concerns with explicit boundaries between
transport, application, domain, and infrastructure layers. Business rules MUST NOT be
embedded directly in HTTP, MCP, CLI, database, or provider adapters. Cross-layer access
must happen through well-defined contracts so the system remains testable, replaceable,
and safe to evolve across multiple microservices.

### IV. Interface-Driven Composition
Core behavior MUST be modeled behind narrow interfaces that enable loose coupling and
testability. Interfaces MUST be introduced at meaningful architectural seams such as
repositories, providers, auditors, session validation, and clock or ID generation. They
MUST NOT be created speculatively. Concrete implementations should remain simple and
close to their usage sites unless a stable seam is required for tests, substitution, or
service composition.

### V. Security, Errors, and Observability
Security is mandatory from the start. Authentication, authorization, secret handling,
logging, metrics, tracing, and failure paths MUST be designed intentionally and reviewed
as part of every feature. All errors MUST be handled explicitly; silent failure,
best-effort masking, or dropped audit/authorization outcomes are prohibited. Every
service and flow MUST emit structured logs, metrics, and traces so correctness and
security issues are diagnosable in production.

## Technical Standards

- Language: Go. The repository MUST target the latest stable Go release approved for the
  project at implementation time.
- Build system: `make`.
- CLI and flag parsing: `cobra`.
- Configuration: `viper` with YAML-based configuration that can express both global
  platform settings and per-service overrides.
- Logging: structured logging with `zap`.
- Metrics and tracing: OpenTelemetry clients in every service and end-to-end flow.
- Testing: Go `testing` plus `testify`.
- Linting: `golangci-lint`.
- Formatting: `gofmt` and `goimports`.
- Required Make targets:
  - `make build` compiles the application.
  - `make test` runs all tests with coverage.
  - `make test-system` runs all system tests with coverage.
  - `make test-unit` runs all unit tests with coverage.
  - `make lint` runs linting and static analysis.
  - `make fmt` formats code.
  - `make vulncheck` runs the vulnerability scanner.
  - `make all` runs `fmt`, `lint`, `test`, and `build` and MUST be the default target.

## Delivery Workflow & Quality Gates

All feature development MUST follow the Spec Kit workflow:

1. `/speckit.specify` or equivalent spec creation/update.
2. `/speckit.plan` with explicit constitution checks and complexity justification.
3. `/speckit.tasks` with tasks grouped by user story and system tests per story.
4. `/speckit.implement` or equivalent execution in TDD order.
5. Validation gates before completion, including formatting, linting, unit tests, system
   tests, coverage review, and vulnerability scanning.

Mandatory delivery rules:

- Each user story MUST be independently testable and include system-test coverage.
- Plans MUST identify security impact, observability impact, and simpler alternatives for
  any introduced complexity.
- Tasks MUST include test creation before implementation tasks for each story.
- A feature is not complete until all validation gates pass, including `make fmt`,
  `make lint`, `make test`, `make test-system`, and `make vulncheck`.
- Runtime behavior MUST be deployable on Kubernetes, with configuration and dependency
  assumptions explicit in the plan and tasks.

## Governance

This constitution supersedes conflicting local conventions and applies to all code,
plans, tasks, and reviews in this repository. Amendments MUST be made through a tracked
change that updates this file and any affected Spec Kit templates in the same change.
Versioning follows semantic intent: MAJOR for incompatible governance changes, MINOR for
new principles or materially expanded requirements, and PATCH for clarifications that do
not change engineering obligations. Every feature plan, task list, implementation review,
and verification gate MUST confirm compliance with this constitution before work is
considered complete.

**Version**: 1.0.0 | **Ratified**: 2026-04-11 | **Last Amended**: 2026-04-11
