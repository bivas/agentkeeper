# Quickstart: Validate the Dashboard Kustomize Base + Overlay

**Feature**: `029-dashboard-kustomize-overlay` | **Date**: 2026-07-02

This guide validates the dashboard deployment end-to-end against the spec's Success Criteria.
Resource shapes are in [`data-model.md`](./data-model.md); config keys are in
[`contracts/configmap.md`](./contracts/configmap.md). Paths assume the repo root of this
worktree.

## Prerequisites

- `make tools` has installed the pinned kustomize at `.cache/tools/bin/kustomize`.
- For the cluster scenarios: a Kind (or any) cluster with a **policy-enforcing CNI** and
  `kubectl`; the nginx image (#33) and `dashboard-api` image (#27–#30) built and loadable
  (`kind load docker-image dashboard-web:latest dashboard-api:latest`), plus the three
  backend bases (`client-admin`, `session-manager`, `client-auditor`) applied in the same
  `agentkeeper` namespace (Out-of-scope to deploy here — see spec Assumptions).
- `KUSTOMIZE=.cache/tools/bin/kustomize` (or use `kubectl apply -k` / `kubectl kustomize`).

---

## Scenario A — Base renders the full resource set (US1 / SC-001, FR-002)

```bash
$KUSTOMIZE build deploy/kustomize/dashboard/base
```

**Expected**: exit 0, and the rendered stream contains exactly:
`Deployment/dashboard-web`, `Deployment/dashboard-api`, `Service/dashboard-web`,
`Service/dashboard-api`, `ConfigMap/dashboard-api-config`, `NetworkPolicy/dashboard-api`,
`Ingress/dashboard` — all in namespace `agentkeeper`, with no missing or unreferenced
resource.

Quick count check:

```bash
$KUSTOMIZE build deploy/kustomize/dashboard/base | grep -c '^kind:'   # expect 7
```

Resource-list drift guard (FR-002 / edge case): no file in `deploy/kustomize/dashboard/base`
may be absent from `kustomization.yaml.resources`, and vice-versa. (Automatable as a
`//go:build kind` structural test — deferred to tasks.)

---

## Scenario B — Example overlay renders on the base (US5 / SC-006, FR-012)

```bash
$KUSTOMIZE build deploy/kustomize/dashboard/overlays/example
```

**Expected**: exit 0; output reuses the base's resources and shows the environment-specific
customization applied (e.g. the `Ingress/dashboard` `host` differs from the base
placeholder). Confirm the overlay references the base rather than duplicating it:

```bash
grep -A2 '^resources:' deploy/kustomize/dashboard/overlays/example/kustomization.yaml
# expect: ../../base
```

Confirm the repo's existing kustomize gate is unaffected (FR-014):

```bash
make kustomize-check   # OpenBao golden still matches → green
```

---

## Scenario C — Both containers reach Ready (US1 / SC-002)

```bash
kubectl apply -k deploy/kustomize/dashboard/base
kubectl -n agentkeeper rollout status deploy/dashboard-web --timeout=120s
kubectl -n agentkeeper rollout status deploy/dashboard-api --timeout=120s
kubectl -n agentkeeper get deploy dashboard-web dashboard-api \
  -o jsonpath='{range .items[*]}{.metadata.name}={.status.readyReplicas}{"\n"}{end}'
# expect: dashboard-web=1 and dashboard-api=1
```

---

## Scenario D — Entrypoint → nginx → BFF proxy + forwarded headers (US2 / SC-003, FR-004/FR-005)

```bash
# SPA root served by nginx
kubectl -n agentkeeper port-forward svc/dashboard-web 8080:8080 &
curl -sS http://localhost:8080/            # expect: SPA index HTML (200)

# /api/* reverse-proxied to the BFF
curl -sS http://localhost:8080/api/healthz # expect: BFF response (proxied)

# Forwarded/operator-identity headers preserved to the BFF
curl -sS http://localhost:8080/api/<meta-endpoint> \
  -H 'X-Forwarded-For: 203.0.113.9' \
  -H 'X-Agentkeeper-Operator-Name: alice' \
  -H 'X-Agentkeeper-Operator-Email: alice@example.com'
# expect: BFF resolves operator alice (headers arrived intact — FR-005)
```

BFF probes report health so orchestration gates on Ready (FR-010):

```bash
kubectl -n agentkeeper exec deploy/dashboard-api -- wget -qO- localhost:8084/readyz  # 200
```

---

## Scenario E — NetworkPolicy least-privilege (US3 / SC-004, FR-006/FR-007/FR-008)

Run on a policy-enforcing CNI. Each direction needs an allow **and** a deny check.

```bash
API=$(kubectl -n agentkeeper get pod -l app=dashboard-api -o name | head -1)

# EGRESS allow: BFF → each backend (expect success)
kubectl -n agentkeeper exec $API -- wget -qO- --timeout=3 http://client-admin:8081/healthz
kubectl -n agentkeeper exec $API -- wget -qO- --timeout=3 http://session-manager:8082/healthz
kubectl -n agentkeeper exec $API -- wget -qO- --timeout=3 http://client-auditor:8088/healthz

# EGRESS deny: BFF → anything else (expect timeout/refused)
kubectl -n agentkeeper exec $API -- wget -qO- --timeout=3 http://secret-broker:8080/ ; echo "exit=$?"  # non-zero

# INGRESS allow: nginx → BFF (expect success)
WEB=$(kubectl -n agentkeeper get pod -l app=dashboard-web -o name | head -1)
kubectl -n agentkeeper exec $WEB -- wget -qO- --timeout=3 http://dashboard-api:8084/readyz

# INGRESS deny: any non-nginx pod → BFF (expect timeout/refused)
kubectl -n agentkeeper exec deploy/client-admin -- wget -qO- --timeout=3 http://dashboard-api:8084/readyz ; echo "exit=$?"  # non-zero
```

Label-consistency (FR-008): the policy selectors resolve to real workload labels — verify
the policy is not a silent no-op:

```bash
kubectl -n agentkeeper get pod -l app=dashboard-api   # non-empty (podSelector target exists)
kubectl -n agentkeeper get pod -l app=dashboard-web   # non-empty (ingress from target exists)
```

---

## Scenario F — ConfigMap retarget without image rebuild (US4 / SC-005, FR-009)

```bash
# Edit only the ConfigMap (e.g. change an upstream URL or an identity header name)
kubectl -n agentkeeper edit configmap dashboard-api-config
kubectl -n agentkeeper rollout restart deploy/dashboard-api
kubectl -n agentkeeper rollout status  deploy/dashboard-api --timeout=120s
# Confirm the BFF now uses the new upstream/header value (no image change).
```

---

## Pass/fail summary

| Scenario | Success Criterion | Pass when |
|----------|-------------------|-----------|
| A | SC-001 | base builds (exit 0), 7 expected resources, no drift |
| B | SC-006 | overlay builds on base with ≥1 customization; `make kustomize-check` green |
| C | SC-002 | both Deployments `readyReplicas=1` |
| D | SC-003 | SPA served, `/api/*` proxied, forwarded/identity headers intact |
| E | SC-004 | egress allowed to 3 backends+DNS only; ingress from nginx only; both allow+deny verified; selectors match real labels |
| F | SC-005 | ConfigMap-only change reflected after roll, no rebuild |
