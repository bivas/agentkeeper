# Wave 2 Cross-Cutting Notes

This document records deliberate design decisions, contract divergences, and
downstream dependencies that span the four Wave 2 feature slices
(022-bff-meta-identity, 023-bff-users, 024-bff-sessions, 025-bff-audit).
Its audience is the PR reviewer, frontend (#020), and downstream service owners.

---

## A3 — Response Envelope Casing Divergence (BY DESIGN)

**Affects**: `/api/users*` (023), `/api/sessions*` (024) vs. `/api/audit*` (025)

Users and sessions endpoints use **camelCase** for their pagination cursors
(`nextCursor`). The audit endpoints forward the client-auditor response
**verbatim** in **snake\_case** (`next_cursor`, `after_id`, `elapsed_ms`).

**Why this is intentional**: The audit export and query handlers are
memory-bounded streaming passthroughs. Normalising the body to camelCase would
require buffering the entire response to rewrite keys, breaking the streaming
allocation guarantee. The verbatim passthrough is the spec-correct design
(025-bff-audit spec §FR-004, research Decision 5).

**Action for dashboard frontend (#020)**: Consumers MUST handle both shapes.
A single normalisation wrapper in the API client layer is sufficient — do not
assume uniform casing across all `/api/*` routes.

---

## B1 — Audit Verb Convention (023 / 024)

**Affects**: `/api/users*` (023), `/api/sessions*` (024)

Audit verbs follow the `<resource>.<verb>` scheme (e.g. `client.create`,
`session.revoke`) with `Actor.Type = operator`. The issue text used an
alternative form `operator.<resource>.<verb>` — the spec is authoritative.
This is internally consistent across 023 and 024.

**Action**: No code change needed. PR description note for reviewers.

---

## B2 — Bulk Session Revocation Route (023)

**Affects**: `/api/users/{clientId}/sessions/revoke-all` (023 story S3)

The implemented route is `POST /api/users/{clientId}/sessions/revoke-all`.
The GitHub issue table listed `DELETE /api/users/{id}/sessions`. The
**spec is authoritative**; the issue illustration is superseded.

**Action**: No code change needed. PR description note for reviewers and
frontend coordination.

---

## B3 — Sessions List Response Shape (024 story S1)

**Affects**: `/api/sessions*` (024)

Sessions list response is `{ groups, nextCursor }`. The revoke action verb
is `session.revoke`. The GitHub issue illustration used `{ items, next_cursor }`
and `operator.session.revoke` — the **contract is authoritative**.

**Action**: Frontend (#020) must use `groups` + `nextCursor`. PR description
note.

---

## B4 — Config Namespace for `downstreams.auditor.*` (025)

**Affects**: `cmd/dashboard-api/config.go`

The read-path audit client configuration lives under `downstreams.auditor.*`
(bounded-context naming per the Wave 2 plan). This was confirmed during the
cross-cutting A1 refactor: `DownstreamAuditorConfig` is separate from
`AuditorConfig` (write-path sink, `auditor.*`). No action.

---

## C1 — Full Two-Event Audit Pairing is Session-Manager-Owned (024 A2)

**Affects**: `DELETE /api/sessions/{sessionId}` (024)

The BFF emits **Event A** (operator-intent, `session.revoke` verb) and
propagates the correlation id (`X-Request-Id`) as `X-Correlation-Id` on the
downstream call to session-manager.

**Event B** (downstream `session.revoke` stamped from the propagated header) is
**session-manager-owned** and is outside BFF scope. The BFF side is complete.

**Downstream dependency**: session-manager must read and stamp the correlation id
from the inbound `X-Correlation-Id` / `X-Request-Id` header to complete the
paired trail.

---

## C2 — `latestRotationAt` is an Activity-Time Proxy (024 A1)

**Affects**: `GET /api/sessions` grouped response (024)

`latestRotationAt` is currently computed as `max(lastActivityAt)` across the
client's sessions. This is a deliberate proxy: the downstream session-manager
session list does not expose a dedicated `rotatedAt` field today.

Once session-manager exposes a real `rotatedAt` field, the BFF can switch to it
with no change to the grouped-sessions contract. Downstream dependency.

**Reference**: 024-bff-sessions spec §FR-002 assumption A1, §SC-001.
