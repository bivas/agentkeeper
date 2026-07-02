# `make e2e-up` — End-to-End Platform Walkthrough

The agentkeeper repo ships a one-command bring-up for the **full platform**
(dashboard + four backend services + Postgres) on a local Kind cluster, with
a deployment-time **provider switch** — **file by default**, **OpenBao opt-in**.

This document is the operator-facing companion to
[`specs/030-e2e-aggregation-overlay/quickstart.md`](../specs/030-e2e-aggregation-overlay/quickstart.md);
that file is the authoritative source for any version-controlled contract change.

For the file-provider-only contributor surface (four services, no dashboard),
see [`docs/kind.md`](kind.md).

---

## Table of contents

1. [Prerequisites](#1-prerequisites)
2. [`make e2e-up`](#2-make-e2e-up)
3. [`make e2e-smoke`](#3-make-e2e-smoke)
4. [Provider switch](#4-provider-switch)
5. [Teardown](#5-teardown)

---

## 1. Prerequisites

| Tool | Minimum version | Notes |
|------|-----------------|-------|
| Docker (daemon running) | Engine ≥ 20.10 | macOS: ≥ 4 GiB VM memory (see [`docs/kind.md`](kind.md)) |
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
`CERT_MANAGER_VERSION`, default `v1.13.5`), applies the self-signed
`agentkeeper-ca` `ClusterIssuer`, loads `ghcr.io/openbao/openbao:latest`,
applies `deploy/kustomize/e2e/openbao`, waits for the three cert-manager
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

**Expected**: exit 0 within `E2E_SMOKE_TIMEOUT_S` (default 30s, SC-001);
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
E2E_SMOKE_TIMEOUT_S=30 \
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

## 5. Teardown

<!-- Filled by T035 -->
