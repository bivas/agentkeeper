# Quickstart: Operator Dashboard

**Branch**: `011-operator-dashboard` | **Plan**: `plan.md` | **Spec**: `spec.md`

This quickstart walks the dashboard's three personas through their day-1 tasks once the feature is implemented and merged. It is the **operator** runbook + **developer** runbook — both live here because the dashboard's value proposition is operability.

---

## 1. Operator runbook (post-deploy)

### 1.1 Access the dashboard

Open the dashboard URL configured by your deployment (e.g. `https://dashboard.agentkeeper.example.com`). The upstream proxy redirects you through SSO; on success, you land on the **Users** tab with your operator name + email visible in the header.

If you see a 401 with `missing_identity`, the upstream proxy is misconfigured. Contact your platform team.

### 1.2 Onboard a new client (target ≤ 60 s — SC-001)

1. Click **Register Client** (top-right).
2. Enter a display name (e.g. `team-alice`); click **Create**.
3. The new row appears in the table. Click it to open the detail drawer.
4. **Assign role** — pick a role from the multi-select; click **Apply**.
5. **Grant path rule** — click **Grant Path Rule**; fill the path + verbs; click **Apply**.
6. **Create credentials** — click **Create Credential**; copy the one-time secret to your password manager; check the "I've saved it" box; click **Done**.
7. **Create API key** — click **Create API Key**; copy the one-time key; check the box; click **Done**.

The audit trail records each step with `actor.type=operator, actor.name=<your-name>` and a shared `correlation_id` per click — the Audit tab can show the full chain.

### 1.3 Revoke a session (target ≤ 10 s for single, ≤ 20 s for revoke-all — SC-002)

1. Open the **Sessions** tab.
2. Filter by `client_id` (single) or scan grouped-by-client.
3. Click the **Revoke** button on a session row → it disappears from the active set.
4. To revoke all sessions for a client: click the **Revoke All** button on the client header → type the client name to enable the destructive button → click → all sessions for that client are revoked atomically.

### 1.4 Investigate the audit trail

1. Open the **Audit** tab.
2. Pick a time range (default 24 h; max 7 d).
3. Apply filters (actor type, action, target, result, correlation id, source service…).
4. Click any row → detail drawer with full event JSON.
5. Click **Export** → choose CSV or JSONL → file download begins streaming. (The export is gated on the same filter set; large queries within the 7-day cap stream as bytes arrive.)
6. Click **Save view** to persist the current filter set under a name; later sessions can re-apply via the Saved Views dropdown.

The query duration is shown in the table header (e.g. "47 ms" — SC-003 target ≤ 1 s p95 at persona-A volume).

### 1.5 Live tail

In the Audit tab, click **Live Tail** to enable auto-refresh. New
events stream in (prepended to the table) every 2 seconds (FR-079).
Live tail auto-disables after 10 minutes of continuous operation
(FR-082); the operator may re-enable it with another click. Toggle
off explicitly when investigating a static window.

Note: the **Sessions** tab uses an independent polling cadence
(operator-selectable from `5 s / 15 s / 30 s / 60 s / manual`,
default 15 s — FR-053); the two tabs do not share a single polling
default.

---

## 2. Developer runbook

### 2.1 Local prerequisites

- Go 1.26+ (see `go.mod`).
- Node.js 22.x LTS + npm 10.x.
- Docker / Podman for Testcontainers.
- `make`.

### 2.2 First-time setup

```bash
# Clone and enter
cd agentkeeper

# Bring up backend services + Postgres in Kind (existing 010-kind-up-dev tooling)
make kind-up-dev

# Build the BFF
make build-dashboard-api

# Install + build the SPA (FR-156 canonical targets)
make dashboard-build

# Run unit tests
make test-unit
make dashboard-test

# Lint + typecheck the SPA
make dashboard-lint

# Run the SPA dev server (proxies /api/* to dashboard-api)
cd web/dashboard && npm run dev
```

The dev server runs at `http://localhost:5173`. The BFF (when started locally) listens on `:8083`. Cross-origin is handled by Vite's dev proxy.

### 2.3 Run the BFF locally with a synthetic operator

```bash
./bin/dashboard-api \
  --config configs/dashboard-api/dev-config.yaml \
  --dev-operator alice
```

You'll see at startup:

```
{"level":"info","msg":"identity.mode","mode":"dev_operator","name":"alice"}
```

The BFF will accept all requests (no header required) and stamp `Operator{Name="alice"}` on every downstream call.

### 2.4 Run the system tests for this feature

```bash
make test-system PKG=./tests/system/operator_dashboard/...
```

This spins up Postgres + the four backend services + the BFF as subprocesses (Testcontainers / `os/exec`) and exercises the six user-story tests:

| Test | User story | What it asserts |
|------|------------|-----------------|
| `us1_onboarding_test.go` | US-1 | Full onboarding journey + paired audit + redaction (SC-004, SC-005) |
| `us2_session_revoke_test.go` | US-2 | Revoke + revoke-all + paired audit |
| `us3_audit_query_test.go` | US-3 | Filters, 7-day cap, CSV/JSONL export, no audit-of-audit (SC-006) |
| `us4_delete_client_test.go` | US-4 | Typed confirmation + cascade |
| `us5_identity_propagation_test.go` | US-5 | Header-trust + dev mode + 401 (SC-007) |
| `us6_retention_test.go` | US-6 | 90-day age + 10 GB size eviction (SC-008) |

### 2.5 Iterating on the SPA

```bash
cd web/dashboard

# Type-check + lint on save
npm run typecheck
npm run lint

# Vitest watch mode
npm run watch-test

# Coverage report
npm run coverage-test
# Opens coverage/index.html
```

### 2.6 Deploying to Kind

```bash
make kind-up-dev                # cluster + Postgres + existing services
make image-dashboard-api        # build BFF image into Kind
make image-dashboard-static     # build static-asset image into Kind
make kind-deploy-dashboard      # apply deploy/kustomize/dashboard/base/
```

Then port-forward:

```bash
kubectl port-forward -n agentkeeper svc/dashboard-static 8080:80
```

Open `http://localhost:8080`. Identity headers will need to be set by an upstream layer; for local Kind without an SSO proxy, run the BFF with `--dev-operator` instead (and patch the static-asset Deployment to point at a localhost-running BFF, or run the SPA's Vite dev server pointing at the local BFF).

---

## 3. Acceptance walkthrough

The dashboard's six **user stories** in `spec.md` (US-1..US-6) cover
all 14 acceptance scenarios (AC-01..AC-14); each user story has at
least one stored Testcontainers system test that asserts every AC
inside that story. Each user story is independently re-runnable;
failures are isolated per test file.

| User story | Acceptance scenarios covered | System test |
|------------|------------------------------|-------------|
| US-1: Onboard a new client | AC-01 register · AC-02 assign role · AC-03 revoke role · AC-04 grant path rule · AC-05 revoke path rule · AC-06 create API key · AC-07 revoke API key · AC-08 create credentials (each step asserts the paired `operator.<verb>` + service-primitive audit pair on a shared `correlation_id` per FR-100/FR-102/FR-104) | `us1_onboarding_test.go` |
| US-2: Triage and revoke live sessions | AC-09 single revoke · AC-10 bulk revoke + typed confirmation + `metadata.revoked_count=N` | `us2_session_revoke_test.go` |
| US-3: Investigate the audit trail and export a slice | AC-11 filtered query + drawer + correlation pivot · AC-12 streaming export (CSV/JSONL) + 7-day server-side cap · AC-13 saved views (per-operator localStorage) | `us3_audit_query_test.go` |
| US-4: Delete a client safely | AC-14 typed-confirmation modal + cascade | `us4_delete_client_test.go` |
| US-5: Operate behind upstream reverse proxy | header trust · `--dev-operator` opt-in · 401 missing-identity · NetworkPolicy denial (FR-010..FR-014, SC-007 — unnumbered acceptance scenarios in `spec.md` §US-5) | `us5_identity_propagation_test.go` |
| US-6: Bound audit log size and age via retention | 90-day age + 10 GB size eviction (FR-140..FR-145, SC-008 — unnumbered acceptance scenarios in `spec.md` §US-6) | `us6_retention_test.go` |

---

## 4. Configuration knobs (operator quick reference)

| File | Knob | Default | When to change |
|------|------|---------|----------------|
| `cmd/dashboard-api/configs/*.yaml` | `identity.header_name` | `X-Forwarded-User` | Your upstream proxy uses a non-default header name |
| `cmd/dashboard-api/configs/*.yaml` | `identity.email_header_name` | `X-Forwarded-Email` | Same |
| `cmd/dashboard-api/configs/*.yaml` | `backends.*.timeout` | `5s` (30 s for auditor) | Backend latency tuning |
| `cmd/client-auditor/configs/*.yaml` | `auditor.retention.max_age_days` | `90` | Compliance / disk-pressure tuning |
| `cmd/client-auditor/configs/*.yaml` | `auditor.retention.max_total_size_bytes` | `10737418240` (10 GiB) | Disk capacity |
| `cmd/client-auditor/configs/*.yaml` | `auditor.retention.interval` | `24h` | Cleanup cadence |
| `web/dashboard/Dockerfile`-built image env | `DASHBOARD_API_BASE_URL` | (required) | Per-environment BFF address |

---

## 5. Constitution gates passed

- **Principle I — Test-First**: every user story has at least one Testcontainers system test (`tests/system/operator_dashboard/us{1..6}*_test.go`).
- **Principle II — Simple Design**: no new persistent stores; no new external Go dependencies; one new Go binary.
- **Principle III — Explicit Layer Boundaries**: BFF is a separate binary; SPA is a separate static-asset image; backend additions are contained per-service.
- **Principle IV — Interface-Driven**: `OperatorExtractor`, `Emitter`, `ClientAdmin`, `SessionManager`, `ClientAuditor`, `query.Engine` all interfaces.
- **Principle V — Security**: header-trust + FR-108 redaction allowlist + one-time secret display via `useRef`; SC-005 / SC-007 / SC-008 catching tests.

---

## 6. Where to look next

- For wire-level details: `contracts/dashboard-api.md` (BFF), `contracts/client-admin-additions.md`, `contracts/session-manager-additions.md`, `contracts/client-auditor-additions.md`.
- For identity flow: `contracts/operator-identity.md`.
- For audit-event semantics: `contracts/operator-intent-events.md`, `contracts/audit-retention.md`.
- For SPA structure: `contracts/frontend-stack.md`.
- For implementation tasks: `tasks.md` (generated post-LLD-grant).
