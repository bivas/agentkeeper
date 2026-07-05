# Data Model: MCP Secret Access, Audit Trail & Revocation Demo on kind

**Feature**: `033-mcp-secrets-demo` | **Date**: 2026-07-05 | **Spec**: [spec.md](./spec.md)

This feature introduces **no new persistent data model** (spec Assumptions; plan
Technical Context). It composes existing services, the existing seeding mechanism, and
existing audit/authorization/identity behaviour. The "entities" below are the
**demo-scenario fixtures and runtime artifacts** — the things the orchestration script
creates, references, and asserts on. They map the spec's Key Entities to concrete,
already-shipped storage and API shapes. No migrations, no schema changes.

---

## E1 — Demo Secret

A named secret at a logical path, seeded encrypted-at-rest via the existing
`secret-seeder` Job (file provider AES-GCM envelope; first byte `0x02`).

| Field | Value / Rule |
|-------|--------------|
| `path` | one of the three fixed demo paths (below) |
| `value` (or `value_base64`) | demo-only, non-sensitive placeholder text |
| domain | the path prefix (`payments` or `reporting`) — the authorization scope root |
| storage | `secret-broker-secrets` PVC, written by `secret-seeder` from `seeds.yaml` |
| encryption | AES-256-GCM at rest (seeder mounts `secret-broker-encryption-key`) |

**Fixed set (exactly three — FR-003)**:

| # | `path` | domain | notes |
|---|--------|--------|-------|
| 1 | `payments/db-password` | `payments` | read by payments-agent (allowed) |
| 2 | `payments/api-token` | `payments` | read by payments-agent (allowed) |
| 3 | `reporting/quarterly-report-key` | `reporting` | payments-agent read is **denied** |

**Source of truth & doc-parity (FR-020 / SC-008)**: added to
`deploy/kustomize/dev/kind/seeds.yaml` (deployed) **and** mirrored in
`examples/data/seeds.yaml` (reference). Both files MUST contain the identical demo
entries. Seeder is idempotent (overwrites on each run), so re-seeding is safe (FR-016).

**Validation / invariants**:
- Values are placeholders only (the seeds files are committed & world-readable;
  `examples/data/README.md` forbids real secrets).
- A missing seed surfaces at read time as a broker `secret_not_found` → the demo maps
  it to a `✗ read-secret` diagnostic pointing at the seed Job (edge case
  "Missing/failed seeding").

---

## E2 — Demo Agent (client)

An onboarded client identity that accesses secrets over MCP. Created through the real
Dashboard-BFF onboarding flow (research Decision 3).

| Field | Value / Rule |
|-------|--------------|
| presenter-facing name | `payments-agent` / `reporting-agent` (conceptual labels in narration) |
| `displayName` (actual) | `payments-agent-<epoch>` / `reporting-agent-<epoch>` (unique per run — FR-016/SC-003) |
| `client_id` | UUID assigned by client-admin on register; the audit `actor_id` for this agent's events |
| path rule | `payments/*` (payments-agent) · `reporting/*` (reporting-agent) — see E3 |
| credential secret | minted via `POST /api/users/{id}/credentials`; held in a shell var only, never logged |
| API key | minted via `POST /api/users/{id}/api-keys` → `{ id, key, key_prefix, status }`; `key` is one-time, never logged |

**Fixed set (two — FR-004)**:

| Agent | Authorized scope | Reads in demo |
|-------|------------------|---------------|
| `payments-agent` | `payments/*` | `payments/db-password` ✓, `payments/api-token` ✓, `reporting/quarterly-report-key` ✗ (denied) |
| `reporting-agent` | `reporting/*` | onboarded to prove the two-domain setup; no read required by the FRs |

**State transitions (payments-agent API key)**:

```
[created/active] --(reads succeed via MCP)--> [active]
       |
       | DELETE /api/users/{id}/api-keys/{keyId}   (FR-008)
       v
   [revoked] --(broker revalidation loop, ≤ ~5s)--> identity degraded
       |
       v
   subsequent MCP secret-get --> identity_invalid (blocked, no value) (FR-009)
```

**Lifecycle artifacts held only in memory (never persisted to logs/files)**: raw API
key, credential secret, ephemeral MCP session token. These are the "secret" values the
security clause forbids emitting.

---

## E3 — Path Rule

The authorization scope binding an agent to a path prefix; owned by client-admin,
created via the BFF `POST /api/users/{id}/path-rules`.

| Field | Value / Rule |
|-------|--------------|
| `pattern` | `payments/*` (payments-agent) · `reporting/*` (reporting-agent) |
| `id` | UUID returned on create |
| effect | broker authorization admits a secret path iff a matching rule exists (allow); absence ⇒ `secret.access.denied` |

Invariant that the demo *proves*: the payments-agent's `payments/*` rule permits both
`payments/*` reads and **denies** `reporting/quarterly-report-key` (US2 / FR-006).

---

## E4 — Audit Event (observed, not authored)

A recorded outcome of a demo action, emitted by the owning service and queried back
through the Dashboard BFF audit read path (`GET /api/audit/events` → client-auditor
`GET /v1/events`). The demo **reads/asserts** these; it does not define their schema
(that is the auditor's, `specs/016-events-query-endpoint`). Action strings are pinned
against source (research Decision 5).

| Demo moment | `action` | `source.service` | `result.status` | Match fields the demo filters on |
|-------------|----------|------------------|-----------------|----------------------------------|
| Allowed read (db-password) | `secret.access` | `secret-broker` | `success` | `actor_id`=payments client_id · `target_id`=`payments/db-password` |
| Allowed read (api-token) | `secret.access` | `secret-broker` | `success` | `actor_id`=payments client_id · `target_id`=`payments/api-token` |
| Denied read | `secret.access.denied` | `secret-broker` | `denied` | `actor_id`=payments client_id · `target_id`=`reporting/quarterly-report-key` |
| Key revocation | `apikey.revoked` | `session-manager` | success | `target_type`=`api_key` · `target_id`=revoked key id |
| Revoked identity detected (blocked) | `mcp.identity.revoked` | `secret-broker` | `revoked` | `actor_id`=payments client_id · `action`=`mcp.identity.revoked` |

**Correlation model**: the demo correlates by **`actor_id` (the agent's `client_id`)
+ `action` + `result_status`** within a time window bracketing the run — the MCP
secret-get tool mints its own per-request `correlationId`, so the demo cannot pre-set
one for those events (research Decision 5).

**Nuance (drives the audit contract)**: a *blocked* MCP call emits **no**
`secret.access.*` event — the handler returns `identity_invalid` from
`CurrentSession()` before invoking `svc.Access`. The blocked state is instead evidenced
by the single `mcp.identity.revoked` event from the revalidation loop. The demo must
close the MCP session gracefully so that async event drains to client-auditor before
process exit.

**Query window**: `GET /v1/events` requires `start`/`end` (RFC3339, `end - start ≤ 7
days`); the demo uses a window padded around the run (e.g. `now-2m` .. `now+2m`), as
`smoke.sh` does.

---

## E5 — Demo Configuration Override

Deployment-scoped settings applied only for the demo; the sole tuning delta is the
shortened caller-identity revalidation interval.

| Field | Value / Rule |
|-------|--------------|
| key | `identity.revalidation_interval` |
| demo value | `"5s"` (target ~5s so revoke-to-blocked is presentable live — FR-011/SC-004) |
| production/base value | `"60s"` (unchanged — `deploy/kustomize/dev/kind/configs/secret-broker-config.yaml`) |
| home | `deploy/kustomize/e2e/mcp-demo/configs/secret-broker-config.yaml` via `configMapGenerator` `behavior: merge` (FR-012/SC-007) |
| effect scope | takes effect only for the exec'd `secret-broker --mode mcp` process (the deployed broker runs HTTP mode, where the interval is unused) — inherently demo-scoped |

**Invariant (SC-007)**: applying the demo has **no** effect on production configuration
defaults; the override exists only in the demo overlay. The render gate asserts the
merged broker config carries `5s` and that the base/`e2e/file` render still carries the
default.

---

## Relationships (scenario graph)

```
Demo Secret (E1) ──seeded by── secret-seeder Job ──into── secret-broker PVC
      │                                                          │
      │ path prefix == domain                                    │ read over MCP (E?)
      ▼                                                          ▼
Path Rule (E3) ──authorizes── Demo Agent (E2) ──API key──▶ secret-broker --mode mcp
                                     │                          (persistent stdio session,
                                     │ DELETE api-key (E2)       revalidation @ 5s = E5)
                                     ▼
                              Audit Event (E4) ◀── emitted by broker / session-manager
                                     ▲
                                     │ queried via GET /api/audit/events (BFF)
                              Presenter / kind system test
```
