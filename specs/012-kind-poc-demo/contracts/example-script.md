# Contract: `kind/scripts/example.sh`

**Feature**: 012-kind-poc-demo
**Caller**: `make kind-example`
**Stability**: DEV-only.

## Synopsis

```bash
bash kind/scripts/example.sh
```

No CLI arguments. All inputs come from environment variables.

## Environment

| Variable | Default | Purpose |
|---|---|---|
| `KIND_PORT_BROKER` | `8080` | Host port for the secret-broker forward. |
| `KIND_PORT_ADMIN` | `8081` | Host port for the client-admin forward. |
| `KIND_PORT_SESSION` | `8082` | Host port for the session-manager forward. |
| `KIND_PORT_AUDITOR` | `8088` | Host port for the client-auditor forward. |
| `EXAMPLE_SECRET_PATH` | `demo/example` | Logical path of the seeded secret to read. |
| `EXAMPLE_CLIENT_DISPLAY_NAME` | `kind-demo-<timestamp>` | Display name for the demo client (timestamp makes re-runs distinguishable). |
| `EXAMPLE_TIMEOUT_S` | `30` | Total wall-clock budget for the full flow (SC-001). |

## Required host tooling

- `bash` ≥ 4 (already required by preflight).
- `curl` (universally available; not in preflight today — will be added if missing).
- `jq` (added to preflight by this feature).

## Preflight (within the script, before any mutating call)

1. For each of the four `KIND_PORT_*` endpoints, `curl --fail --max-time 2 --ipv6 http://localhost:<port>/healthz`. On any failure, exit `2` with:
   ```text
   kind-example: ✗ preflight failed — :<port>/healthz unreachable
                 next:   make kind-port-forward  (or  make kind-port-forward-bg)
   ```
2. Verify `jq --version` succeeds. On failure, exit `2` with the per-OS install hint.

The script MUST use `--ipv6` on all `curl` calls to match how Go binaries bind on macOS (Go binds `*` which resolves to `::`; macOS `localhost` resolves to IPv4 first).

## Step sequence

The script drives six sequential HTTP calls. Each step emits a `▶ <step>` line at start and a `✓ <step>` line at success, then continues. On any failure, emits `✗ <step>: <reason>` and exits 1.

| # | Step name | HTTP call | Success criterion |
|---|---|---|---|
| 1 | `register-client` | `POST :${KIND_PORT_ADMIN}/v1/clients` with `{"displayName":"<EXAMPLE_CLIENT_DISPLAY_NAME>"}` | 201 + JSON containing `id`, `status: "active"`. Capture `CLIENT_ID`. |
| 2 | `create-role` | `POST :${KIND_PORT_ADMIN}/v1/roles` with `{"name":"demo-reader-<timestamp>"}` | 201 + JSON containing `id`. Capture `ROLE_ID`. |
| 3 | `assign-role` | `POST :${KIND_PORT_ADMIN}/v1/clients/${CLIENT_ID}/roles` with `{"roleId":"<ROLE_ID>","assignedBy":"kind-example"}` | 200 + JSON containing `{clientId, roleId}`. |
| 4 | `grant-path-rule` | `POST :${KIND_PORT_ADMIN}/v1/clients/${CLIENT_ID}/path-rules` with `{"pattern":"/demo/*","createdBy":"kind-example"}` | 201 + JSON containing `id`. |
| 5 | `mint-credentials` | `POST :${KIND_PORT_SESSION}/v1/credentials` with `{"clientId":"<CLIENT_ID>"}` | 201 + JSON containing `secret`. Capture `CREDENTIAL_SECRET`. |
| 6 | `open-session` | `POST :${KIND_PORT_SESSION}/v1/sessions` with `{"clientId":"<CLIENT_ID>","secret":"<CREDENTIAL_SECRET>"}` | 201 + JSON containing `token`. Capture `SESSION_TOKEN`. |
| 7 | `read-secret` | `POST :${KIND_PORT_BROKER}/v1/secrets/access` with `Authorization: Bearer <SESSION_TOKEN>` and body `{"path":"<EXAMPLE_SECRET_PATH>"}` | 200 + JSON containing base64 `value` and `correlationId`. Decoded value MUST be a non-empty string. |
| 8 | `ping-audit` | `POST :${KIND_PORT_AUDITOR}/v1/events` with body `{"sessionId":"<SESSION_TOKEN>","action":"demo.verify","resource":"secret","outcome":"ok"}` | 202 + JSON containing `{id, timestamp}`. Confirms auditor service is reachable and accepting events. |

**Note on step count**: The user-visible "six-step flow" in the spec is the conceptual narrative (register → role+rule → credentials → session → read → audit). The implementation expands "role+rule" into three HTTP calls (create-role, assign-role, grant-path-rule) for explicitness. The script counts and names eight steps in its stdout. This is a documentation-vs-implementation detail — the *user value* delivered is the conceptual six steps; the *operations executed* are eight.

**Note on step 8 (audit)**: The client-auditor service is write-only — its router exposes only `POST /v1/events` and `POST /v1/events/batch`; there is no GET/query endpoint. Step 8 therefore posts a synthetic verification event rather than querying the stored audit log. The event confirms that the auditor is reachable and ingesting events; the actual broker-emitted audit events are persisted to the PVC-backed log file and are verifiable via `kubectl exec` or log inspection.

**Pre-flight discovery clarification**: The exact JSON shapes and endpoint paths above are derived from current handler signatures in `internal/{admin,session,broker}/transport/http/`. The first implementation task in `tasks.md` MUST be to verify each shape against the actual handler code and update this contract if the spec-time grep missed any field. Any discrepancy found at implementation time MUST be reconciled in this contract document BEFORE writing the script.

## Stdout format

```text
kind-example: ▶ preflight
kind-example: ✓ preflight (4/4 healthz OK)
kind-example: ▶ register-client (displayName="kind-demo-1779187800")
kind-example: ✓ register-client (id=<uuid>)
kind-example: ▶ create-role (name="demo-reader-1779187800")
kind-example: ✓ create-role (id=<uuid>)
kind-example: ▶ assign-role
kind-example: ✓ assign-role
kind-example: ▶ grant-path-rule (pathPattern="/demo/*", verbs=["read"])
kind-example: ✓ grant-path-rule (id=<uuid>)
kind-example: ▶ mint-credentials
kind-example: ✓ mint-credentials
kind-example: ▶ open-session
kind-example: ✓ open-session (expiresAt=<rfc3339>)
kind-example: ▶ read-secret (path="demo/example")
kind-example: ✓ read-secret (size=<bytes>)
kind-example: ▶ ping-audit
kind-example: ✓ ping-audit (id=<uuid>)
kind-example: ✓ all steps complete (<duration_ms>ms)
```

## Stderr format on failure

```text
kind-example: ✗ <step>: <one-line reason>
              response: <truncated body, up to 1 KiB>
              next:    <suggested operator action>
```

Special diagnostic for the seed-missing case (US-1 acceptance #3):

```text
kind-example: ✗ read-secret: broker returned 404 secret_not_found
              response: {"error":"secret_not_found","message":"no mapping for \"demo/example\"","correlation_id":"..."}
              next:    make kind-status   # check seed Job status
                       kubectl --context kind-agentkeeper -n agentkeeper logs job/secret-seeder
```

Distinguishes secret-missing (`secret_not_found`) from authorization denied (`authorization_denied`) so the operator can recover correctly (US-1 acceptance #3).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Full flow succeeded. |
| 1 | A step failed (network error, non-2xx, unexpected JSON shape, etc.). |
| 2 | Preflight failed (port-forward unreachable, `jq` missing). |
| 124 | Timeout — wall-clock exceeded `EXAMPLE_TIMEOUT_S` (default 30s). Equivalent to `timeout(1)` exit code. |

## Idempotency

Re-runnable. Each invocation creates fresh `CLIENT_ID`, `ROLE_ID`, `CREDENTIAL_SECRET`, `SESSION_TOKEN`. The seeded secret is unchanged. Older demo clients persist (the script does not delete them) — consistent with FR-005.

## Auto port-forward

NONE (FR-025). The script fails fast in preflight if forwards are missing, with a diagnostic pointing at `make kind-port-forward` / `make kind-port-forward-bg`. Composition is the operator's choice.

## Security note

The script handles a session token in plaintext (in shell variables and curl headers). This is acceptable for DEV-only demo flows — the token is ephemeral (1 hour TTL per `deploy/session-manager-config.yaml`) and the cluster is local. The token is NEVER written to stdout or to any log file; it appears only in transient `curl` invocations.

---

## Implementation-time Delta Note (T005–T012 verification — 2026-05-19)

The following fields differed from the spec-time draft after verifying against the production handler code:

| Task | Endpoint | Delta |
|------|----------|-------|
| T005 | `POST /v1/clients` | `description` field in request is not declared in `createClientRequest` — handler ignores extra JSON fields. Removed from step 1 body. No impact on flow. |
| T006 | `POST /v1/roles` | `description` field in request not declared in `createRoleRequest`. Removed from step 2 body. |
| T007 | `POST /v1/clients/{id}/roles` | **`assignedBy` (string) is a required field** validated by the handler — empty string returns 400 `validation_failed`. Added `"assignedBy":"kind-example"` to step 3 body. Response is HTTP 200 (not 201) with `{clientId, roleId}`. |
| T008 | `POST /v1/clients/{id}/path-rules` | **Request shape is `{pattern, createdBy}` — NOT `{roleId, pathPattern, verbs}`**. The handler accepts a path `pattern` (glob — `"allow"` effect only) and a required `createdBy` actor. There are no `roleId` or `verbs` fields. Step 4 updated accordingly. `patternType` is derived server-side from the pattern suffix. |
| T009 | `POST /v1/credentials` | Matches spec. `createdBy` is optional and omitted for demo simplicity. |
| T010 | `POST /v1/sessions` | Matches spec. |
| T011 | `POST /v1/secrets/access` | Response also includes `accessedAt` (RFC3339 timestamp) alongside `value` and `correlationId`. `secret_not_found` and `authorization_denied` error codes confirmed. |
| T012 | `GET /v1/events?session_id=…` | **No GET endpoint exists on the auditor.** Router exposes only `POST /v1/events` and `POST /v1/events/batch`. Step 8 renamed `ping-audit` and changed to POST a synthetic verification event; asserts 202 to confirm the auditor service is alive and accepting events. |
