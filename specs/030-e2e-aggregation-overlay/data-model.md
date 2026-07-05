# Phase 1 Data Model: End-to-End Kubernetes Aggregation Overlay (030-e2e-aggregation-overlay)

> **No application/persistent data model changes.** This is a deployment/topology feature (FR-016): it introduces **no new database tables, API resources, or Go domain entities**. The "entities" below are the **deployment-topology and configuration artifacts** the feature composes — the closest analogue to a data model for a pure-deploy feature — expressed as their identifying keys, fields, relationships, and validation rules. They correspond 1:1 to the spec's *Key Entities*.

Persistent runtime data (clients, credentials, sessions, audit events, secrets) is owned by the already-shipped services and is untouched here.

---

## E1. Aggregation overlay (variant)

The source-of-truth deployment artifact for one provider path.

| Field | Value / Rule |
|-------|--------------|
| `variant` | `file` \| `openbao` (identity; maps to directory `deploy/kustomize/e2e/<variant>/`) |
| `namespace` | `agentkeeper` (single namespace; FR-001) |
| `composed_bases` (file) | `deploy/kustomize/dev/kind` (⇒ postgres + client-admin + session-manager + client-auditor + secret-broker[file] + db-secrets + seed-job) **+** `deploy/kustomize/dashboard/base` (#37) |
| `composed_bases` (openbao) | postgres/base, client-admin/base, session-manager/base, client-auditor/base, **secret-broker/overlays/openbao**, dashboard/base, dev/db-secrets/base, **openbao/base**, seed material, cert-manager `agentkeeper-ca` ClusterIssuer + openbao server Certificate |
| `dev_only` | `true` — every variant carries `agentkeeper.io/dev-only: "true"` (inherited from `dev/kind`; openbao variant sets it too) |

**Validation rules**
- **VR-1 (render)**: `kustomize build` exits 0 and emits the complete composed set with **no missing and no unreferenced resources** (FR-002/SC-001).
- **VR-2 (no leakage — file)**: the `file` render MUST contain **no** OpenBao server, **no** cert-manager `Certificate`/`ClusterIssuer`, and the broker config MUST be `provider.type: file` (FR-003/FR-009/SC-005).
- **VR-3 (no leakage — openbao)**: the `openbao` render MUST NOT contain a `provider.type: file` broker config; the broker MUST use its openbao overlay config (`provider.type: openbao`, `address https://openbao:8200`) (FR-009/SC-005).
- **VR-4 (single replica)**: every Deployment/StatefulSet renders `replicas: 1` (FR-004).

**Relationships**: `variant` is selected by **E5 Provider switch**; brings up **E2 workloads**; its composed NetworkPolicies form **E6 posture**; validated by **E4 smoke**.

---

## E2. Workload set (per variant)

| Workload | Kind | Key labels | Port | Present in |
|----------|------|-----------|------|-----------|
| `postgres` | StatefulSet | `app: postgres`, `dev-only` | 5432 | both |
| `client-admin` | Deployment | `app: client-admin`, `role: broker-client` | 8081 | both |
| `session-manager` | Deployment | `app: session-manager`, `role: broker-client` | 8082 | both |
| `client-auditor` | Deployment | `app: client-auditor`, `agentkeeper.io/role: internal-service` | 8088 | both |
| `secret-broker` | Deployment | `app: secret-broker`, `role: broker-client`, `agentkeeper.io/role: internal-service` | 8080 | both (file config vs. openbao config) |
| `dashboard-api` | Deployment | `app: dashboard-api`, `role: dashboard-bff`, `agentkeeper.io/role: internal-service` | 8084 | both (via #37 base) |
| dashboard entrypoint (nginx) | Deployment + Service/Ingress | (owned by #37) | (#37) | both (via #37 base) |
| `secret-seeder` | Job | `component: seed-job` | — | **file only** (see note below) |
| `openbao` | StatefulSet | `app: openbao`, `dev-only` | 8200 | **openbao only** |
| `openbao-init` | Job | `component: openbao-init` | — | **openbao only** |

**Validation rules**
- **VR-5**: every workload reaches Ready as a single replica within `KIND_TIMEOUT` (FR-004/FR-005/SC-002).
- **VR-6 (openbao ordering)**: `openbao-init` MUST reach `Complete` **before** the readiness gate passes and before **E4 smoke** runs (edge case "OpenBao not initialized/unsealed").

**Note on `secret-seeder` scope (resolves prior U1 ambiguity)**: `cmd/secret-seeder/main.go` is **not** provider-agnostic — it constructs a `secret.NewFileProvider` (`pkg/secret`) directly and writes pre-seeded entries straight into the file provider's on-disk encrypted store mounted from the `secret-broker-secrets` PVC (`deploy/kustomize/dev/kind/seed-job.yaml`). It does **not** go through the secret-broker's HTTP API, which is read-only in any case (`internal/broker/domain/service.go`'s `BrokerService` interface exposes only `Access`/`Health`; the only route registered in `internal/broker/transport/http/routes.go` is `POST /v1/secrets/access`, a retrieval endpoint — there is no broker write API). Consequently `secret-seeder`, as implemented today, is usable only on the **file** variant; it cannot pre-seed the OpenBao variant's KV store. Task T026 (`tasks.md`) composing "the seed-job/seeds" into `deploy/kustomize/e2e/openbao/` therefore needs re-verification at implementation time — either the openbao variant runs without pre-seeded demo secrets (relying solely on the live **E4 smoke** round trip, which creates its own secret via the BFF), or a net-new OpenBao-specific seeding mechanism is required. That mechanism is out of scope for this documentation pass.

---

## E3. OpenBao server + init contract (openbao variant only)

| Field | Value / Rule |
|-------|--------------|
| Service | `openbao:8200` (exact target of broker overlay `address` + egress netpol) |
| Storage | PVC-backed file storage (persists seal/init state) |
| Seal | initialised (`SecretShares:1`, `SecretThreshold:1`, dev-grade) then unsealed by `openbao-init` |
| KV | v2 engine mounted at `secret` (matches broker `kv.mount=secret`, `version=v2`) |
| JWT auth | mount `jwt`; `auth/jwt/config.jwt_validation_pubkeys = [<broker pubkey PEM>]` (pubkey extracted from cert-manager Secret `broker-jwt-signing-key` `tls.crt`) |
| Policy | `secret-reader`: read/list on `secret/*`, `secret/data/*`, `secret/metadata/*` |
| Role | `broker`: `role_type=jwt`, `bound_audiences=[openbao]`, `bound_issuer=agentkeeper-broker`, `user_claim=sub`, `token_policies=[secret-reader]` |

**Validation rule VR-7**: after `openbao-init` completes, a broker-minted JWT (issuer `agentkeeper-broker`, audience `openbao`, RS256) authenticates and reads `secret/*` — proven by **E4 smoke** on the openbao variant (FR-007/SC-004). Reproduces the tested `enableJWTAuth`/`createSecretReadPolicy` recipe.

---

## E4. End-to-end smoke round trip

Ordered, stateful steps (both variants); mirrors `assertPairedAuditStep` (#38).

| Step | Action | Assertion |
|------|--------|-----------|
| S1 | Register client via **dashboard BFF** (`POST /api/users`, `X-Agentkeeper-Operator-*`) | 201; `id` present |
| S2 | Create API key via BFF (`POST /api/users/{id}/api-keys`) | 201; secret stored via broker into active provider |
| S3 | Resolve stored secret via broker (`POST /v1/secrets/access`) | 200; non-empty value round-trips from active provider |
| S4 | Query auditor (`GET /v1/events`) | operator-intent (`dashboard-api`) + downstream service event share **one** `correlation_id` |

**Validation rule VR-8**: S4 correlation-id match holds on **both** variants (FR-014/FR-015/SC-003/SC-004). **Security**: session tokens/secrets are never written to stdout/stderr/logs.

---

## E5. Provider switch

| Field | Value / Rule |
|-------|--------------|
| selector | `PROVIDER` make variable |
| default | `file` (SC-005 — default when unspecified) |
| accepted | `file`, `openbao` |
| unknown | fail `EX_USAGE` (64) listing the accepted set |
| effect | selects overlay directory `deploy/kustomize/e2e/${PROVIDER}` — no in-place patching |

**Validation rule VR-9**: neither path leaks the other's dependencies (see VR-2/VR-3); selection is a single deployment-time switch (FR-009/SC-005).

---

## E6. Composed NetworkPolicy posture

The union of component policies; required paths permitted, everything else denied (FR-012/SC-006). Full matrix in [research.md §8](./research.md) and [quickstart.md](./quickstart.md).

| Required path | Permitted by | Variant |
|---------------|--------------|---------|
| dashboard entrypoint (nginx) → dashboard-api BFF | #37 dashboard base | both |
| dashboard-api → client-admin:8081 | `dashboard-api` egress | both |
| dashboard-api → client-auditor:8088 | `dashboard-api` egress | both |
| dashboard-api → session-manager:8082 | `#37` dashboard base egress (verified — the T034 e2e overlay patch duplicated this rule and was reverted, see COMPLETE_REVIEW.md) | both |
| broker-clients (admin/session/broker) → secret-broker:8080 | `secret-broker` ingress (`role: broker-client`) | both |
| services (internal-service) → client-auditor:8088 | `client-auditor` ingress | both |
| broker → session-manager / client-admin / client-auditor | `secret-broker` egress | both |
| services → postgres:5432 | default-allow (no policy) — **documented** | both |
| broker → openbao:8200 | `secret-broker-openbao-egress` + `openbao` ingress | openbao |

**Validation rule VR-10**: on a policy-enforcing CNI, every required path is permitted and representative disallowed connections are refused, with **no silent gap** from composition (FR-012/SC-006).

---

## E7. Operator identity wiring

| Field | Value / Rule |
|-------|--------------|
| dev identity | `dashboard-api --dev-operator=<name>` (dev) → resolves acting operator (FR-010) |
| header preservation | nginx preserves `X-Forwarded-*` entrypoint→BFF unchanged (FR-011) |
| production reference | `oauth2-proxy` supplying real `X-Forwarded-User` — **documented only**, not deployed (FR-010, Out of Scope) |

**Validation rule VR-11**: dev-operator identity is resolved for the smoke; `X-Forwarded-*` arrive intact at the BFF; the oauth2-proxy production path is documented (SC-007). Owned/verified jointly with #37 (research §7).
