# Data Model: Dependency Audit Remediation (F1–F4)

**Branch**: `009-dependency-audit-remediation` | **Date**: 2026-04-21

## Status

**Not applicable.**

This PRD is a repository-level dependency-hygiene remediation. It
introduces:

- No new runtime entities.
- No new persistent records, no new tables, no new schema migrations.
- No new in-memory structures, caches, or value objects.
- No new HTTP / MCP / CLI surfaces.
- No new configuration entities.

All edits are build-time or repository-level:

- `Dockerfile` base-image literal (F1).
- `go.mod` / `go.sum` direct-dep pin + transitive churn (F3).
- `pgcontainer.Start` container-image literal plus co-located
  doc/test/init comment narrative (F2).
- `specs/` prose rewrite (F4 — prescriptive sweep, CQ-2).
- `Makefile` new target + CI gate wiring (F4 tripwire, CQ-3 Option B).

See `plan.md` §Design Overview for the enumeration of every edit
surface and `research.md` §R-3 for the PG18 wire-compatibility
analysis (which confirms that no schema, no driver config, and no
`initdb` hook contract changes are required).

## Traceability

This stub is included for Spec Kit traceability. It confirms that the
Phase 1 design review has considered data-model impact and found none.
A non-zero entry in this file would indicate a scope escape from the
declared FR envelope (FR-050 / FR-051) and would trigger a re-plan.

*End of data-model.*
