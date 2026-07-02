# Quickstart: End-to-End Aggregation Overlay (030-e2e-aggregation-overlay)

Runnable validation guide proving the feature works end-to-end on kind — the **file default** and the **OpenBao opt-in** — with a live-data smoke round trip and a NetworkPolicy composition check. This is a **validation/run guide**; implementation details live in `tasks.md`. Contracts referenced: [make targets](./contracts/make-e2e-target-contract.md), [openbao server](./contracts/openbao-server-contract.md), [smoke](./contracts/e2e-smoke-contract.md), [render gate](./contracts/overlay-render-contract.md). Entities: [data-model.md](./data-model.md).

> **Upstream dependency (#37)**: the composed dashboard base `deploy/kustomize/dashboard/base/` (nginx + dashboard-api + Ingress) is authored by #37 (in-flight, separate worktree). The dashboard entrypoint name/port and dev-operator wiring below are placeholders to reconcile once #37 lands (research §7).

---

## Prerequisites

| Tool | Min version | Notes |
|------|-------------|-------|
| Docker | Engine ≥ 20.10 | daemon running; macOS: ≥ 4 GiB VM memory (see `docs/kind.md`) |
| `kind` | ≥ v0.20 | |
| `kubectl` | ≥ v1.29 | |
| `kustomize` | v5.7.1 | via `make tools` |
| `bash` ≥ 4, `make`, `jq`, `curl` | — | |
| **cert-manager** | **≥ v1.13** | **OpenBao variant only** — installed by `make e2e-up PROVIDER=openbao` |

```bash
make tools   # one-time: pins kustomize/goimports/golangci-lint/govulncheck into .cache/tools/bin
```

---

## Scenario A — File default (US1 + US2, MVP)

### A1. Offline render gate (US1 / SC-001) — no cluster needed

```bash
.cache/tools/bin/kustomize build deploy/kustomize/e2e/file >/dev/null && echo "file overlay renders OK"
```
**Expected**: exit 0; the rendered set includes Postgres + client-admin + session-manager + client-auditor + secret-broker + dashboard-api + dashboard entrypoint + secret-seeder — and **no** cert-manager / OpenBao resources, broker `provider.type: file` (render contract RC-1..RC-4).

### A2. Bring the stack up (US1 / SC-002)

```bash
make e2e-up                       # PROVIDER=file (default)
```
**Expected**: exit 0; every workload Ready at a single replica within `KIND_TIMEOUT`; **no** OpenBao server and **no** cert-manager present. Confirm:

```bash
kubectl --context kind-agentkeeper -n agentkeeper get deploy,statefulset,job
kubectl --context kind-agentkeeper -n agentkeeper get pods -o wide
# assert absence of leakage (SC-005):
kubectl --context kind-agentkeeper -n agentkeeper get pods -l app=openbao 2>/dev/null | grep -q openbao && echo "LEAK" || echo "no openbao (correct)"
kubectl get crd 2>/dev/null | grep -q cert-manager && echo "cert-manager present" || echo "no cert-manager (correct)"
```

### A3. Dashboard reachable (US1 / SC-007)

```bash
# port-forward the dashboard entrypoint (name/port per #37) + start background forwards
make kind-port-forward-bg
# curl the dashboard entrypoint (placeholder port):
curl -fsS -o /dev/null -w "dashboard → %{http_code}\n" "http://localhost:${E2E_PORT_DASHBOARD:-8090}/"
```
**Expected**: dashboard responds through its entrypoint.

### A4. Live-data smoke — mutation → store → resolve → correlated audit pair (US2 / SC-003)

```bash
make e2e-smoke                    # BFF-path round trip; both variants use the same script
```
**Expected**: exit 0; prints a `✓` per step; register-client (BFF) → create-api-key (secret stored via broker into the **file** provider) → resolve-secret via broker → a paired `dashboard-api` operator-intent event and downstream service event sharing **one** `correlation_id` in client-auditor (smoke contract S1–S4). Tokens/secrets never printed.

---

## Scenario B — OpenBao opt-in (US3 / SC-004)

### B1. Render gate

```bash
.cache/tools/bin/kustomize build deploy/kustomize/e2e/openbao >/dev/null && echo "openbao overlay renders OK"
```
**Expected**: exit 0; includes the services + dashboard **plus** `openbao` StatefulSet + `openbao:8200` Service + `openbao-init` Job + cert-manager ClusterIssuer + 3 Certificates; broker `provider.type: openbao` (`address https://openbao:8200`); **no** `provider.type: file` (RC-5..RC-8).

### B2. Bring up the OpenBao variant

```bash
make e2e-up PROVIDER=openbao      # installs cert-manager ≥ v1.13, applies agentkeeper-ca, loads openbao image
```
**Expected**: exit 0. The orchestration installs cert-manager, applies the self-signed `agentkeeper-ca` ClusterIssuer, applies `e2e/openbao`, and **waits for `openbao-init` to Complete** before readiness/smoke. Confirm init/unseal + JWT config:

```bash
kubectl --context kind-agentkeeper -n agentkeeper wait --for=condition=Complete job/openbao-init --timeout=5m
kubectl --context kind-agentkeeper -n agentkeeper get pods -l app=openbao
kubectl --context kind-agentkeeper -n agentkeeper get certificate   # 3 certs Ready
```

### B3. Same smoke against OpenBao (SC-004)

```bash
make e2e-smoke                    # identical flow; broker now resolves from OpenBao
```
**Expected**: exit 0; the mutation → secret stored/resolved → correlated audit-pair round trip succeeds against the OpenBao-backed stack (proves the broker's cert-manager-issued JWT is accepted — server contract VR-7).

### B4. Provider-switch hygiene (SC-005)

```bash
make e2e-down && make e2e-up      # back to file default cleanly
kubectl get crd 2>/dev/null | grep -q cert-manager && echo "note: cert-manager is cluster-scoped; file path does not require it"
```
**Expected**: unknown provider fails loudly — `make e2e-up PROVIDER=bogus` exits `64` listing `file, openbao`.

---

## Scenario C — NetworkPolicy composition (US4 / SC-006)

On a **policy-enforcing CNI** (kind's default kindnet does **not** enforce NetworkPolicies — use Calico/Cilium; on a non-enforcing CNI the checks are declarative-only, per spec Assumptions).

Verify the required connections (from the relevant pods) and representative denials, both variants:

```bash
# Required (must SUCCEED):
#  dashboard-api → client-admin:8081, client-auditor:8088, session-manager:8082 (gap-candidate — research §8.2)
#  broker-clients → secret-broker:8080 ; services → client-auditor:8088 ; services → postgres:5432
#  (openbao) broker → openbao:8200
# Denied (must be REFUSED): a representative non-permitted path, e.g. client-auditor → secret-broker:8080

kubectl --context kind-agentkeeper -n agentkeeper exec deploy/dashboard-api -- \
  sh -c 'wget -qO- --timeout=3 http://session-manager:8082/healthz && echo REACHABLE || echo BLOCKED'
```
**Expected**: every required path REACHABLE; representative denials BLOCKED; **no** required path dropped by composition. The full matrix is in [data-model.md E6](./data-model.md) / [research.md §8](./research.md). Note the two flagged gap-candidates (dashboard-api→session-manager egress; default-allow backends).

---

## Scenario D — Operator identity (US5 / SC-007)

```bash
# dev-operator identity resolves through the dashboard-api --dev-operator mechanism (per #37);
# X-Forwarded-* headers set upstream must arrive intact at the BFF.
```
**Expected**: the acting operator identity is resolved via `--dev-operator` in dev; `X-Forwarded-*` preserved entrypoint→nginx→BFF; the `oauth2-proxy` production reference is documented in `docs/e2e.md` (SC-007). Verified jointly with #37.

---

## Teardown

```bash
make kind-port-forward-stop
make e2e-down            # == make kind-down (same cluster)
```

---

## Automated coverage (CI / `make test-kind`)

- **Render gate** (offline): `kustomize build` of both overlays + resource-list-drift (RC-1..RC-9); existing `make kustomize-check` stays green (RC-10 / SC-008).
- **Kind system tests** (`//go:build kind`), one per story: US1 file bring-up + no cert-manager/OpenBao; US2 file smoke; US3 openbao bring-up + init + smoke; US4 netpol matrix; US5 dev-operator identity + `X-Forwarded-*`. Mirrors `tests/system/kind/us*_test.go`.
