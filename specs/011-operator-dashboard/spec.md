# Feature Specification: Operator Dashboard for Agentkeeper

**Feature Branch**: `011-operator-dashboard`
**Created**: 2026-05-06
**Status**: Draft
**Input**: User description: "Operator dashboard: a single web SPA fronted by a Backend-for-Frontend (BFF) service that fans out to client-admin, session-manager, and client-auditor; provides three operator workflows (client lifecycle management, live session observability, audit-trail exploration) with one-time-secret display, two-event operator-action audit pattern, secret-material redaction discipline, and CSV/JSONL audit export."

**Parent PRD**: [AGE-1](https://github.com/bivas/agentkeeper/issues/16) ·
[GH #16](https://github.com/bivas/agentkeeper/issues/16) ·
Board approval `dfc73d08-dd01-4920-a6ad-c8bd74a6b86b`
(`approve_ceo_strategy`, GRANTED 2026-05-06).

**Source artefacts** (mirrored on the parent PRD):

- AGE-1 description (Paperclip tracker, 58,681 bytes) — full PRD body §1–§8.
- Companion attachment `age1_wireframes.md` (Paperclip attachment
  `8575cb1d-58a6-415b-a821-690b007dceb8`, 24,550 bytes) — 10 reference
  wireframes (Users list / Users detail / Register modal /
  Create-API-Key one-time-display modal / Delete-Client typed-confirmation /
  Sessions active default / Session drawer / Audit filters & results /
  Audit drawer / Live tail enabled state).
- The PRD's `FR-NNN` numbering is **authoritative**; this spec keeps the
  same identifiers so reviewers can trace 1:1 between PRD and spec.

**Board-resolved scope guards** (PRD §3.2 / §3.7, board-approved):

- **AuthZ scope (FR-017):** all upstream-authenticated operators receive
  every destructive capability; the dashboard does **not** implement
  in-product RBAC/ABAC in v1. The trusted-network posture and the
  upstream reverse proxy are the sole authorization boundary; the
  two-event audit pattern provides the compensating accountability
  layer. Per-operator authorization is an explicit v2 follow-up.
- **Secret-redaction discipline (FR-108):** raw API keys and credentials
  surfaced once per creation MUST NOT appear in BFF logs, OpenTelemetry
  trace attributes / span events, audit-event metadata (operator-intent
  or service-primitive), or frontend operator notifications.
- **No full-text search in v1 (FR-075):** the audit query engine ships
  as a file-scan implementation in v1, with a clean seam for a future
  search backend.
- **Single replica per container in v1 (FR-009):** no HA requirement.

## User Scenarios & Testing *(mandatory)*

<!--
  Stories are operator journeys, ordered by priority. Each story is
  independently testable end-to-end and delivers a viable slice of
  value. The PRD's 13 atomic flows (US-01 … US-13) and 14 acceptance
  criteria (AC-01 … AC-14) are folded into six journey-level stories
  here; the original AC numbering is referenced inline so the LLD review
  and the post-implementation PRD Conformance Gate can trace each
  scenario back to the PRD body.
-->

### User Story 1 — Onboard a new client end-to-end via the dashboard (Priority: P1)

An operator authenticated by the upstream reverse proxy opens the
dashboard, registers a brand-new client from a single form, navigates
into the client's detail page, assigns an existing role, grants a
path rule, creates credentials, creates an API key, and copies the
one-time secret value from a high-contrast modal. Every mutation fires
a Mantine notification, every list refreshes without a manual page
reload, and every operator action produces a pair of audit events —
one captured by the BFF (operator intent) and one by the originating
backend service — linked by a shared correlation ID. After the modal
that displays a raw API key or credential closes, that raw value is
not retrievable through any UI surface.

**Why this priority**: This journey is the headline replacement for
hand-crafted `curl` invocations against `client-admin` and
`session-manager`. Without it, every other story is "nice to have"
because the platform's primary operator activity (onboarding agents)
still lives in shells. It also exercises the BFF fan-out, the operator
identity propagation chain, the two-event audit pattern, and the
one-time secret display pattern — the feature's most novel surfaces.

**Independent Test**: With the dashboard, the BFF, and the three
backend services running on a clean database, one operator (synthetic
identity injected via the upstream-proxy headers) can register
`agent-foo`, assign role `reader`, grant path rule `/secrets/db/*`,
create credentials, create an API key, copy the raw key value, and
dismiss the secret modal. Verification: re-querying the dashboard
shows the new client with the assigned role, the granted path rule,
the new API-key metadata row (no raw key), and a "1 active session"
counter once any consumer authenticates with the key. Verification of
audit attribution: the audit trail contains paired
`operator.client.create` + `client-admin`-emitted client-create events
sharing one correlation ID, and similarly for role assignment, path
rule grant, credentials create, and API-key create.

**System Test Requirement**: A Testcontainers system test brings up
PostgreSQL plus the four backend services plus the BFF; injects a
synthetic operator identity via the configured identity headers; runs
the full onboarding sequence (register → assign role → grant path rule
→ create credentials → create API key) through the BFF's HTTP surface;
asserts on the resulting state in `client-admin` and `session-manager`
APIs; and asserts that for every mutation the audit log contains both
the `operator.<verb>` BFF-side event and the backend-service primitive
event with a matching `correlation_id`. The test MUST also assert that
neither the request log of the API-key endpoint nor the corresponding
operator-intent audit event contains the raw API-key string.

**Acceptance Scenarios** (numbered to match PRD AC-NN):

1. **AC-01 — Register**: **Given** an operator authenticated as `alice`
   on the Users tab, **When** they submit the Register Client form with
   `display_name=agent-foo` and metadata `team=platform`, **Then** the
   BFF issues `POST /v1/clients` to `client-admin` with the operator
   identity headers, the modal closes on `201`, the UI navigates to the
   client detail page, a success notification fires, and a paired
   audit event with `action=operator.client.create`,
   `actor.type=operator`, `actor.name=alice` is emitted alongside the
   existing `client-admin` primitive event sharing the same
   `correlation_id`.
2. **AC-02 / AC-03 — Roles**: assign and revoke a role from the detail
   page; on each, the Roles sub-section re-validates without page
   reload, a success notification fires, and a paired audit event with
   `operator.role.assign` or `operator.role.revoke` is emitted.
3. **AC-04 / AC-05 — Path rules**: grant and revoke a path rule;
   matching audit verbs `operator.pathrule.grant` and
   `operator.pathrule.revoke`, with the rule pattern carried in
   metadata.
4. **AC-06 — Create API key**: **Given** the operator is on the API
   Keys sub-section, **When** they click Create API Key and the BFF
   returns `201` with the raw key, **Then** the UI opens a high-contrast
   modal that refuses to dismiss until the operator checks the
   "I have saved this key" confirmation; the API Keys table renders
   only metadata (id / prefix / created / expires / status); the
   operator-intent audit event records the API-key UUID and prefix
   only; once the modal is dismissed the raw key is not retrievable
   through any UI surface.
5. **AC-08 — Create credentials**: identical one-time-display modal
   pattern; metadata of the operator-intent event MUST NOT contain the
   raw secret.
6. **AC-07 — Revoke API key**: revoke from the API Keys sub-section
   with confirmation; the row reflects the `revoked` status (or
   disappears subject to filter) and a paired audit event is emitted.

---

### User Story 2 — Triage and revoke live sessions during incident response (Priority: P1)

An on-call operator opens the Sessions tab and sees every currently
active session grouped by client. Each group row summarises its client
(display name, count of active sessions, earliest session
created-at, latest session expires-at, latest session activity), and
expands to reveal the individual sessions with their identifiers,
created/expires/last-activity timestamps, and the API-key prefix that
created the session (if any). The operator can switch the polling
cadence (5 s / 15 s / 30 s / 60 s / manual) and persist their choice
across visits. They can revoke a single specific session from a
client (a "scalpel" action for one suspicious connection), or revoke
every active session for one client at once (a "sledgehammer" action
for a fully compromised client) with a typed confirmation. They can
open a session drawer to see its full detail and pivot directly to the
audit trail filtered by that session.

**Why this priority**: Today there is no enumeration of active
sessions at all (`session-manager` lacks a list endpoint), so the
on-call response to a session-based compromise is "use `curl` to
revoke by client UUID and hope you have the right one." This story
closes the platform's biggest observability gap and pairs the per-
session and per-client revocation primitives with confirmations sized
to their blast radius.

**Independent Test**: With at least three clients registered and at
least two active sessions per client (created via the existing API-key
+ session flows), the Sessions tab shows three grouped rows. Selecting
"Active only" and 15 s polling reveals the active set; switching to
"Recent (24 h)" surfaces expired and revoked sessions with their
status. The operator revokes one specific session; the row's status
flips to `revoked` (24 h view) and a notification fires. The operator
revokes every session for a different client; every member session
disappears from the active view and a notification reports the revoked
count. Filter state survives a page reload because it is reflected in
the URL query string.

**System Test Requirement**: A Testcontainers system test brings up
PostgreSQL + `session-manager` + `client-admin` + `client-auditor` +
the BFF; seeds three clients each with two active sessions; calls the
BFF's session-listing surface with `client_id` filters and the
24-hour-window flag; calls the new per-session revoke endpoint
(`DELETE /v1/sessions/{sessionId}`) and the existing per-client revoke
endpoint (`DELETE /v1/sessions/by-client/{clientId}`); asserts that
the database reflects the expected revoke verbs (single-session vs
bulk); and asserts that audit events for `operator.session.revoke` and
`operator.sessions.revoke_all` have `target.type=session` /
`target.type=client` respectively, with `metadata.revoked_count=N` on
the bulk revocation.

**Acceptance Scenarios** (PRD AC-09 / AC-10):

1. **AC-09 — Single revoke**: revoke one session from the expanded
   client group; the session row disappears from Active or flips to
   `revoked` in 24 h; an `operator.session.revoke` audit event with
   `target.type=session` is emitted and pairs with the
   `session-manager` primitive event.
2. **AC-10 — Bulk revoke**: revoke every active session for a client
   from the group row, accept the typed confirmation; every member
   session disappears from the active view; an
   `operator.sessions.revoke_all` audit event with
   `metadata.revoked_count=N` is emitted.
3. **Drawer drill-down**: opening a session in the side panel exposes
   its full detail and a "View audit events for this session" action
   that opens the Audit tab pre-filtered by the session UUID.

---

### User Story 3 — Investigate the audit trail and export a slice for compliance (Priority: P1)

An operator opens the Audit tab and applies any combination of the
eleven schema-aligned filters (actor type / actor id / actor name /
action / target type / target id / target name / result status /
correlation id / source service / time range), bounded to a default
24 hour window with a 7-day maximum. The filter state is reflected in
the URL so the operator can deep-link a colleague to the same query.
They click an event to open a side panel containing every field
flattened with `metadata` rendered as a key-value list and a "Copy
JSON" affordance for canonical JSON. They click "Group by correlation
ID" to re-query the tab pre-filtered by that event's correlation id —
the operator-intent / service-primitive pair surfaces naturally. They
toggle "Live tail" to begin a 2-second polling loop that prepends new
events to the top of the table without scroll-jumping; the toggle
auto-disables after 10 minutes to avoid orphaned polling. They
"Export → CSV" or "Export → JSONL" the currently-filtered slice,
which streams from the auditor as `audit-YYYYMMDD-HHMMSS-csv.csv` (or
`-jsonl.jsonl`); the CSV is the flattened columnar form, the JSONL is
1:1 with the on-disk format. They save the current filter set as a
named view and recall, rename, or delete it later via the Saved
views dropdown.

**Why this priority**: The auditor today writes JSON Lines with no
read API at all (the `001-client-auditor` spec §201 explicitly
excluded query). This story makes the audit trail consumable for
post-incident review and compliance hand-off, which is table-stakes
for any regulated environment and a precondition for the platform
being defensible in its own right. It also overturns the §201
exclusion in a tracked, governed way.

**Independent Test**: With the auditor seeded with at least 5,000
events spanning a 7-day window across multiple actors, actions, and
correlation IDs, the operator filters to a specific actor + action +
correlation slice in under one second of perceived UI response, opens
an event drawer, copies its JSON, pivots to the same correlation,
sees both members of the operator-intent / service-primitive pair,
exports the slice as CSV (filename pattern verified), exports it as
JSONL, attempts a 31-day range and is rejected client-side with an
error notification, and saves a named view that survives a browser
reload via per-operator local persistence.

**System Test Requirement**: A Testcontainers system test brings up
`client-auditor` + the BFF, seeds a deterministic synthetic event
stream with known correlation IDs, exercises the new
`GET /v1/events` query surface (cursor pagination on
`(timestamp DESC, id DESC)`, `after_id` cursor for live-tail), the
new `GET /v1/events/export` streaming surface (CSV + JSONL), and the
7-day window cap (server-side rejection). The CSV columnar contract
is verified header-by-header; the JSONL output is byte-compared
against the on-disk JSONL for losslessness. The system test also
proves that `GET` operations on `/v1/events` produce **no** audit
events themselves (audit-of-audit is out of scope per FR-106).

**Acceptance Scenarios** (PRD AC-11 / AC-12 / AC-13):

1. **AC-11 — Investigate**: filters → drawer → Copy JSON → Group by
   correlation; the URL reflects every filter; the resulting query
   surfaces both the operator-intent and the service-primitive event.
2. **AC-12 — Export**: streaming download with the
   `audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}` filename (the
   `{format}` segment is `csv` or `jsonl`, byte-identical to the file
   extension — i.e. only `csv.csv` or `jsonl.jsonl`, never a
   mismatched combination such as `csv.jsonl`),
   `Content-Type: text/csv` or `application/x-ndjson`, and
   `Content-Disposition: attachment`; a 31-day range is rejected
   client-side; the server independently rejects ranges over 7 days.
3. **AC-13 — Saved views**: save / list / apply / rename / delete a
   named filter set, persisted per operator; saved views are not
   synchronised to a server in v1.

---

### User Story 4 — Delete a client safely with typed confirmation (Priority: P2)

An operator opens a client detail page with `display_name=agent-foo`,
clicks the header-level "Delete Client" action (rendered with a
secondary destructive treatment), and is shown a typed-confirmation
modal. The modal's `Delete client` button is disabled until the
operator types the literal display name. On a successful 204, the UI
navigates back to the client list and a paired
`operator.client.delete` audit event is emitted with the existing
`client-admin`-side primitive event linked by correlation id.

**Why this priority**: Deleting a client cascades to all of its roles,
path rules, API keys, and active sessions and cannot be undone. The
typed-confirmation modal exists to make fat-finger deletions
impossible. It is P2 (not P1) because Delete is a low-frequency
destructive action; P1 onboarding/observability are higher-rate
operator activities.

**Independent Test**: With one client registered, the operator
attempts to delete it via the dashboard. The Delete button stays
disabled until they type the exact display name; a typo keeps it
disabled; clearing the field disables it again. On the correct typed
value the action proceeds, the client disappears from the list, and
the corresponding audit pair is present.

**System Test Requirement**: A Testcontainers system test seeds one
client with at least one role and one active session, exercises the
BFF Delete-Client surface, and asserts that (a) the client status
flips to `deleted` (or the row is removed per `client-admin`
semantics), (b) cascading invariants hold (sessions revoked or
expired per existing `client-admin` rules), and (c) a paired
`operator.client.delete` + `client-admin` primitive event are emitted
with a shared `correlation_id`. The test MUST NOT short-circuit the
typed-confirmation gate by calling the BFF directly — it goes through
the same HTTP path the SPA uses, so the contract is what's tested.

**Acceptance Scenarios** (PRD AC-14):

1. **AC-14 — Typed confirmation**: the Delete button is disabled until
   the typed text equals the client display name; on `204` the UI
   navigates back to `/users`; a paired
   `operator.client.delete` audit event is emitted.

---

### User Story 5 — Operate the dashboard behind an upstream reverse proxy with audit attribution (Priority: P2)

A platform operator deploys the dashboard alongside the existing four
backends via the new Kustomize overlay. An upstream reverse proxy
(e.g. an OIDC-aware proxy) terminates SSO and passes the
authenticated user identity in `X-Forwarded-*` headers; the static
SPA container preserves and forwards the headers; the BFF extracts
the operator name (and optional email) from configurable header
names, rejects requests missing the configured headers with `401` in
production mode, and threads the operator identity into every
downstream backend call so backend audit events attribute correctly to
that operator. A localhost development mode can synthesise the
identity via a `--dev-operator=<name>` CLI flag, with that mode
clearly logged at startup. NetworkPolicy restricts BFF egress to the
three backend services and BFF ingress to the static SPA pod.

**Why this priority**: Without this story, none of the other stories
have a meaningful identity story or a deployable shape on Kubernetes.
It is P2 (not P1) because each P1 story can be exercised in isolation
against a synthetic operator identity in test, but every production
deployment requires this story to land so identity is real, audit
events attribute correctly, and the BFF is properly contained.

**Independent Test**: Deploy the dashboard overlay on Kind. Probe the
BFF without the configured identity header — the request returns
`401` in production mode. Probe with the header — the request
proceeds and the resulting backend audit event records
`actor.type=operator`, `actor.name=<value-of-header>`. Restart the
BFF with `--dev-operator=alice` — startup logs reflect dev-operator
mode, requests without the header now succeed and synthesise the
identity. NetworkPolicy denies traffic from any pod outside the
static SPA pod to the BFF, and denies BFF egress to anything except
the three backend services.

**System Test Requirement**: A Testcontainers system test brings up
the BFF + the three backends + a stand-in static-frontend container
configured with the same `X-Forwarded-*` propagation rules; sends
requests with and without the identity headers; verifies the `401`
behaviour, the audit-event attribution behaviour, and the
identity-header propagation through downstream calls. The dev-operator
mode is exercised in a separate test variant (header-absent +
flag-set → success + startup-log assertion). NetworkPolicy is
exercised either via a Kind smoke test (preferred, reuses
`010-kind-up-dev`) or via a Testcontainers network isolation
asserter, whichever proves equivalence; either way the in-bound and
out-bound denial assertions land.

**Acceptance Scenarios**:

1. **Production identity rejection**: a request to the BFF with no
   configured identity header receives `401` and emits a structured
   log entry; **Given** `--dev-operator` is unset.
2. **Identity propagation**: a request to a BFF endpoint that fans out
   to a backend produces a downstream call with the operator-name and
   operator-email headers populated; the resulting backend audit event
   records `actor.type=operator`, `actor.name=<header-value>`.
3. **Dev-operator opt-in**: starting the BFF with
   `--dev-operator=alice` causes startup to log the dev-operator
   mode and the absence of the header to no longer reject requests;
   the synthesised name flows through to audit events.
4. **NetworkPolicy denial**: a pod that is not the static SPA pod is
   denied ingress to the BFF; the BFF is denied egress to anything
   other than the three backend services.

---

### User Story 6 — Bound audit log size and age via retention (Priority: P3)

The audit log on disk does not grow without bound. A retention worker
runs on a configurable interval (default daily) inside the auditor
service and deletes whole partitioned audit files whose date partition
is older than a configurable max-age (default 90 days), or whose
deletion is required to keep the on-disk total under a configurable
max-size (default 10 GB), oldest-first. Each deletion emits a
structured INFO log line (file path, partition, reason `max_age` or
`max_size`, bytes deleted, bytes remaining) and increments an
OpenTelemetry counter. Cleanup failures log at ERROR and continue on
the next schedule; they do not crash the auditor.

**Why this priority**: The retention worker is operationally critical
but invisible to operators day to day; it can ship after the user-
facing P1/P2 stories because the auditor's existing JSONL format does
not need data migration to support it. It is P3 (not P2) because
operators can explicitly bound retention with manual deletion at small
scale until this lands. It MUST NOT be deferred indefinitely because
the dashboard's audit-tab usability assumes a bounded, performant
on-disk corpus.

**Independent Test**: Seed the auditor with synthetic partitioned
files spanning 120 days and totalling >12 GB. Start the auditor with
`max_age=90 days`, `max_size=10 GB`, and an interval short enough
for a one-pass test. Verify that after one cleanup pass: every file
older than 90 days has been deleted; the total on-disk size is under
10 GB; deletions are reported via the structured log line; the OTel
counter has been incremented per deletion; subsequent cleanup passes
no longer delete files when both invariants are satisfied.

**System Test Requirement**: A Testcontainers system test runs the
auditor with a small max-size cap and a synthetic file fixture; the
test triggers the retention pass (either by waiting for the interval
or by an explicit retention-now hook); asserts on filesystem state,
log lines, and metric counts; and induces a cleanup failure (e.g.,
unlink-on-readonly mount) to verify ERROR logging and continued
operation on the next pass.

**Acceptance Scenarios**:

1. **Time eviction**: a partition file whose date is older than the
   max-age is deleted with a `reason=max_age` log line.
2. **Size eviction**: when the on-disk total exceeds the max-size
   threshold, the oldest partitions are deleted oldest-first until the
   total fits, each emitting `reason=max_size`.
3. **Failure containment**: a cleanup failure logs ERROR and the
   auditor continues; the next scheduled pass attempts cleanup again.
4. **Configurability**: both max-age and max-size are configurable per
   service config without code changes; the interval is configurable
   too.

---

### Edge Cases

- **Operator identity collision**: two operators may share the same
  display name across SSO sources. The BFF MUST treat the configured
  identity header value as the canonical operator name; the
  upstream proxy is responsible for emitting unique values. Audit
  attribution is best-effort if the upstream emits ambiguous names.
- **Filter state vs. server cap**: an operator manually edits the URL
  to `time_range=31d`. Both client and server MUST reject the request
  with a clear error notification; the spec MUST NOT silently coerce
  the cap.
- **Live tail orphan**: an operator opens a tab, toggles live tail
  on, and walks away. After 10 minutes of continuous polling the
  toggle auto-disables and a notification instructs the operator to
  re-enable. This MUST NOT silently keep polling.
- **Backend partial failure during a fan-out**: the BFF MUST emit the
  operator-intent audit event regardless of whether the downstream
  backend call succeeded, with `result.status` reflecting the actual
  outcome (`success`, `error`, or `denied`). It MUST NOT swallow the
  downstream error from the operator: the SPA receives an error
  notification and the operator can retry.
- **Saved view name collision**: saving a view whose name is already
  used MUST overwrite the previous view (or prompt; either is
  acceptable so long as the behaviour is deterministic and shown to
  the operator).
- **One-time secret leak via browser back/refresh**: refreshing the
  page, hitting back, or reopening the same client detail page MUST
  NOT re-display a previously created API key or credential. The raw
  secret MUST be dropped from React state and any in-memory cache when
  the modal closes.
- **`actor.type` ambiguity**: when a backend service receives no
  operator-identity headers (e.g. a non-dashboard caller continues to
  use `client-admin` directly), it MUST default to
  `actor.type=system` rather than synthesising a fake operator
  identity.
- **Audit query performance under scan**: an operator filters by a
  rare correlation id over a 7-day window. The scan-based engine MUST
  remain responsive in the persona-A target volume (≤200,000 events
  per day); slower queries MUST surface their elapsed time in the UI
  rather than blocking the page.
- **Retention pressure during incident**: if disk pressure forces
  size-based eviction during a live investigation, evicted partitions
  are out of reach for that investigation. This is acceptable for
  persona A; the trade-off is documented and operators are encouraged
  to export critical slices before they age out.

## Requirements *(mandatory)*

The PRD's `FR-NNN` numbering is preserved verbatim so traceability
between PRD § and spec § is direct.

### Functional Requirements

#### Architecture & Deployment

- **FR-001**: A new BFF service MUST be introduced as the dashboard's
  fifth service binary, with its internals namespaced beneath an
  internal package.
- **FR-002**: The frontend MUST live in a self-contained project
  directory with its own dependency manifest, build configuration,
  type configuration, lint configuration, formatter configuration, and
  containerisation manifest.
- **FR-003**: The frontend MUST be served as static assets by an
  HTTP server container; that container MUST reverse-proxy `/api/*`
  to the BFF.
- **FR-004**: The BFF MUST fan out to the three existing backend
  services over HTTP. It MUST NOT access their databases directly.
- **FR-005**: A new Kustomize overlay MUST provide the dashboard's
  Deployment, Service, ConfigMap, NetworkPolicy, and Ingress
  resources for both the static-asset container and the BFF.
- **FR-006**: The dashboard's NetworkPolicy MUST restrict BFF egress
  to only the three backend services; ingress MUST come only from the
  static-asset pod.
- **FR-007**: The BFF MUST follow the existing observability pattern:
  structured logging, OpenTelemetry traces and metrics, and `/healthz`
  / `/readyz` endpoints.
- **FR-008**: All new HTTP endpoints on existing services (the
  `FR-120` series) MUST conform to the existing routing-and-middleware
  pattern (request id, request logging, panic recovery,
  OTel-instrumented HTTP).
- **FR-009**: The dashboard MUST NOT require HA in v1; a single
  replica per container is acceptable.

#### Operator Authentication & Identity

- **FR-010**: The BFF MUST extract operator identity from configurable
  HTTP headers (default: `X-Forwarded-User` for name,
  `X-Forwarded-Email` for optional email).
- **FR-011**: In default production mode, requests arriving without
  the configured identity header MUST be rejected with
  `401 Unauthorized`.
- **FR-012**: A `--dev-operator=<name>` CLI flag MUST synthesize the
  identity for localhost development. Its presence MUST be logged at
  startup.
- **FR-013**: The static-asset container MUST preserve the upstream
  reverse proxy's `X-Forwarded-*` headers and pass them through. It
  MUST NOT generate them itself.
- **FR-014**: Operator identity MUST be threaded into every downstream
  backend call as the operator-name and operator-email HTTP headers
  (`X-Agentkeeper-Operator-Name`, `X-Agentkeeper-Operator-Email`).
  Backend services MUST read these headers for audit attribution.
- **FR-015**: The dashboard MUST NOT implement password storage,
  session cookies, login forms, password reset flows, or any other
  IAM surface. All identity is delegated to the upstream reverse
  proxy.
- **FR-016**: The specific upstream reverse-proxy choice is
  deployment-specific; deployment documentation MUST include a
  reference example.
- **FR-017**: All upstream-authenticated operators MUST be granted
  equivalent privileges on the dashboard, including every destructive
  capability (delete client, revoke role, revoke path rule, revoke
  API key, create / revoke credentials, revoke single session, revoke
  all sessions for a client). The dashboard MUST NOT implement
  role-based, attribute-based, or per-operator authorization in v1;
  the trusted-network posture and the upstream reverse proxy are the
  sole authorization boundary. The two-event audit pattern (FR-100,
  FR-102) is the compensating accountability layer. Per-operator
  authorization is an explicit v2 concern.

#### Frontend Stack & Conventions

- **FR-020**: The frontend MUST use a single, fixed UI-component
  library plus a single, fixed utility-styling system; the specific
  combination is pinned by the parent PRD.
- **FR-021**: Frontend tests MUST run under a single, fixed test
  runner with a DOM emulator and the standard component-testing
  library; the specific combination is pinned by the parent PRD.
- **FR-022**: Linting and formatting MUST use a single, fixed toolchain
  pinned by the parent PRD.
- **FR-023**: The frontend container MUST ship a `Dockerfile`, an
  HTTP-server config, and an entrypoint script that supports
  runtime injection of the BFF base URL via environment-variable
  substitution.
- **FR-024**: Style convention: the UI-component library MUST own
  visual components (buttons, tables, modals, date pickers,
  notifications, etc.); the utility-styling system MUST be used only
  for layout (flex, grid, spacing, responsive breakpoints). Using the
  utility system to restyle component-library internals is prohibited.
  A short convention document MUST live in the frontend project.
- **FR-025**: The frontend MUST pick a router at implementation time;
  the parent PRD names a recommended default and an acceptable
  alternative.
- **FR-026**: All filter state on the Audit and Sessions tabs MUST be
  synchronised to URL query parameters to enable bookmarking, deep
  linking, and cross-tab drill-down.
- **FR-027**: Client-side data fetching MUST be configured to
  re-validate on focus and on reconnect by default, with explicit
  per-hook polling intervals on the Sessions and Audit tabs.
- **FR-028**: Every BFF response consumed by the SPA MUST be validated
  against a typed schema at the fetcher boundary; validation failures
  MUST surface as operator notifications and be logged with the raw
  payload.
- **FR-029**: The frontend project MUST expose at minimum these
  scripts: dev, build, lint, format, preview, test, watch-test, and
  coverage-test.

#### Users Tab — Client Lifecycle

- **FR-030**: A list page MUST show all registered clients in a
  paginated, sortable, filterable table with columns: display name,
  truncated id with copy affordance, status, created-at, updated-at,
  active-session count.
- **FR-031**: The list page MUST support free-text search by display
  name and exact-match filter by status (`active`, `suspended`,
  `deleted`).
- **FR-032**: A "Register Client" action MUST open a modal form
  (display name required, optional metadata key-value pairs); on
  success, the UI MUST navigate to the client detail page.
- **FR-033**: Clicking a list row MUST navigate to the client detail
  page at `/users/{clientId}`.
- **FR-034**: The detail page MUST display a header (display name,
  UUID with copy, status badge, created-at, updated-at) and five
  sub-sections: Overview, Roles, Path Rules, API Keys, Sessions.
- **FR-035**: The Roles sub-section MUST list assigned roles and
  provide "Assign Role" (picks from the existing role catalog) and
  per-row "Revoke Role" with confirmation.
- **FR-036**: The Path Rules sub-section MUST list granted path rules
  and provide "Grant Path Rule" (pattern input) and per-row
  "Revoke Path Rule" with confirmation.
- **FR-037**: The API Keys sub-section MUST list API-key metadata
  only (id, prefix, created-at, expires-at, status); MUST provide
  "Create API Key" that displays the raw key exactly once in a
  high-contrast modal that requires explicit "I have saved this key"
  confirmation before dismissal; MUST provide per-row "Revoke".
- **FR-038**: The Credentials sub-section MUST provide "Create
  Credentials" that displays the one-time secret exactly once in the
  same modal pattern as API keys.
- **FR-039**: The Sessions sub-section MUST show this client's active
  sessions summary and provide "Revoke All Sessions" with a typed
  confirmation. Per-session revoke is on the Sessions tab (FR-054).
- **FR-040**: The detail page MUST provide a "Delete Client"
  header-level destructive action with a typed-confirmation modal; on
  success the UI MUST navigate back to the list.
- **FR-041**: Every mutation (create / delete client, assign / revoke
  role, grant / revoke path rule, create / revoke API key, create
  credentials, revoke all sessions) MUST trigger an operator
  notification and re-validate the relevant client-side cache.
- **FR-042**: Out of scope for v1: role-catalog CRUD; client suspend /
  unsuspend.

#### Sessions Tab

- **FR-050**: The default view MUST show currently active sessions
  (status active and not expired), grouped by client. Each row
  summarises: client display name + id, session count, earliest
  created-at, latest expires-at, latest last-activity, latest
  rotation timestamp (if count > 1).
- **FR-051**: Each grouped row MUST be expandable to reveal individual
  sessions with: truncated session id, status, created-at (absolute +
  relative), expires-at (absolute + countdown), last-activity-at,
  API-key prefix.
- **FR-052**: A top-level toggle MUST switch between "Active only"
  (default) and "Recent (24 h)" views; the 24 h view MUST include
  expired and revoked sessions.
- **FR-053**: The tab MUST support polling at user-selectable
  intervals (5 s / 15 s / 30 s / 60 s / manual) with a default of 15
  s; the choice MUST persist per operator across visits.
- **FR-054**: Each individual session row MUST have a "Revoke" action
  calling the new `DELETE /v1/sessions/{sessionId}` endpoint
  (FR-122).
- **FR-055**: Each grouped row MUST have a "Revoke All Sessions for
  Client" action calling the existing `DELETE /v1/sessions/by-client/
  {clientId}` endpoint.
- **FR-056**: Clicking a session row MUST open a side panel with full
  session detail, a "Revoke" button, and a "View audit events for this
  session" button.
- **FR-057**: "View audit events" MUST navigate to the Audit tab
  pre-filtered by `target_id=<sessionId>` and `target_type=session`.
- **FR-058**: Filtering MUST be available by client (dropdown search)
  and by status (multi-select; only meaningful in 24 h view).
- **FR-059**: Filter state MUST be URL-synced (FR-026).

#### Audit Tab — Filters, Presentation, Live Tail, Export, Saved Views

- **FR-070**: The tab MUST expose 11 filters mapping 1:1 to the audit
  Event schema: actor.type / actor.id / actor.name / action /
  target.type / target.id / target.name / result.status /
  correlation_id / source.service / time_range.
- **FR-071**: A time range MUST always be present on every query.
  Default last 24 hours; maximum 7 days per query (enforced
  client-side and server-side).
- **FR-072**: Filter state MUST be URL-synced (FR-026) to support
  bookmarking, shareable links, and cross-tab drill-down (FR-057).
- **FR-073**: Pagination MUST be cursor-based on
  `(timestamp DESC, id DESC)`. Default page size 50.
- **FR-074**: The tab MUST display the result count and query elapsed
  time alongside the results.
- **FR-075**: V1 MUST NOT implement full-text search; the filter UI
  MUST NOT expose a free-text search input.
- **FR-076**: The results table MUST show columns: timestamp
  (absolute + relative tooltip), actor (type icon + name), action,
  target (type + name), result.status (coloured badge), correlation
  id (truncated + copy).
- **FR-077**: Clicking a row MUST open a side panel with the full
  event: every field flattened, metadata as a key-value list, raw
  JSON via "Copy JSON".
- **FR-078**: The side panel MUST include "Group by correlation ID"
  to re-query the tab pre-filtered by correlation id; the operator-
  intent and service-primitive pair MUST surface naturally in that
  result set.
- **FR-079**: A "Live tail" toggle MUST activate 2-second polling via
  the `after_id` cursor semantics of `GET /v1/events`.
- **FR-080**: Live tail MUST prepend new events to the top of the
  table without clearing existing results.
- **FR-081**: Live tail MUST preserve the currently active filters.
- **FR-082**: Live tail MUST auto-disable after 10 minutes of
  continuous operation; the operator may re-enable it.
- **FR-083**: Export MUST offer CSV and JSONL formats.
- **FR-084**: Export MUST stream from `GET /v1/events/export?format=
  {csv|jsonl}&<filters>` (FR-125) and MUST NOT require loading the
  full result set into browser memory.
- **FR-085**: Exported filenames MUST follow
  `audit-YYYYMMDD-HHMMSS-{format}.{csv|jsonl}`.
- **FR-086**: Export MUST respect the current filter state (including
  time range) and MUST NOT bypass the 7-day window cap.
- **FR-087**: Operators MUST be able to save the current filter state
  as a named view, persisted in browser-local storage keyed by the
  operator name from the identity header.
- **FR-088**: A "Saved views" dropdown MUST list, apply, rename, and
  delete saved views.
- **FR-089**: Saved views MUST NOT be synchronised to a server in v1.

#### Operator-Action Auditing (Two-Event Pattern)

- **FR-100**: Every operator-initiated mutation MUST produce two audit
  events linked by a shared `correlation_id`: a BFF-side
  "operator intent" event and the existing service-level primitive
  event.
- **FR-101**: The BFF MUST generate or reuse a correlation id per
  operator request (preferring reuse of the existing request-id
  middleware) and propagate it to downstream backend calls via a
  standard HTTP header.
- **FR-102**: The new action verb namespace is the canonical, exhaustive
  list below; every operator-intent emit MUST use one of these strings
  verbatim and no others:
  `operator.client.create`, `operator.client.delete`,
  `operator.role.assign`, `operator.role.revoke`,
  `operator.pathrule.grant`, `operator.pathrule.revoke`,
  `operator.apikey.create`, `operator.apikey.revoke`,
  `operator.credential.create`, `operator.credential.revoke`,
  `operator.session.revoke`, `operator.sessions.revoke_all`,
  `operator.audit.export`. The `pathrule` segment is one token (no
  underscore) and the `credential` segment is singular for both
  `create` and `revoke`; supporting LLD artefacts (data-model,
  contracts, plan) MUST mirror these strings byte-for-byte.
- **FR-103**: The BFF MUST emit operator-intent events via the
  existing `POST /v1/events` ingest endpoint on the auditor.
- **FR-104**: BFF audit emission MUST survive downstream failures: the
  operator-intent event MUST be emitted regardless of downstream
  outcome, and MUST carry `result.status` reflecting the actual
  outcome (`success` / `error` / `denied`).
- **FR-105**: V1 audit scope: every mutation MUST emit audit events;
  read operations MUST NOT.
- **FR-106**: Viewing the audit trail itself MUST NOT be audited in
  v1. **Explicit exception — audit-trail export (FR-083..FR-086):**
  because exporting the trail to CSV/JSONL exfiltrates audited data
  outside the auditor, the BFF (and only the BFF) MUST emit
  `operator.audit.export` on every export request (success and
  failure paths, per FR-104), with metadata limited to the
  FR-108-allowlisted fields `{format, filter_summary}` (no raw filter
  values, no exported event bodies). The `client-auditor` itself
  still does NOT emit a paired event for the export endpoint — there
  is no audit-of-audit recursion.
- **FR-107**: Existing backend services MUST extract operator
  identity from the operator-name and operator-email headers
  (FR-014) and set `actor.type=operator`, `actor.name=<operator>` on
  their own audit events when present, defaulting to
  `actor.type=system` when absent.
- **FR-108**: Raw secret materials surfaced once-per-creation by
  FR-037 (API keys) and FR-038 (credentials) MUST NOT appear in:
  (a) BFF request- or response-logging output for the API-key and
  credentials endpoints (and their downstream session-manager
  equivalents);
  (b) OpenTelemetry trace attributes or span events on those
  endpoints (no `http.request.body` / `http.response.body` span
  attributes);
  (c) operator-intent audit-event metadata (only the resource
  identifier — UUID and prefix — may be recorded);
  (d) the corresponding service-primitive audit event metadata
  emitted by `session-manager` (same redaction discipline);
  (e) frontend operator notifications referencing those creations.

#### Backend Additions (Existing Services)

- **FR-120**: `client-admin` MUST add `GET /v1/clients` supporting
  cursor or offset pagination, multi-value `status` filter,
  free-text `name` substring search, and a `page_size` (default 50,
  max 200). The single-client JSON shape is preserved within an
  envelope `{items, next_cursor}`.
- **FR-121**: `session-manager` MUST add `GET /v1/sessions`
  supporting `client_id` filter, multi-value `status` filter,
  required `time_range` (max 7 days), cursor pagination, and an
  `order_by` defaulting to `(client_id ASC, created_at DESC)` to
  support client-grouping in the UI.
- **FR-122**: `session-manager` MUST add
  `DELETE /v1/sessions/{sessionId}` for per-session revocation; this
  MUST emit an audit event with `target.type=session`,
  `target.id=sessionId`.
- **FR-123**: `client-auditor` MUST add `GET /v1/events` supporting
  the 11 filters (FR-070), cursor pagination on
  `(timestamp DESC, id DESC)`, required `time_range` with the 7-day
  cap, an `after_id` cursor for live-tail, and `page_size` (default
  50, max 500).
- **FR-124**: The `after_id` parameter MUST return only events with
  `(timestamp, id)` greater than the cursor, in chronological
  ascending order.
- **FR-125**: `client-auditor` MUST add
  `GET /v1/events/export?format={csv|jsonl}&<filters>` as a
  streaming endpoint with `Content-Type: text/csv` or
  `application/x-ndjson` and `Content-Disposition: attachment`.
  Streaming MUST avoid buffering the full result set in memory.
- **FR-126**: The CSV export MUST flatten the event schema to
  columns: id / timestamp / schemaVersion / action / actor.id /
  actor.type / actor.name / actor.roles (joined by `;`) /
  target.id / target.type / target.name / result.status /
  result.reason / source.service / source.instance /
  correlationId / metadata (JSON-encoded). The JSONL export MUST be
  1:1 with the on-disk JSONL format (lossless).
- **FR-127**: The query engine in `client-auditor` MUST be a
  file-scan implementation in v1, with a clean seam for a future
  search backend without changing the HTTP contract.
- **FR-128**: `specs/001-client-auditor/spec.md` §201 (audit log
  querying out of scope) MUST be formally overturned; this spec is
  the new authority. A cross-reference note MUST be added to
  `specs/001-client-auditor/spec.md`.

#### Audit Retention

- **FR-140**: `client-auditor` MUST implement audit-log retention
  with both time-based and size-based limits; whichever limit is hit
  first triggers cleanup.
- **FR-141**: Default time limit 90 days; default size limit 10 GB.
  Both MUST be configurable.
- **FR-142**: A retention cleanup goroutine MUST run on a
  configurable interval (default daily). It MUST walk the audit
  directory and unlink whole partitioned files whose date partition
  is older than the threshold or that push total on-disk size over
  the limit (oldest-first).
- **FR-143**: Cleanup MUST emit a structured log entry at INFO on
  every file deletion: file path, partition, reason
  (`max_age` | `max_size`), bytes deleted, bytes remaining.
- **FR-144**: An OpenTelemetry counter MUST be incremented per
  deletion.
- **FR-145**: Cleanup failures MUST NOT crash the auditor; they
  MUST log at ERROR and continue on the next schedule.

#### Observability & Testing

- **FR-150**: The BFF MUST emit OpenTelemetry metrics for: per-
  endpoint request rate and latency, per-backend downstream call rate
  and latency, operator-action audit emission count and error rate.
- **FR-151**: The BFF MUST emit OpenTelemetry traces covering the
  full fan-out (incoming request → downstream service calls).
- **FR-152**: Unit tests MUST cover: BFF fan-out aggregation,
  operator-identity header extraction, operator-event emission
  (including the failure-path emission from FR-104), correlation-id
  propagation, CSV/JSONL encoder.
- **FR-153**: System tests (Testcontainers) MUST cover the full
  stack end-to-end (database + four backends + BFF), exercise the
  Users-tab onboarding flow (US-1), and assert that paired
  operator + service audit events exist with matching correlation
  ids.
- **FR-154**: Frontend tests MUST cover: SWR fetcher schema
  validation, URL-filter-state sync on the Audit tab, session-
  grouping collapse/expand, saved-view persistence round-trip, the
  typed-confirmation modal for Delete Client.
- **FR-155**: Coverage targets: ≥80% line coverage for the new BFF
  Go package; ≥70% line coverage for frontend components.
- **FR-156**: The `Makefile` MUST gain `dashboard-build`,
  `dashboard-lint`, `dashboard-test` targets; existing Go targets
  MUST pick up the new BFF without changes.

### Cross-Cutting Constitution Requirements

These FRs are required by the Agentkeeper Constitution v1.0.0 and are
enumerated here so the LLD review can validate them as testable items
of the spec rather than implicit standards.

- **FR-200**: All errors MUST be handled explicitly; silent failure,
  best-effort masking, and dropped audit/authorization outcomes are
  prohibited (Constitution §V).
- **FR-201**: Each user story MUST have at least one passing
  end-to-end system test using Testcontainers (Constitution §I,
  §Delivery Workflow).
- **FR-202**: Plans for this feature MUST identify the security
  impact, the observability impact, and any simpler alternative for
  every introduced complexity (Constitution §Delivery Workflow).
- **FR-203**: The validation gates `make fmt`, `make lint`,
  `make test`, `make test-system`, and `make vulncheck` MUST pass
  before this feature is considered complete (Constitution
  §Delivery Workflow).
- **FR-204**: Runtime behaviour MUST be deployable on Kubernetes,
  with configuration and dependency assumptions explicit
  (Constitution §Delivery Workflow).

### Key Entities

- **Operator**: an authenticated human acting on the dashboard.
  Identified solely by the configured identity headers (default
  `X-Forwarded-User` / `X-Forwarded-Email`). The dashboard does not
  persist operator records; identity is per-request and is sourced
  from the upstream reverse proxy.
- **Client**: existing entity from `client-admin` (display name,
  UUID, status, created-at, updated-at, metadata). Surfaced
  read/write via the dashboard's Users tab.
- **Role / Path Rule / API Key / Credential**: existing child
  entities of Client; the dashboard surfaces their list / create /
  revoke operations.
- **Session**: existing entity from `session-manager` (UUID,
  client UUID, status, created-at, expires-at, last-activity-at,
  optional API-key prefix). Surfaced via the Sessions tab.
- **Audit Event**: existing entity from `client-auditor`
  (`pkg/audit/event.go`: id, timestamp, schemaVersion, action,
  actor, target, result, source, correlationId, metadata). The
  dashboard's Audit tab is a read view; the BFF is also a *writer*
  of new events with `actor.type=operator` (FR-100, FR-103).
- **Operator-Intent Event** (new): a specialisation of Audit Event
  with `actor.type=operator`, an `operator.<verb>` action namespace
  (FR-102), and `metadata` constrained to non-secret data
  (FR-108). Always emitted by the BFF (FR-104) regardless of
  downstream success.
- **Saved View**: a named filter snapshot for the Audit tab,
  persisted in browser-local storage (FR-087). Out of band from any
  server.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001 — Onboarding speed**: an operator can complete the full
  Users-tab onboarding journey for a new client (register → assign
  role → grant path rule → create credentials → create API key) in
  under 60 seconds without touching `curl` or any shell.
- **SC-002 — Session revocation MTTR**: from observing a suspicious
  session in the Sessions tab to issuing the revocation, an operator
  can complete the action in under 10 seconds for a single session
  and under 20 seconds for revoke-all-for-client (including the
  typed confirmation).
- **SC-003 — Audit query responsiveness**: at the persona-A volume
  cap (≤200,000 events per day, ≤1.4 M events per 7-day query
  window), 95% of filtered audit queries return in under 1 second of
  perceived UI time, and the in-table query elapsed-time indicator
  is always visible.
- **SC-004 — Correlation completeness**: 100% of operator-initiated
  mutations produce a paired operator-intent + service-primitive
  audit event with the same correlation id; this is asserted by the
  US-1 system test (FR-153).
- **SC-005 — Secret-material redaction**: 0 occurrences of the raw
  API-key value or raw credential value across BFF logs,
  OpenTelemetry trace attributes, audit-event metadata, and
  frontend notifications, asserted by the US-1 system test (FR-153)
  and dedicated unit tests (FR-152).
- **SC-006 — Export integrity**: 100% of audit-export rows match the
  on-disk JSONL bytes for the JSONL format, and the CSV column
  contract from FR-126 is byte-identical across the system test
  fixture.
- **SC-007 — Identity rejection**: in production mode without
  `--dev-operator`, 100% of requests missing the configured
  identity header receive `401`; 0 such requests succeed.
- **SC-008 — Retention enforcement**: with `max_age=90 days` and
  `max_size=10 GB` defaults, the auditor's on-disk total never
  exceeds the size cap by more than one partition file's worth of
  bytes for longer than one cleanup interval, and no event older
  than the age cap is retained beyond the next cleanup interval.
- **SC-009 — Each user story has at least one passing end-to-end
  system test using Testcontainers** (Constitution §I).

## Assumptions

- **Trust posture**: Persona A (internal / small-team, trusted
  network, no compliance obligations). The trusted-network
  assumption is the basis for FR-017 (no in-product authZ) and
  FR-105 (no read-path auditing). A different posture (B/C) is
  explicitly out of scope and would require a fresh PRD.
- **Identity provider**: an upstream reverse proxy terminates SSO
  and emits the configured identity headers. The choice of upstream
  proxy (`oauth2-proxy`, Pomerium, Cloudflare Access, or
  equivalent) is a deployment decision; deployment documentation
  references one example.
- **Audit volume**: ≤200,000 events per day, ≤1.4 M events per
  7-day query, sustained. The scan-based query engine in v1
  (FR-127) is dimensioned for this; a higher volume warrants a
  search backend per the documented seam.
- **Browser**: the dashboard targets evergreen modern browsers
  (latest two stable major versions of the major engines). Older
  browsers are out of scope for v1.
- **Retention default acceptability**: 90 days time + 10 GB size
  satisfies persona A; deployments with stricter regulatory needs
  configure both downward.
- **Existing service contracts**: the dashboard depends on existing
  routes in `client-admin` (`/v1/clients`, `/v1/roles`, path-rules,
  authorize), in `session-manager` (sessions, credentials,
  api-keys), and in `client-auditor` (`POST /v1/events`,
  `POST /v1/events/batch`). New routes (FR-120 series) are additive
  and do not change existing contracts.
- **Spec-001 overturn**: FR-128 formally overturns
  `specs/001-client-auditor/spec.md` §201; the cross-reference note
  is part of this feature's deliverables.
- **No new persistent store**: the BFF MUST NOT introduce a new
  database in v1. Operator preferences (saved views, polling
  cadence) live in per-browser local storage; cross-device
  portability is a v2 concern.
- **Single-replica deployment**: per FR-009, single-replica is
  acceptable for v1; HA is a v2 concern.
- **No new external Go dependencies for the BFF**: the BFF MUST
  reuse the existing repo dependency set (the four-service
  observability stack, the standard router and config libraries,
  the standard testing libraries, and the audit package). New
  dependencies, if proposed by the plan, MUST be justified
  individually.
