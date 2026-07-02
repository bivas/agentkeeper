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

<!-- Scenario B (OpenBao) filled by T032 -->

---

## 3. `make e2e-smoke`

### Scenario A4 — Live-data smoke on file default (US2)

With the file-default stack running (`make e2e-up`), exercise the BFF-path mutation round trip and correlated audit pair:

```bash
make e2e-smoke
```

**Expected**: exit 0 within `E2E_SMOKE_TIMEOUT_S` (default 30s); prints a `✓` line per step:

1. **register-client** — `POST /api/users` through the dashboard entrypoint (`dashboard-web` nginx → BFF) with `X-Agentkeeper-Operator-Name/-Email` (dev-operator identity from the e2e/file `dashboard-api-config` merge).
2. **create-api-key** — `POST /api/users/{id}/api-keys` via the BFF; `201` with a one-time key (never printed).
3. **resolve-secret** — grants `demo/*`, mints a credential, opens a session, then `POST /v1/secrets/access` on the secret-broker for the seeded `demo/example` path; `200` with a non-empty base64-decodable value from the active file provider.
4. **assert-audit-pair** — `GET /v1/events` on client-auditor finds `dashboard-api` `api_key.create` and `session-manager` `apikey.created` events sharing one non-empty `correlation_id` (live analogue of `assertPairedAuditStep`, #38).

Tokens and credential secrets are held in shell variables only — the script never logs them (smoke contract Security clause).

Optional overrides:

```bash
E2E_PORT_DASHBOARD=8090 \
E2E_DEV_OPERATOR_NAME="E2E Dev Operator" \
E2E_DEV_OPERATOR_EMAIL="e2e-dev@agentkeeper.local" \
make e2e-smoke
```

---

## 4. Provider switch

<!-- Filled by T032 (Scenario B4 provider-switch hygiene) -->

---

## 5. Teardown

<!-- Filled by T035 -->
