# Phase 8 — Quickstart validation (T044)

Recorded: 2026-07-02  
Cluster: `kind-agentkeeper-phase8-t044` (dedicated Phase 8 run)  
Host: macOS, Docker Desktop, kind ≥ v0.20

## Offline gates (no cluster)

| Check | Result | Notes |
|-------|--------|-------|
| `bash kind/scripts/e2e/render-check.sh file` (RC-1..RC-9) | **PASS** | exit 0 |
| `bash kind/scripts/e2e/render-check.sh openbao` (RC-5..RC-9) | **PASS** | exit 0 |
| `make kustomize-check` (RC-10) | **PASS** | OpenBao golden byte-for-byte unchanged |
| `PROVIDER=bogus make e2e-up` (B4 hygiene) | **PASS** | exit 64, lists `file, openbao` |

## Scenario A — File default (US1 + US2)

| Step | Result | Notes |
|------|--------|-------|
| A1 Offline render gate | **PASS** | via `render-check.sh file` |
| A2 `make e2e-up` (file) | **PASS** | exit 0 in ~116s; all workloads Ready @1 replica |
| A3 Dashboard reachable | **PASS** | `curl http://localhost:18090/` → HTTP 200 |
| A4 `make e2e-smoke` | **PASS** | exit 0; paired audit on `correlationId=e2e-smoke-*` |
| SC-005 leakage checks | **PASS** | no `app=openbao` pod; no cert-manager CRDs |

## Scenario B — OpenBao opt-in (US3)

| Step | Result | Notes |
|------|--------|-------|
| B1 Offline render gate | **PASS** | via `render-check.sh openbao` |
| B2 `make e2e-up PROVIDER=openbao` | **FAIL** | `kind load docker-image ghcr.io/openbao/openbao:latest` — `ctr: content digest sha256:e59b4c73cfce6875363d25548222819433c6ce0af9c6d3ec9ede220e905723f9: not found` |
| B3 `make e2e-smoke` (OpenBao) | **SKIP** | blocked by B2 |
| B4 Provider-switch hygiene | **PARTIAL** | bogus provider exit 64 **PASS**; `e2e-down && e2e-up` file re-run not re-executed after B2 failure |

## Scenario C — NetworkPolicy composition (US4)

| Step | Result | Notes |
|------|--------|-------|
| `TestE2EUS4_NetworkPolicyMatrix` (Calico CNI) | **FAIL** | file variant: `broker_clients_to_secret_broker` and `internal_service_to_client_auditor` probes timed out under Calico; openbao variant blocked by same OpenBao image load error as B2 |
| Manual `dashboard-api → session-manager:8082` spot-check | **SKIP** | cluster torn down before re-run |

## Scenario D — Operator identity (US5)

| Step | Result | Notes |
|------|--------|-------|
| `TestE2EUS5_OperatorIdentity` | **PASS** | exit 0 in ~109s; dev-operator + `X-Forwarded-*` preservation |
| `docs/e2e.md` oauth2-proxy reference | **PASS** | documented in §6 D3 (static review) |

## Summary

| Scenario | Status |
|----------|--------|
| A (file MVP) | **PASS** |
| B (OpenBao) | **FAIL** (environment: OpenBao image load into kind) |
| C (NetworkPolicy) | **FAIL** (Calico probe timeouts + OpenBao blocked) |
| D (operator identity) | **PASS** |

**MVP path (Scenarios A + D) is validated on a live kind cluster.** OpenBao-variant steps require resolving the `ghcr.io/openbao/openbao:latest` kind image-import failure in the local Docker/kind environment before B/C openbao sub-scenarios can pass.
