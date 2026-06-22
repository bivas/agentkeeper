# Feature Specification: Client Auditor

**Feature Branch**: `001-client-auditor`
**Created**: 2026-04-12
**Status**: Draft
**Source PRD**: [AGE-18 PRD](/AGE/issues/AGE-18#document-prd)
**Board Approval**: [f6037a26](/AGE/approvals/f6037a26-a5c6-4c87-9555-a05b60e5a6fe)
**GitHub Issue**: [#3](https://github.com/bivas/agentkeeper/issues/3)

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Internal Service Emits Audit Events (Priority: P1)

As an internal Agentkeeper service (secret-broker, session-manager, client-admin),
I want to emit structured audit events to the client-auditor via a Go library call,
so that every security-relevant action is recorded without each service implementing
its own persistence logic.

**Why this priority**: This is the foundational use case. Without library-level event
emission, no other service can produce audit data. The entire audit trail depends on
this capability.

**Independent Test**: Can be fully tested by invoking the library with a valid audit
event and verifying the event appears in the durable store in the expected format.

**System Test Requirement**: A Testcontainers-based test starts the auditor, uses the
Go library to write a batch of valid events, then reads the output file to confirm
every event was persisted with correct structure and ordering.

**Acceptance Scenarios**:

1. **Given** the auditor is running, **When** a service writes a valid audit event via the library, **Then** the event is persisted durably and the call returns a unique event ID.
2. **Given** the auditor is running, **When** a service writes an event with missing required fields, **Then** the call returns a clear validation error and no partial data is written.
3. **Given** the auditor is running, **When** a service writes multiple events in a batch, **Then** all valid events are persisted and any invalid events are individually reported with reasons.

---

### User Story 2 — External Service Emits Audit Events via HTTP (Priority: P2)

As an external or sidecar service that cannot import Go libraries directly,
I want to send audit events over a JSON HTTP API,
so that I can participate in the audit trail without tight Go coupling.

**Why this priority**: Extends audit coverage beyond Go services. Without HTTP ingestion,
non-Go components are excluded from the audit trail.

**Independent Test**: Can be fully tested by sending a JSON POST request to the events
endpoint and verifying a 202 response, then confirming the event is on disk.

**System Test Requirement**: A Testcontainers-based test starts the auditor HTTP server,
sends single and batch events via HTTP, then reads the output directory to verify
persistence and correct JSON Lines formatting.

**Acceptance Scenarios**:

1. **Given** the HTTP server is running, **When** a client sends a valid JSON event to the single-event endpoint, **Then** it receives 202 Accepted with the generated event ID.
2. **Given** the HTTP server is running, **When** a client sends a malformed JSON event, **Then** it receives 400 Bad Request with structured per-field validation errors.
3. **Given** the HTTP server is running, **When** a client sends a batch of events, **Then** valid events are accepted and invalid events are individually reported (partial success).
4. **Given** the writer cannot accept events (disk full), **When** a client sends an event, **Then** it receives 503 Service Unavailable and the health endpoint reports unhealthy. *(Board Decision Q-5)*

---

### User Story 3 — Operator Configures Rotation Policies (Priority: P2)

As a platform operator deploying Agentkeeper on Kubernetes,
I want to configure audit file rotation by day boundary and by maximum file size,
so that I can control disk usage and align file boundaries with log shipping or
backup schedules.

**Why this priority**: Rotation prevents unbounded disk growth and enables operational
workflows (backups, log shipping) that depend on predictable file boundaries.

**Independent Test**: Can be tested by configuring rotation thresholds and generating
enough events to trigger both time-based and size-based rotation, then verifying new
files are created at the expected boundaries.

**System Test Requirement**: A Testcontainers-based test configures a small max file
size, writes events until rotation triggers, then verifies the directory contains
correctly named rotated files and the active file.

**Acceptance Scenarios**:

1. **Given** day-boundary rotation is enabled, **When** events span midnight UTC, **Then** a new file is created for the new day and the previous file is moved to the archive directory.
2. **Given** max file size is set to N bytes, **When** the active file exceeds N bytes, **Then** a new file is created and the sequence number increments.
3. **Given** both rotation policies are active, **When** either threshold is hit first, **Then** rotation triggers immediately.

---

### User Story 4 — Operator Reviews Audit Files (Priority: P3)

As a platform operator investigating a security incident,
I want audit files stored in a predictable directory layout with one-event-per-line
JSON formatting,
so that I can use standard tools (grep, jq, log shippers) to search and forward
audit data.

**Why this priority**: Incident response depends on being able to quickly locate and
parse audit data. This is lower priority because it's a consumption concern — the
data must first exist (P1/P2).

**Independent Test**: Can be tested by writing events and then using standard CLI
tools to parse the output files, verifying each line is valid self-contained JSON.

**System Test Requirement**: A Testcontainers-based test writes a variety of events,
then uses `jq` and `grep` inside the container to verify file format, directory layout,
and that each line is a complete JSON object.

**Acceptance Scenarios**:

1. **Given** events have been written, **When** an operator reads an audit file, **Then** each line is a complete, self-contained JSON object parseable by `jq`.
2. **Given** events have been written across multiple days, **When** an operator lists the audit directory, **Then** files follow a documented naming convention with date and sequence identifiers.

---

### User Story 5 — Concurrent Writers Do Not Corrupt Data (Priority: P1)

As the platform running multiple services concurrently,
I want the audit writer to handle concurrent event submissions safely,
so that no events are lost, interleaved, or corrupted under load.

**Why this priority**: Data integrity under concurrency is a non-negotiable correctness
requirement. Without it, the audit trail is unreliable for security investigations.

**Independent Test**: Can be tested by launching 50+ concurrent writers and verifying
every submitted event appears exactly once in the output, with no partial lines or
corruption.

**System Test Requirement**: A Testcontainers-based test spawns 50+ concurrent goroutines,
each writing a known set of events, then verifies the output files contain exactly
the expected total with no duplicates, missing entries, or malformed lines.

**Acceptance Scenarios**:

1. **Given** 50+ concurrent writers are active, **When** all writers complete, **Then** every submitted event appears exactly once in the audit files.
2. **Given** 50+ concurrent writers are active, **When** a file rotation occurs during writes, **Then** no events are lost or duplicated across the rotation boundary.

---

### Edge Cases

- What happens when the disk is full? The service returns HTTP 503, marks the health endpoint unhealthy, and lets the Kubernetes restart policy handle recovery. *(Board Decision Q-5)*
- What happens when the auditor receives events with an unknown schema version? Events with unknown versions are rejected at write time with a clear validation error.
- What happens during graceful shutdown while events are in flight? All buffered events are drained within a configurable timeout before the process exits.
- What happens when metadata contains sensitive values (tokens, passwords)? A sanitization step strips known sensitive key patterns and logs a warning.
- What happens when the batch endpoint receives more than 1000 events? The request is rejected to bound memory allocation.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST provide a Go library interface for writing individual and batched audit events to a durable append-only store.
- **FR-002**: System MUST provide a JSON HTTP API for ingesting single and batched audit events from services that cannot use the Go library directly.
- **FR-003**: System MUST validate every event against the canonical audit event schema before persistence, rejecting invalid events with structured per-field errors.
- **FR-004**: System MUST generate a unique UUID v4 identifier for each accepted event.
- **FR-005**: System MUST persist events in JSON Lines format (one complete JSON object per newline-delimited line) for compatibility with standard tools and log shippers.
- **FR-006**: System MUST support configurable file rotation by day boundary (UTC midnight) and by maximum file size (default 1 GB), with both policies independently active.
- **FR-007**: System MUST store audit files in a predictable directory layout with documented naming conventions (date and sequence identifiers).
- **FR-008**: System MUST handle concurrent event submissions from 50+ writers without data loss, interleaving, or corruption.
- **FR-009**: System MUST default to fsync per-event for durability, with batched fsync remaining configurable for throughput-sensitive deployments. *(Board Decision Q-4)*
- **FR-010**: System MUST defer HTTP API authentication to the service mesh layer. No application-level auth is required in the initial version. *(Board Decision Q-1)*
- **FR-011**: System MUST return HTTP 503 and mark the health endpoint unhealthy when disk is full or the writer cannot accept events. Recovery is delegated to Kubernetes restart policy. *(Board Decision Q-5)*
- **FR-012**: System MUST provide a health check endpoint that reports writer status, current file, and file size.
- **FR-013**: System MUST sanitize event metadata to strip known sensitive key patterns (containing "secret", "token", "password", "key") and log a warning when sanitization occurs.
- **FR-014**: System MUST support partial success on batch ingestion — valid events are persisted while invalid events are individually reported.
- **FR-015**: System MUST enforce a maximum of 1000 events per batch request to bound memory allocation.
- **FR-016**: System MUST drain all buffered events within a configurable timeout during graceful shutdown, ensuring no silent data loss.
- **FR-017**: System MUST handle all errors explicitly and MUST NOT silently ignore, suppress, or drop failures.
- **FR-018**: System MUST emit structured logs, metrics, and traces for the primary flow and critical failure paths (per Constitution §V).
- **FR-019**: System MUST preserve clear separation between transport, application, domain, and infrastructure concerns (library-first design with thin HTTP wrapper).
- **FR-020**: System MUST support deployment on Kubernetes with PersistentVolumeClaim-backed storage and Kustomize-based manifests.

### Key Entities

- **Audit Event**: The core data unit representing a security-relevant action. Contains actor, action, target, result, source, and optional correlation metadata. Conforms to a versioned canonical schema.
- **Actor**: The entity that performed the action — a client, agent, operator, or system process. Identified by a canonical ID and type, with optional roles held at the time of the event.
- **Target**: The resource acted upon — a secret, client, session, role, or provider. Identified by ID and type, with optional human-readable name (logical names only, never backend paths).
- **Result**: The outcome of the action — success, denied, or error — with an optional reason for non-success outcomes.
- **Source**: The service that emitted the event, identified by service name and optional instance identifier for pod-level correlation.
- **Audit File**: A JSON Lines file containing a sequence of audit events. Subject to rotation by day boundary or size threshold. Stored in a predictable directory layout.
- **Rotation Policy**: Configuration governing when audit files are rotated. Two independent dimensions: time-based (day boundary) and size-based (max bytes per file).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Internal services can emit audit events via the Go library with sub-millisecond call latency (time to enqueue, not including fsync).
- **SC-002**: External services can emit audit events via HTTP and receive a response within the configured write timeout.
- **SC-003**: System handles 50+ concurrent writers with zero data loss, zero corruption, and zero duplicate events.
- **SC-004**: File rotation triggers correctly at day boundaries and size thresholds with no events lost across rotation boundaries.
- **SC-005**: An operator can parse any audit file with standard tools (`jq`, `grep`) — every line is valid self-contained JSON.
- **SC-006**: The health endpoint accurately reflects writer status and transitions to unhealthy within one check interval when the writer cannot accept events.
- **SC-007**: Graceful shutdown drains all buffered events — no accepted events are lost during normal termination.
- **SC-008**: All 9 acceptance criteria from the source GitHub issue are covered by passing tests.
- **SC-009**: Each user story has at least one passing end-to-end system test using Testcontainers.

## Assumptions

- The Agentkeeper platform is deployed on Kubernetes with PersistentVolumeClaim support and a storage class that honors fsync semantics.
- Internal consumers are Go services that can import the audit library directly. Non-Go consumers use the HTTP API.
- Authentication on the HTTP API is deferred to the service mesh (Board Decision Q-1). A CISO review is planned for a future stage.
- Audit log querying, retention/cleanup, remote log shipping, encryption at rest, and a read API are all out of scope for this feature (PRD §11). **Note:** Feature 016 (`016-events-query-endpoint`) overturns this exclusion by adding `GET /v1/events`.
- The `Auditor` interface enables future backend implementations (e.g., database) but only file persistence is in scope.
- The schema version field enables forward-compatible evolution; breaking changes require a major version bump with a documented migration path.
- Configuration is loaded with environment variable override precedence over config file values.
- Batch endpoint max is 1000 events per request; this limit may be adjusted based on production observation.
