# Research: Operator-Identity Consumption & Actor Attribution

**Feature**: `019-operator-identity` | **Date**: 2026-06-21

This document records the technology and design decisions that resolve the open
questions for the plan. There were no `NEEDS CLARIFICATION` markers in the
Technical Context; the items below are the design choices that materially shape
the implementation.

---

## R1 — Where does the attribution logic live?

**Decision**: Create a new shared package `pkg/operator` containing the
`Identity` value type, a request-context carrier, and a single pure
`Attribution()` helper. Both `client-admin` and `session-manager` import it.

**Rationale**:

- SC-003 requires paired events for the same operator action to carry a
  **matching** operator name across both services. The single highest risk to
  SC-003 is two independent copies of the "is there an operator? if so derive
  type/id/name" logic drifting apart. One tested function eliminates that class
  of bug.
- The repo already establishes the precedent of shared request-context value
  types in `pkg/` (`pkg/secret.SessionContext` from feature 007) and shared
  audit primitives (`pkg/audit`). `pkg/operator` fits the established seam.
- Go's package rules allow both `internal/admin/...` and `internal/session/...`
  to import a top-level `pkg/operator` cleanly.

**Alternatives considered**:

- *Inline extraction + attribution duplicated in each service*: rejected —
  duplication is the exact SC-003 divergence failure mode and doubles the test
  surface.
- *Put it in `internal/` (e.g. `internal/operatorid`)*: workable (both services
  share the repo root so the import is legal), but `pkg/` better signals "shared
  cross-service primitive" and matches `pkg/secret`/`pkg/audit`.
- *Extend `pkg/audit` with extraction helpers*: rejected — `pkg/audit` is the
  sink/model layer and must stay HTTP-agnostic (§III); FR-009 explicitly says no
  `pkg/audit` change.

---

## R2 — How is the operator identity carried from transport to the service?

**Decision**: Store `operator.Identity` in the request `context.Context` via an
unexported context key, set by the transport middleware. Service methods read it
with `operator.FromContext(ctx)`. Every handler already forwards `r.Context()`
into the service call, so no signature changes are needed.

**Rationale**:

- Verified that all mutating handlers in both services already pass
  `r.Context()` into the service layer (e.g. `Handler.CreateClient` →
  `clients.Create(r.Context(), …)`; `Handler.RevokeByClient` →
  `sessions.RevokeByClient(r.Context(), …)`). Context propagation is the
  zero-friction, idiomatic carrier and keeps the service interface stable (§III,
  §II).
- Mirrors the established `pkg/secret.SessionContext` pattern (007).

**Alternatives considered**:

- *Add explicit `operatorName/operatorEmail` parameters to each service method*:
  rejected — churns interfaces, leaks a transport concern into method
  signatures, and is harder to default cleanly.

---

## R3 — Header names and defaults

**Decision**: Two headers, defaulting to `X-Agentkeeper-Operator-Name` and
`X-Agentkeeper-Operator-Email`, each overridable per service via viper config
keys `operator.name_header` / `operator.email_header` (env:
`AGENTKEEPER_OPERATOR_NAME_HEADER`, `AGENTKEEPER_OPERATOR_EMAIL_HEADER`). The
config block is keyed `operator` to match the `pkg/operator` package and the
header names — one canonical name (see spec Clarifications 2026-06-21).

**Rationale**:

- Matches the header names named in issue #32 and the BFF producer side
  (#27–#30), keeping the receive/produce contract aligned.
- FR-002 mandates configurability; the existing per-service viper setup
  (`AGENTKEEPER_` prefix, `.`→`_` replacer, `SetDefault`) supports this with a
  one-struct addition, consistent with the existing `auditor.*` block.
- HTTP header lookup via `http.Header.Get` is case-insensitive, so operators may
  configure any canonical casing without surprises.

**Alternatives considered**:

- *Also consume `X-Forwarded-User` as a fallback*: noted in the issue as an
  alternative. Deferred — the spec's identity model is name+email; a single
  combined-principal header would need a parsing convention not defined in the
  spec. Configurability already lets an operator point `name_header` at
  `X-Forwarded-User` if desired. Flagged as a possible future extension, not
  built now (§II / YAGNI).

---

## R4 — Attribution rules (present / partial / absent)

**Decision**: `Attribution()` returns `(actorType, actorID, actorName)`:

- **Both name and email present** → `("operator", name-or-email, name)`.
- **Only one of name/email present** → still `operator`, using whichever
  identifying value exists (spec Edge Case: "Attribution still resolves to
  operator using whichever identifying value is available"). `actorID` prefers
  name, falls back to email; `actorName` is the name if present, else empty.
- **Both blank/whitespace or absent** → `("system", "system", "")`.

`actorID` precedence is **name → email** (spec FR-003: "actor identifier from
the operator's name or email").

**Rationale**: Directly encodes FR-003, FR-004 and the spec Edge Cases in one
tested function. Whitespace-only is treated as absent (Edge Case) by trimming
before the presence check.

**Open sub-decision (resolved)**: when only email is present, `actorName` is left
empty (we do not synthesize a name from the email local-part) — keeps the record
truthful; `actorID` still carries the email so attribution is non-empty.

---

## R5 — Hostile / malformed header hardening

**Decision**: Bound each header value to printable ASCII and a max length
(reuse the existing `X-Request-Id` guard pattern: ≤128 chars, bytes in
`0x20..0x7E`). A value failing the guard is treated as **absent** (→ system),
not an error.

**Rationale**: §V requires intentional handling of failure paths; an
attacker-controlled header must not be able to inject control characters or
unbounded data into the append-only audit trail. Treating malformed as absent
(rather than 400-ing the request) keeps the mutating operation working while
defaulting attribution safely — consistent with FR-004's "never empty or
misleading" intent.

**Alternatives considered**:

- *Reject the request on malformed header*: rejected — the header is advisory
  identity metadata, not an authorization input; failing the action would be a
  surprising availability regression.

---

## R6 — Existing `assignedBy` / `createdBy` request fields

**Decision**: Keep `assignedBy` (AssignRole) and `createdBy` (GrantPathRule) as
**domain metadata** on the audit event (move them into `Metadata` rather than
using them as `actor.id`). The audit **actor** now comes from the operator
context. Validation of those request fields is unchanged.

**Rationale**: FR-006 says hardcoded actor-type literals are replaced by
context-derived attribution. The `assignedBy`/`createdBy` values are explicit,
caller-supplied data distinct from the operator-identity headers; they remain
useful provenance and are preserved (as `assigned_by` / `created_by` metadata)
rather than silently dropped (§V no silent loss). The acting **operator** is the
correct audit actor.

**Alternatives considered**:

- *Keep using `assignedBy`/`createdBy` as `actor.id`*: rejected — that is the
  pre-feature behavior the spec is correcting; it conflates a free-text request
  field with the authenticated-ish operator identity.

---

## R7 — Scope of session-manager API-key events

**Decision**: Convert `apikey.created` / `apikey.revoked` (in
`apikey_service.go`) to context-derived attribution; **keep** `mcp.identity.*`
(resolve) as `system`, and keep `session.create/refresh/validate` as `client`
and `session.expire` (sweep) as `system`.

**Rationale**: FR-007 requires attribution "consistently to every mutating
action". API-key create/revoke are operator-facing dashboard mutations and
currently hardcode `system`, which would violate SC-004 when an operator
performs them. Resolve is broker/automated (no operator request). Session
create/refresh are genuinely client-driven. The sweep is a background job with
no request context. See the Attribution Scope table in `plan.md` (authoritative).

---

## R8 — Middleware ordering

**Decision**: Register `OperatorIdentity` in the chi chain immediately after
`RequestID`, before `RequestLogging` (so the request log can include
`operator_present`) and before route handlers.

**Rationale**: FR-008 requires extraction as part of standard request handling
alongside existing middleware. Placing it after `RequestID` keeps correlation
intact; placing it before logging lets the access log carry operator presence.

---

## Summary of decisions

| ID | Decision |
|---|---|
| R1 | Shared `pkg/operator` package (value type + context + `Attribution()`) |
| R2 | Carry identity via `context.Context`; no service-signature change |
| R3 | `X-Agentkeeper-Operator-Name` / `-Email`, config-overridable per service |
| R4 | present→operator (id=name‖email, name=name); partial→operator; absent/blank→system |
| R5 | Bound headers (printable ASCII, ≤128); malformed → treated as absent |
| R6 | Preserve `assignedBy`/`createdBy` as metadata; actor = operator context |
| R7 | Convert apikey create/revoke; keep resolve/session-client/sweep as-is |
| R8 | Middleware after `RequestID`, before `RequestLogging` |
