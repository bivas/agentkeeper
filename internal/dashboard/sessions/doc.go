// Package sessions implements the Operator Dashboard BFF sessions slice.
//
// # Architecture
//
// The slice is a stateless fan-out layered per specs/024-bff-sessions/plan.md
// Project Structure:
//
//	transport (handlers) → application (grouping/revoke service) →
//	downstream clients (session-manager, client-admin) → audit (operator-intent)
//
// Handlers parse HTTP and map errors to the platform envelope; application logic
// performs grouping, cursor paging, and revoke orchestration; narrow HTTP client
// interfaces fan out to Wave 1 downstream endpoints; mutations emit operator-intent
// audit events via pkg/audit. Reads emit zero audit events.
//
// The package composes onto the dashboard-api BFF foundation
// (internal/dashboard/*, cmd/dashboard-api) for server wiring, operator-identity
// extraction, and downstream identity threading — it does not own those concerns.
//
// Dependencies (Phase 1 — no new external modules)
//
// Existing repo packages confirmed importable from this slice (T002):
//   - github.com/bivas/agentkeeper/pkg/audit
//   - github.com/bivas/agentkeeper/pkg/operator
//   - github.com/bivas/agentkeeper/pkg/httpmw
//   - github.com/bivas/agentkeeper/internal/session/registry (HTTP client pattern reference)
//
// go mod tidy produces zero go.mod/go.sum delta for this package skeleton.
//
// Make / CI coverage (Phase 1 — T003)
//
// No Makefile target changes required. Existing globs already cover this slice:
//   - make test-unit  → ./pkg/... ./internal/... ./cmd/...
//     (includes internal/dashboard/sessions/...)
//   - make test-system → ./tests/system/... ./internal/... -tags=system
//     (future //go:build system tests under tests/system/ are included)
//
// Repository CI invokes the same make targets; no workflow edits needed for Phase 1.
package sessions
