# `make e2e-up` — End-to-End Platform Walkthrough

The agentkeeper repo ships a one-command bring-up for the **full platform**
(dashboard + four backend services + Postgres) on a local Kind cluster, with
a deployment-time **provider switch** — **file by default**, **OpenBao opt-in**.

This document is the operator-facing companion to
[`specs/030-e2e-aggregation-overlay/quickstart.md`](../specs/030-e2e-aggregation-overlay/quickstart.md);
that file is the authoritative source for any version-controlled contract change.

For the file-provider-only contributor surface (four services, no dashboard),
see [`docs/kind.md`](kind.md).

For the MCP secret access, audit trail & revocation demo (`make mcp-demo`),
see [`docs/mcp-demo.md`](mcp-demo.md).

---

## Table of contents

1. [Prerequisites](#1-prerequisites)
2. [`make e2e-up`](#2-make-e2e-up)
3. [`make e2e-smoke`](#3-make-e2e-smoke)
4. [Provider switch](#4-provider-switch)
5. [NetworkPolicy composition](#5-networkpolicy-composition)
6. [Operator identity](#6-operator-identity)
7. [Teardown](#7-teardown)

---

## 1. Prerequisites

| Tool | Minimum version | Notes |
|------|-----------------|-------|
| Docker (daemon running) | Engine ≥ 20.10; **Engine ≥ 28.0 for the OpenBao variant** | macOS: ≥ 4 GiB VM memory (see [`docs/kind.md`](kind.md)). The OpenBao variant's `docker save --platform` workaround (multi-arch image load — see §2 Scenario B) requires the `--platform` flag on `docker save`/`docker load`, added in Docker Engine 28.0 (API 1.48+); older Docker fails with an "unknown flag" error at that step. |
| `kind` | ≥ v0.20 | |
| `kubectl` | ≥ v1.29 | |
| `kustomize` | v5.7.1 | via `make tools` |
| `bash` | ≥ 4 | macOS: `brew install bash` |
| `make`, `jq`, `curl` | — | |
| **cert-manager** | **≥ v1.13** | **OpenBao variant only** — not required on the file default |

```bash
make tools   # one-time: pins kustomize and other dev tools into .cache/tools/bin
```

`make e2e-up` runs `kind/scripts/preflight.sh` (via `kind-create`) before touching cluster state.

---

## 2. `make e2e-up`

### Scenario A — File default (US1)

#### A1. Offline render gate

No cluster required. Verifies the file aggregation overlay renders cleanly and leaks no OpenBao/cert-manager resources:

```bash
bash kind/scripts/e2e/render-check.sh file
# or:
.cache/tools/bin/kustomize build deploy/kustomize/e2e/file >/dev/null && echo "file overlay renders OK"
```

**Expected**: exit 0; Postgres + four services + `dashboard-api` + `dashboard-web` (nginx entrypoint) + `secret-seeder` Job in namespace `agentkeeper`; broker `provider.type: file`; no cert-manager or OpenBao resources (render contract RC-1..RC-4).

#### A2. Bring the stack up

```bash
make e2e-up                       # PROVIDER=file (default)
```

**Expected**: exit 0 within `KIND_TIMEOUT` (default 5m per workload); every workload Ready at a single replica; **no** OpenBao server and **no** cert-manager CRDs on this path.

```bash
kubectl --context kind-agentkeeper -n agentkeeper get deploy,statefulset,job
kubectl --context kind-agentkeeper -n agentkeeper get pods -o wide
kubectl --context kind-agentkeeper -n agentkeeper get pods -l app=openbao 2>/dev/null | grep -q openbao && echo "LEAK" || echo "no openbao (correct)"
kubectl get crd 2>/dev/null | grep -q cert-manager && echo "cert-manager present" || echo "no cert-manager (correct)"
```

#### A3. Dashboard reachable

Port-forward the dashboard entrypoint (`dashboard-web` Service on port 8080) and confirm it responds:

```bash
kubectl --context kind-agentkeeper -n agentkeeper port-forward svc/dashboard-web ${E2E_PORT_DASHBOARD:-8090}:8080 &
curl -fsS -o /dev/null -w "dashboard → %{http_code}\n" "http://localhost:${E2E_PORT_DASHBOARD:-8090}/"
```

**Expected**: HTTP 2xx/3xx from the dashboard entrypoint (SPA root HTML served through nginx).

### Scenario B — OpenBao opt-in (US3)

The OpenBao variant requires **cert-manager ≥ v1.13** installed cluster-wide.
`make e2e-up PROVIDER=openbao` installs cert-manager (pinned via
`CERT_MANAGER_VERSION`, default `v1.13.5`), bootstraps a **shared** CA trust
anchor in two stages — a throwaway `agentkeeper-ca-bootstrap` self-signed
`ClusterIssuer` mints a root `Certificate` (`cert-manager` namespace), then
the real `agentkeeper-ca` `ClusterIssuer` (a `ca`-type issuer backed by that
root's Secret) is what every workload `Certificate` actually references —
see `deploy/kustomize/e2e/openbao/clusterissuer.yaml` and
`deploy/kustomize/e2e/openbao-ca-bootstrap/ca-certificate.yaml` for why a
*bare* self-signed `ClusterIssuer` does NOT work here (each leaf would mint
its own independent self-signed root instead of sharing one CA, breaking
OpenBao mTLS — COMPLETE_REVIEW.md gap a) — loads `ghcr.io/openbao/openbao:2.5.5`
(pinned — override with `OPENBAO_IMAGE`) into the cluster via a
single-platform `docker save`/`kind load image-archive` (not
`kind load docker-image`, which fails on this multi-arch image — see
COMPLETE_REVIEW.md gap a), applies `deploy/kustomize/e2e/openbao`, waits for
the three cert-manager
`Certificate`s to become Ready, sequences `job/openbao-init` to Complete
(init → unseal → KV v2 → JWT auth + policy + role) **before** declaring
readiness, then brings the dashboard up. Demo secrets for smoke S3 are seeded
into OpenBao KV by `openbao-init` (the file-only `secret-seeder` Job is not
used on this path).

#### B1. Offline render gate

```bash
bash kind/scripts/e2e/render-check.sh openbao
# or:
.cache/tools/bin/kustomize build deploy/kustomize/e2e/openbao >/dev/null && echo "openbao overlay renders OK"
```

**Expected**: exit 0; Postgres + four services + `dashboard-api` + `dashboard-web`
+ `openbao` StatefulSet + `openbao:8200` Service + `openbao-init` Job +
`agentkeeper-ca` `ClusterIssuer` + three `Certificate`s (`broker-jwt-signing-key`,
`broker-openbao-client`, `openbao-server`); broker `provider.type: openbao` with
`address: https://openbao:8200`; **no** `provider.type: file` (RC-5..RC-8).

#### B2. Bring up the OpenBao variant

```bash
make e2e-up PROVIDER=openbao
```

**Expected**: exit 0 within `KIND_TIMEOUT`. Confirm init/unseal + JWT config:

```bash
kubectl --context kind-agentkeeper -n agentkeeper wait --for=condition=Complete job/openbao-init --timeout=5m
kubectl --context kind-agentkeeper -n agentkeeper get pods -l app=openbao
kubectl --context kind-agentkeeper -n agentkeeper get certificate
```

#### B3. Same smoke against OpenBao

```bash
make e2e-smoke
```

**Expected**: exit 0; the identical `kind/scripts/e2e/smoke.sh` round trip succeeds
with the broker resolving secrets from OpenBao (SC-004 / FR-015).

---

## 3. `make e2e-smoke`

### Scenario A4 — Live-data smoke on file default (US2)

With the file-default stack running (`make e2e-up`), exercise the BFF-path
mutation round trip and correlated audit pair:

```bash
make e2e-smoke
```

`make e2e-smoke` runs `kind/scripts/e2e/smoke.sh`, which is self-contained:
it starts (and tears down) its own `kubectl port-forward` sessions to
`dashboard-web`, `secret-broker`, `session-manager`, and `client-auditor` on
the configured host ports — no manual `make kind-port-forward` is required.
Contract: [`specs/030-e2e-aggregation-overlay/contracts/e2e-smoke-contract.md`](../specs/030-e2e-aggregation-overlay/contracts/e2e-smoke-contract.md).

**Expected**: exit 0 within `E2E_SMOKE_TIMEOUT_S` (default 60s, SC-001);
prints a `▶`/`✓` line per step:

1. **register-client** (S1) — `POST /api/users` through the dashboard entrypoint
   (`dashboard-web` nginx → BFF) with `X-Agentkeeper-Operator-Name/-Email`
   (dev-operator identity); `201`, captures `client_id`.
2. **create-api-key** (S2) — `POST /api/users/{id}/api-keys` via the BFF with a
   caller-supplied `X-Correlation-Id`; `201` with a one-time key (never
   printed). The BFF propagates the correlation id to session-manager, producing
   the paired operator-intent (`dashboard-api` `api_key.create`) + downstream
   (`session-manager` `apikey.created`) audit events.
3. **resolve-secret** (S3) — grants `demo/*`, mints a credential, opens a
   session, then `POST /v1/secrets/access` on the secret-broker (Bearer session
   token) for the seeded `demo/example` path; `200` with a non-empty
   base64-decodable value round-tripped from the active file provider.
4. **assert-audit-pair** (S4) — `GET /v1/events` on client-auditor filtered by
   the correlation id; asserts both the `dashboard-api` `api_key.create` and
   `session-manager` `apikey.created` events exist and share the
   `correlation_id` (live analogue of `assertPairedAuditStep`, #38).
5. **assert-session-rotated-at** (S5) — `POST /v1/sessions` on session-manager
   with `rotatesFromSessionId` set to the session opened in S3 (rotation
   successor on the live stack), then polls `GET /v1/sessions?client_id=…`
   until the successor reports a non-null `rotatedAt` (032-session-rotated-at
   / #43).
6. **assert-revoke-correlation** (S6) — `POST /api/users/{id}/sessions/revoke-all`
   via the BFF with a caller-supplied `X-Correlation-Id`, then `GET /v1/events`
   on client-auditor filtered by that id; asserts both the `dashboard-api`
   `session.revoke_all` operator-intent event and at least one `session-manager`
   `session.revoke` downstream event exist and share the `correlation_id` (live
   analogue of #42's revoke correlation tests).

**Prerequisite wiring** (T017): the e2e/file overlay's `dashboard-api-config`
merge (`deploy/kustomize/e2e/file/configs/dashboard-api-config.yaml`) enables
`operator.dev.enabled=true` (the dev-operator identity fallback, FR-010) and
sets `auditor.base_url` to the client-auditor service so the BFF's
operator-intent events are emitted over HTTP (`pkg/audit` MultiAuditor) and the
S4 audit query can find them. The same script runs unchanged against the
OpenBao variant (Scenario B) — only the active provider behind the broker
differs (research §6).

Tokens and credential secrets are held in shell variables only — the script
never logs them (smoke contract Security clause).

**Exit codes**: `0` full round trip + correlation match · `1` step/assertion
failure · `2` preflight (binaries missing, cluster absent, port-forward
unreachable) · `124` wall-clock budget exceeded.

Optional overrides:

```bash
E2E_PORT_DASHBOARD=8090 \
E2E_DEV_OPERATOR_NAME="E2E Smoke Operator" \
E2E_DEV_OPERATOR_EMAIL="e2e-smoke@agentkeeper.local" \
E2E_SMOKE_SECRET_PATH=demo/example \
E2E_SMOKE_TIMEOUT_S=60 \
make e2e-smoke
```

---

## 4. Provider switch

Provider selection is a single deployment-time switch (FR-009 / SC-005):

| `PROVIDER` | Overlay applied | Secret provider | Platform add-ons |
|------------|-----------------|-----------------|------------------|
| `file` (default) | `deploy/kustomize/e2e/file` | file (`provider.type: file`) | none |
| `openbao` | `deploy/kustomize/e2e/openbao` | OpenBao (`provider.type: openbao`) | cert-manager ≥ v1.13 + `agentkeeper-ca` |

```bash
make e2e-up                       # file default
make e2e-up PROVIDER=openbao      # OpenBao opt-in
```

### Scenario B4 — Provider-switch hygiene (SC-005)

Tear down and return to the file default cleanly:

```bash
make e2e-down && make e2e-up      # back to file default
kubectl get crd 2>/dev/null | grep -q cert-manager && echo "note: cert-manager is cluster-scoped; file path does not require it"
```

Unknown providers fail loudly:

```bash
make e2e-up PROVIDER=bogus        # exit 64 — lists accepted set: file, openbao
```

**Expected**: the file path never pulls in an OpenBao server workload or
cert-manager dependency; the OpenBao path never leaves the broker pointed at the
file provider. cert-manager, once installed for the OpenBao variant, remains a
cluster-scoped add-on — the file default does not require it to be present.

---

## 5. NetworkPolicy composition

### Scenario C — Composed posture (US4 / SC-006)

On a **policy-enforcing CNI** (kind's default kindnet does **not** enforce
NetworkPolicies — use Calico or Cilium; on a non-enforcing CNI the checks are
declarative-only, per spec Assumptions). The kind system test
`tests/system/kind/us4_e2e_netpol_matrix_test.go` brings up each e2e variant
with Calico and exercises the matrix below.

#### Required paths (must SUCCEED)

| Source | Destination | Permitted by | Variants |
|--------|-------------|--------------|----------|
| `dashboard-web` (nginx) | `dashboard-api:8084` | #37 dashboard base ingress | both |
| `dashboard-api` | `client-admin:8081` | `dashboard-api` egress | both |
| `dashboard-api` | `client-auditor:8088` | `dashboard-api` egress | both |
| `dashboard-api` | `session-manager:8082` | `#37` dashboard base egress | both |
| `client-admin` / `session-manager` (`role: broker-client`) | `secret-broker:8080` | `secret-broker` ingress | both |
| `internal-service` pods | `client-auditor:8088` | `client-auditor` ingress | both |
| `secret-broker` | `session-manager:8082`, `client-admin:8081`, `client-auditor:8088` | `secret-broker` egress | both |
| services | `postgres:5432` | default-allow (no policy) — **documented gap** | both |
| `secret-broker` | `openbao:8200` | `secret-broker-openbao-egress` + `openbao-ingress` | openbao only |

Manual spot-check (file default, stack running):

```bash
kubectl --context kind-agentkeeper -n agentkeeper exec deploy/dashboard-api -- \
  sh -c 'wget -qO- --timeout=3 http://session-manager:8082/healthz && echo REACHABLE || echo BLOCKED'
```

**Expected**: `REACHABLE` on both variants via the `#37` dashboard base's
unconditional `session-manager:8082` egress rule. (The T034 e2e overlay patch
that originally added this path was reverted as a byte-for-byte duplicate
once the `#37` base landed — see COMPLETE_REVIEW.md.)

#### Representative denial (must be REFUSED)

| Source | Destination | Expected |
|--------|-------------|----------|
| `client-auditor` | `secret-broker:8080` | BLOCKED |

`client-auditor` carries no `role: broker-client` label and has no egress rule
to the broker; the broker ingress admits only `role: broker-client`.

#### Documented, out-of-scope gaps

These are **known** and intentionally **not** fixed in this composition feature
(owned by the service bases per FR-016):

1. **Default-allow backends** — `postgres`, `client-admin`, and `session-manager`
   ship without restrictive NetworkPolicies today. Ingress to those pods is
   therefore permissive; US4's "deny everything else" posture is only partially
   enforced on those workloads.
2. **`session_manager.base_url` port mismatch** — the `dashboard-api` config
   references port `8083` while the `session-manager` Service listens on `:8082`
   (research §8 finding 3). The smoke path uses the Service port (`8082`); a
   config-only fix belongs to the dashboard-api base, not this overlay.

#### Broker → OpenBao path verification (T036)

On the OpenBao variant, the broker→OpenBao path composes from two existing
policies without opening unintended paths:

| Policy | Direction | Rule |
|--------|-----------|------|
| `secret-broker-openbao-egress` (`secret-broker/overlays/openbao/networkpolicy.yaml`) | broker egress | `app: openbao` TCP `8200` only |
| `openbao-ingress` (`openbao/base/networkpolicy.yaml`) | openbao ingress | from `app: secret-broker` TCP `8200` only |

Together they form a **complete, non-over-permissive** path: only the
`secret-broker` pod may reach `openbao:8200`, and the broker may egress to
OpenBao on that port alone (plus its existing backend/DNS egress rules). No
other workload is admitted by `openbao-ingress`, and the broker's OpenBao
egress does not broaden access to unrelated destinations. Verified by
`TestE2EUS4_NetworkPolicyMatrix` (`broker_to_openbao` subtest) and offline
inspection of the rendered overlay (`kustomize build deploy/kustomize/e2e/openbao`).

---

## 6. Operator identity

### Scenario D — Dev operator + production reference (US5 / SC-007)

The e2e overlays wire operator identity for local/dev via the dashboard-api
`operator.dev.*` configuration (FR-010). The #37 dashboard base starts
`dashboard-api` with `--config` only; the dev-operator fallback is enabled by
merging `operator.dev.enabled=true` plus `name`/`email` in
`deploy/kustomize/e2e/{file,openbao}/configs/dashboard-api-config.yaml` (T017/T038).
Identity-less requests through the dashboard entrypoint resolve to the configured
synthetic operator (`Dev Operator` / `dev@agentkeeper.local` by default). Explicit
`X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email` headers take
precedence over the dev fallback.

#### D1. Dev-operator identity resolution

With the stack running (`make e2e-up`):

```bash
kubectl --context kind-agentkeeper -n agentkeeper port-forward svc/dashboard-web ${E2E_PORT_DASHBOARD:-8090}:8080 &
curl -fsS "http://localhost:${E2E_PORT_DASHBOARD:-8090}/api/me" | jq .
```

**Expected**: HTTP 200 with `"name": "Dev Operator"` and
`"email": "dev@agentkeeper.local"` — the BFF resolves the configured
dev-operator fallback when no upstream identity headers are present.

#### D2. Operator-identity and `X-Forwarded-*` preservation

The `dashboard-web` nginx entrypoint (`web/dashboard/nginx.conf`) reverse-proxies
`/api/*` to `dashboard-api:8084` and preserves upstream `X-Forwarded-*` and
operator-identity headers unchanged (FR-011). Hyphenated operator headers pass
through without an explicit `proxy_set_header` because nginx forwards client
request headers by default (`proxy_pass_request_headers on`).

```bash
curl -fsS \
  -H 'X-Forwarded-For: 203.0.113.9' \
  -H 'X-Forwarded-Proto: https' \
  -H 'X-Forwarded-Host: dashboard.example.com' \
  -H 'X-Agentkeeper-Operator-Name: alice' \
  -H 'X-Agentkeeper-Operator-Email: alice@example.com' \
  "http://localhost:${E2E_PORT_DASHBOARD:-8090}/api/me" | jq .
```

**Expected**: `"name": "alice"`, `"email": "alice@example.com"` — upstream
operator headers survive the nginx proxy hop and the BFF resolves identity from
them (not the dev fallback).

Automated coverage: `tests/system/kind/us5_e2e_operator_identity_test.go`.

#### D3. Production `oauth2-proxy` reference (documented only)

This version does **not** deploy `oauth2-proxy`. For production, place
`oauth2-proxy` (or an equivalent trusted reverse proxy) in front of the dashboard
Ingress so it authenticates the human operator and sets forwarded identity
headers before traffic reaches `dashboard-web`.

Reference wiring (adapt to your IdP and Ingress topology):

```yaml
# oauth2-proxy values excerpt — illustrative, not vendored into this repo.
config:
  # Authenticate against your corporate IdP (OIDC example).
  clientID: "<oauth-client-id>"
  clientSecret: "<oauth-client-secret>"
  oidcIssuerURL: "https://idp.example.com/realms/agentkeeper"
  # Pass authenticated user identity to the dashboard nginx entrypoint.
  setXauthrequest: true
  passAuthorizationHeader: true
  # Map IdP claims to headers the BFF already understands (FR-009 retargetable).
  # oauth2-proxy sets X-Forwarded-User by default; map email via request-logging
  # or a custom header template to X-Agentkeeper-Operator-Name / -Email.
extraArgs:
  - --set-xforwarded-user=true
  - --pass-user-headers=true
  - --reverse-proxy=true
  - --upstream=http://dashboard-web.agentkeeper.svc.cluster.local:8080
```

Production checklist:

1. Terminate TLS and authenticate at `oauth2-proxy` (or your platform ingress
   controller's OIDC integration).
2. Ensure `oauth2-proxy` sets `X-Forwarded-User` (and, via your header-mapping
   policy, `X-Agentkeeper-Operator-Name` / `X-Agentkeeper-Operator-Email` or
   retargeted equivalents in `dashboard-api-config`).
3. Set `operator.dev.enabled=false` in the production `dashboard-api` ConfigMap
   so the BFF rejects identity-less requests instead of synthesizing a dev
   operator.
4. Confirm `dashboard-web` nginx continues to preserve forwarded headers
   end-to-end (D2 spot-check after any nginx or ingress change).

---

## 7. Teardown

```bash
make e2e-down    # alias to make kind-down; idempotent, exit 0 when absent
```
