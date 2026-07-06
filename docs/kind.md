# `make kind-up` — Contributor Walkthrough

The agentkeeper repo ships a one-command Kind bring-up for the
**file-provider** stack so a contributor can clone, run two
commands, and have a healthy local cluster in under ten minutes.

The OpenBao path (`PROVIDER=openbao`) is **out of scope** of this
contributor surface — invoking it exits with a diagnostic pointing at
the AGE-7 follow-up issue. See `specs/010-kind-up-dev/research.md`
Decision 6 for the rationale.

This document is the operator-facing companion to the spec
[`specs/010-kind-up-dev/quickstart.md`](../specs/010-kind-up-dev/quickstart.md);
that file is the authoritative source for any version-controlled
contract change.

For the full-platform MCP secret access, audit trail & revocation demo
(`make mcp-demo`), see [`docs/mcp-demo.md`](mcp-demo.md). For the
dashboard-backed e2e aggregation walkthrough (`make e2e-up`), see
[`docs/e2e.md`](e2e.md).

---

## 1. Prerequisites

| Tool | Minimum version | Install reference |
|------|-----------------|-------------------|
| Docker (daemon running) | Engine ≥ 20.10 | <https://docs.docker.com/get-docker/> |
| `kind` | ≥ v0.20 | <https://kind.sigs.k8s.io/docs/user/quick-start/#installation> |
| `kubectl` | ≥ v1.29 | <https://kubernetes.io/docs/tasks/tools/> |
| `bash` | ≥ 4 | macOS users: `brew install bash` |
| `make` | any GNU make | preinstalled on macOS / most Linux |
| `jq` | ≥ 1.6 | `brew install jq` (macOS) · `apt-get install jq` (Debian/Ubuntu) · `dnf install jq` (Fedora/RHEL) |
| Go | ≥ 1.26 | <https://go.dev/dl/> — needed for `make tools` and tests |

> **macOS — Docker Desktop memory**: Docker Desktop on macOS runs
> containers inside a Linux VM. The default VM memory limit is **2 GiB**,
> which is insufficient for the full agentkeeper stack (Postgres + four
> services + Kind control plane). Before running `make kind-up`,
> increase the Docker Desktop memory budget to **at least 4 GiB**:
> *Docker Desktop → Settings → Resources → Memory → 4 GiB or more → Apply & Restart*.
> Without this, `kind-wait` will fail with a `crashloop` or `pending-pvc`
> diagnostic caused by OOM inside the VM.

Host **resource budget** (file-provider path):

| Resource | Budget | Notes |
|----------|--------|-------|
| RAM | 4 GiB free | Postgres + four services + Kind control plane |
| Disk | 10 GiB free | Docker images (~2 GiB) + Kind node + audit PVC + postgres data |
| CPU | 2 cores recommended | Single-core works but `kind-up` may approach the 5 min `KIND_TIMEOUT` |

If the host falls below the RAM/disk budget, `kind-wait` will fail
with a `pending-pvc` or `crashloop` diagnostic naming the resource
pressure (see §6 Troubleshooting).

> **Background port-forward**: For scripted or unattended runs where a
> blocking terminal is inconvenient, use `make kind-port-forward-bg` /
> `make kind-port-forward-stop` instead of the foreground supervisor —
> see §3 for the two-command lifecycle.

`make kind-up` runs `kind/scripts/preflight.sh` first; any missing
or below-version tool surfaces as a one-line diagnostic and exits
non-zero before touching cluster state.

---

## 2. Sixty-second smoke test

```bash
# One-time — install pinned dev tools (goimports, golangci-lint,
# govulncheck, kustomize) into .cache/tools/bin/.
make tools

# One command — builds images, creates the Kind cluster, loads images
# into the node, applies the dev overlay, waits for ordered readiness.
make kind-up
```

Typical wall clock on a clean machine: **5–8 minutes** (SC-001 budget
is 10 minutes). When the command exits 0, confirm with:

```bash
make kind-status
```

Expected output (abridged):

```text
=== Deployments ===
client-auditor    1/1   1   OK
client-admin      1/1   1   OK
session-manager   1/1   1   OK
secret-broker     1/1   1   OK

=== StatefulSets ===
postgres          1/1       OK

=== PersistentVolumeClaims ===
client-auditor-data     Bound    pvc-...
data-postgres-0         Bound    pvc-...
secret-broker-audit     Bound    pvc-...
secret-broker-secrets   Bound    pvc-...

=== Services ===
client-auditor    ClusterIP  10.x.x.x  1   OK
client-admin      ClusterIP  10.x.x.x  1   OK
session-manager   ClusterIP  10.x.x.x  1   OK
secret-broker     ClusterIP  10.x.x.x  1   OK
postgres          ClusterIP  10.x.x.x  1   OK
```

Exit 0 means every Deployment is `Available`, every StatefulSet has
`readyReplicas == replicas`, every PVC is `Bound`, and every Service
has at least one Endpoint.

To run an end-to-end demo after bring-up:

```bash
# Start background port-forwards (returns after /healthz 2xx on all four ports).
make kind-port-forward-bg

# HTTP demo — register → role → path-rule → credentials → session →
# secret-read → audit-ping in one command (≤30 s). See §4.
make kind-example

# Clean up background port-forwards when done.
make kind-port-forward-stop
```

For the **MCP secret access, audit trail & revocation** demo on the full
platform (`e2e/mcp-demo` overlay), use `make mcp-demo` instead — it is
self-contained (no port-forward setup) and narrates allowed reads, path-scoped
denial, revocation, and post-revocation blocking. See [`docs/mcp-demo.md`](mcp-demo.md).

---

## 3. Port-forward to localhost

In a second terminal:

```bash
make kind-port-forward
```

Default forwards (override via `make kind-port-forward
KIND_PORT_BROKER=18080 ...`):

| Host port | → | In-cluster Service:port |
|-----------|---|--------------------------|
| `localhost:8080` | → | `secret-broker:8080` |
| `localhost:8081` | → | `client-admin:8081` |
| `localhost:8082` | → | `session-manager:8082` |
| `localhost:8088` | → | `client-auditor:8088` |

`Ctrl+C` cleanly tears down all four forwards (no orphan
`kubectl port-forward` children left bound).

Smoke check the four `/healthz` endpoints — each MUST return 2xx
within 1 s (SC-002):

```bash
for port in 8080 8081 8082 8088; do
  curl -fsS -o /dev/null -w "localhost:$port → %{http_code}\n" \
    "http://localhost:$port/healthz"
done
```

### Background port-forward variant

For scripted or CI workflows where you cannot leave a terminal blocked,
use the background variant:

```bash
# Start all four port-forwards in the background.
# Returns control after /healthz 2xx on all four ports (≤5 s).
make kind-port-forward-bg

# ... run make kind-example or your own curl commands ...

# Stop all four background children.
# Idempotent — exits 0 with a no-op message if nothing is running.
make kind-port-forward-stop
```

`make kind-port-forward-bg` writes child PIDs to
`.cache/kind/port-forward/pids` and per-child logs to
`.cache/kind/port-forward/logs/`. Both are `.gitignore`-d and cleaned
by `make clean`. If a port is already bound, the command exits 1 with
a diagnostic naming the conflicting port. If background port-forwards
are already running, a second invocation exits 1 pointing at
`make kind-port-forward-stop`.

The foreground `make kind-port-forward` is **unchanged** — `Ctrl+C`
still cleanly tears down all four children.

---

## 4. Walk the full HTTP demo

With `make kind-port-forward` (or `make kind-port-forward-bg`) running,
the flow below covers the complete agentkeeper path. The script first
runs a **preflight** check (verifies `jq`/`curl` presence and probes
`/healthz` on all four port-forwarded ports), then drives eight
sequential steps:
register-client → create-role → assign-role → grant-path-rule →
mint-credentials → open-session → read-secret → ping-audit.

The canonical **executable** form of this walkthrough is
[`kind/scripts/example.sh`](../kind/scripts/example.sh) — run it with
`make kind-example`. The curl blocks below are the explanatory companion.
Any change to the step names or sequence MUST be reflected in **both**
(FR-007, FR-008).

Each step MUST return the documented HTTP status; the central auditor
receives an event from each calling service via the FR-060 HTTP sink
wired in by the dev/kind overlay.

```bash
# Generate a unique suffix so this walkthrough can be re-run on the same
# cluster without 409 Conflict from pre-existing resources.  Override SUFFIX
# in your shell environment to pin a known value:  SUFFIX=mytest ./walkthrough.sh
: "${SUFFIX:=$(date +%s)${RANDOM}}"
```

```bash
# ── Step 1: register-client ───────────────────────────────────────────────────
# POST /v1/clients  →  201  { id, displayName, status, createdAt, updatedAt }
client_id=$(curl -fsS -X POST http://localhost:8081/v1/clients \
  -H 'Content-Type: application/json' \
  -d "{\"displayName\":\"kind-demo-${SUFFIX}\"}" | jq -r .id)
echo "register-client: id=$client_id"
```

```bash
# ── Step 2: create-role ───────────────────────────────────────────────────────
# POST /v1/roles  →  201  { id, name, createdAt }
role_id=$(curl -fsS -X POST http://localhost:8081/v1/roles \
  -H 'Content-Type: application/json' \
  -d "{\"name\":\"demo-reader-${SUFFIX}\"}" | jq -r .id)
echo "create-role: id=$role_id"
```

```bash
# ── Step 3: assign-role ───────────────────────────────────────────────────────
# POST /v1/clients/{id}/roles  →  200  { clientId, roleId }
curl -fsS -X POST "http://localhost:8081/v1/clients/${client_id}/roles" \
  -H 'Content-Type: application/json' \
  -d "{\"roleId\":\"${role_id}\",\"assignedBy\":\"kind-demo-${SUFFIX}\"}" | jq .
```

```bash
# ── Step 4: grant-path-rule ───────────────────────────────────────────────────
# POST /v1/clients/{id}/path-rules  →  201  { id, pattern, createdBy, createdAt }
# Note: request body is { pattern, createdBy } — no roleId / verbs fields.
# Note: pattern must not have a leading slash (matches the broker path namespace).
rule_id=$(curl -fsS -X POST "http://localhost:8081/v1/clients/${client_id}/path-rules" \
  -H 'Content-Type: application/json' \
  -d "{\"pattern\":\"demo/*\",\"createdBy\":\"kind-demo-${SUFFIX}\"}" | jq -r .id)
echo "grant-path-rule: id=$rule_id"
```

```bash
# ── Step 5: mint-credentials ─────────────────────────────────────────────────
# POST /v1/credentials  →  201  { credentialId, clientId, secret, createdAt }
cred_secret=$(curl -fsS -X POST http://localhost:8082/v1/credentials \
  -H 'Content-Type: application/json' \
  -d "{\"clientId\":\"${client_id}\"}" | jq -r .secret)
```

```bash
# ── Step 6: open-session ──────────────────────────────────────────────────────
# POST /v1/sessions  →  201  { sessionId, token, expiresAt, clientId }
token=$(curl -fsS -X POST http://localhost:8082/v1/sessions \
  -H 'Content-Type: application/json' \
  -d "{\"clientId\":\"${client_id}\",\"secret\":\"${cred_secret}\"}" | jq -r .token)
```

```bash
# ── Step 7: read-secret ───────────────────────────────────────────────────────
# POST /v1/secrets/access  →  200  { value (base64), correlationId, accessedAt }
# Authorization: Bearer <token>  (not Basic auth)
# path: logical secret path seeded by make kind-up (US-2)
curl -fsS -X POST http://localhost:8080/v1/secrets/access \
  -H 'Content-Type: application/json' \
  -H "Authorization: Bearer ${token}" \
  -d '{"path":"demo/example"}' | jq '{correlationId: .correlationId, valueLength: (.value | @base64d | length)}'
```

```bash
# ── Step 8: ping-audit ────────────────────────────────────────────────────────
# POST /v1/events  →  202  { id, timestamp }
# GET  /v1/events  →  200  { items, next_cursor, elapsed_ms }  (query; see 016-events-query-endpoint)
# This step confirms the auditor service is reachable and ingesting events.
curl -fsS -X POST http://localhost:8088/v1/events \
  -H 'Content-Type: application/json' \
  -d "{\"schemaVersion\":\"1.0\",\"action\":\"secret.read\",\"actor\":{\"id\":\"${client_id}\",\"type\":\"agent\",\"name\":\"kind-demo-${SUFFIX}\"},\"target\":{\"id\":\"demo/example\",\"type\":\"secret\",\"name\":\"demo/example\"},\"result\":{\"status\":\"success\"},\"source\":{\"service\":\"kind-demo-${SUFFIX}\"},\"correlationId\":\"kind-demo-${SUFFIX}\"}" | jq .
```

> **Tip — one command instead of eight**: `make kind-example` drives the
> identical flow in a single invocation, exits 0 in ≤30 s, and prints a
> `✓ <step>` line for each of the eight steps above.

---

## 5. Debugging loop

If `make kind-up` failed mid-way, or you've manually deleted a pod
and want to re-check ordered readiness without re-running the whole
bring-up:

```bash
make kind-wait     # blocks until ordered readiness; prints per-step
                   # progress lines; emits the 3-line diagnostic
                   # block on failure (see §6).
make kind-status   # at-a-glance health table for the agentkeeper
                   # namespace.
```

Both targets are pure-read on the cluster — they do not re-build
images, re-create the cluster, or re-apply manifests. They are the
inner debugging loop.

---

## 6. Troubleshooting matrix

When `make kind-up` (or `make kind-wait`) fails, the diagnostic
follows the format pinned in
`specs/010-kind-up-dev/contracts/make-target-contract.md` §
Diagnostic Format:

```text
kind-wait: <kind>/<name> failed readiness in namespace <namespace>
           reason: <root-cause-class>
           next:   <suggested kubectl command>
```

| `reason` | Cause | First step |
|----------|-------|------------|
| `image-pull-backoff` | A Deployment's `image:` tag does not match anything loaded into Kind. Most often caused by `make kind-build` not running before `make kind-load`, or a manifest regression that reverted to `agentkeeper:latest`. | `make kind-build && make kind-load` then `make kind-wait`. |
| `pending-pvc` | A pod is waiting on a PVC that never bound. Usually means the host is out of disk OR the cluster has no default StorageClass (Kind ships one — `standard`). | `kubectl --context kind-agentkeeper -n agentkeeper get pvc` and check the STATUS column. |
| `missing-secret` | A pod's `envFrom`/`secretRef` references a Secret that does not exist, OR the workload itself is missing from the cluster (no Pod / Deployment / StatefulSet for the expected `app=<name>` label) — both surface as a manifest-overlay gap. On Kind this typically means the dev/db-secrets overlay was not applied (e.g., you ran `kubectl apply -k deploy/kustomize/<service>/base` directly instead of `make kind-deploy-stack`), OR a `resources:` entry was dropped from `dev/kind/kustomization.yaml` (e.g., `../../postgres/base` removed). | `make kind-deploy-stack` to re-apply the full Kind overlay; if the suggested next-command in the diagnostic block lists `statefulset,deployment,secret`, the workload itself is missing and the offending overlay `kustomization.yaml` resource list is the regression site. |
| `crashloop` | The container started but exited non-zero. | `kubectl --context kind-agentkeeper -n agentkeeper logs <pod> --previous`. Most common cause: the service's config could not connect to Postgres (Postgres still booting; re-run `make kind-wait`). |
| `image-name-mismatch` | A Deployment's `image:` tag does not match what `make kind-build` produced. Indicates a manifest gap (FR-020 regression) or a per-service Dockerfile target rename. | Cross-check the failing Deployment's `image:` value against `Makefile` `docker-build-*` targets. |
| `networkpolicy-drop` | The pod is Ready but cannot reach a peer (or the peer cannot reach it). Two heuristics fire this class. **(a) Endpoints-empty**: a pod is `Running` but its Service has no Endpoints. **(b) FR-026 label-correctness post-readiness check** (`kind/scripts/wait.sh` `verify_fr026_labels`): after the five ordered readiness milestones pass, `kind-wait` verifies that every secret-broker peer (`client-admin`, `session-manager`, `secret-broker` itself) carries `role: broker-client` so the broker `NetworkPolicy` ingress rule admits their traffic. Reverting the label on a peer (Phase 7 / US-5 row 6) flips this gate non-zero — the pods themselves are Ready (NetworkPolicies operate at L3/L4), so this final check is the regression detector. | `kubectl --context kind-agentkeeper -n agentkeeper get netpol -o yaml` and cross-check `spec.ingress[].from[].podSelector.matchLabels` against the suspected source pod's `spec.template.metadata.labels`. The `next:` command emitted by the diagnostic prints both sides for direct comparison. |
| `seed-job-failed` | The `Job/secret-seeder` did not reach `Complete=True` within the 60 s budget after pod-readiness passed. Most common causes: the `secret-broker-encryption-key` Secret contains an invalid or truncated AES key, or `examples/data/seeds.yaml` has a malformed entry that the seeder binary rejects. Without the seed Job completing, `make kind-example` will fail at step 7 (read-secret) with a `secret_not_found` 404. | `kubectl --context kind-agentkeeper -n agentkeeper logs job/secret-seeder` — the seeder binary emits structured `zap` JSON; look for a `"level":"error"` line with a `"reason"` field. Fix the offending key or seeds file, then `make kind-deploy-stack && make kind-wait`. |
| `seed-job-wrong-provider` | `cmd/secret-seeder` is **file-provider-only** (no provider-selection flag — see its package doc comment); it always writes to the file-provider store on disk. A custom overlay that reuses `seed-job.yaml` alongside an OpenBao-configured broker would exit 0 while silently writing to a store the broker never reads. The two shipped `030-e2e-aggregation-overlay` overlays already avoid this: `deploy/kustomize/e2e/openbao` does not reference this Job at all — `openbao/base/init-job.yaml` seeds its own demo secret via `bao kv put` instead. | If authoring a new OpenBao-backed overlay, do not copy `seed-job.yaml`; seed via `bao kv put` (or an equivalent OpenBao-aware path) instead. |
| `openbao-mtls-unknown-authority` | `secret-broker` crash-loops on the OpenBao variant with `x509: certificate signed by unknown authority` while dialing `https://openbao:8200`. Root cause: a **bare** `selfSigned: {}` `ClusterIssuer` does NOT produce a shared trust anchor — cert-manager mints every leaf `Certificate` issued by it as its own independent self-signed root, so `broker-openbao-client`'s `ca.crt` never matches the CA that actually signed `openbao-server`'s leaf cert (COMPLETE_REVIEW.md gap a, discovered live-verifying the pinned-image fix). Fixed via a two-stage CA bootstrap: `deploy/kustomize/e2e/openbao/clusterissuer.yaml` (`agentkeeper-ca-bootstrap` selfSigned issuer + the real `agentkeeper-ca` `ca`-type issuer) plus `deploy/kustomize/e2e/openbao-ca-bootstrap/ca-certificate.yaml` (the shared root `Certificate`, applied directly by `openbao-bootstrap.sh` into the `cert-manager` namespace so the `ca`-type issuer can find its Secret). | `kubectl --context kind-agentkeeper get clusterissuer agentkeeper-ca -o yaml` — confirm `spec.ca.secretName` (not `spec.selfSigned`) and `status.conditions[].status=True`; `kubectl --context kind-agentkeeper -n cert-manager get certificate agentkeeper-ca` — confirm `Ready`. |
| `unknown` | None of the above heuristics matched. | `kubectl --context kind-agentkeeper -n agentkeeper describe pod <pod>` and inspect the Events list. |

---

## 7. Teardown

```bash
make kind-down
```

Deletes the `agentkeeper` Kind cluster and releases its Docker
container state. Idempotent — running it a second time when no
cluster exists exits 0 with a `cluster '<name>' absent, no-op` line.

To verify:

```bash
kind get clusters | grep -qx agentkeeper && echo "STILL THERE" || echo "GONE"
docker ps -a --filter name=agentkeeper-control-plane
```

---

## 8. `PROVIDER` switch

The `PROVIDER` Make variable exists from day one of this feature so
the in-cluster OpenBao bring-up follow-up (AGE-7) is a drop-in delta:

```bash
make kind-up                # PROVIDER=file (default) — works
PROVIDER=openbao make kind-up
# →  exits 64 with:
#    make kind-up: PROVIDER=openbao is out of scope for this feature.
#                  See AGE-7 / FR-082 for the in-cluster OpenBao bring-up
#                  follow-up issue.
```

This is the documented behaviour (FR-080); there is **no** silent
fallback to `PROVIDER=file`.

---

## 9. Production-vs-DEV separation

Every Kind-only manifest set carries the label
`agentkeeper.io/dev-only: "true"`:

- `deploy/kustomize/postgres/base/` — the in-cluster Postgres data plane
- `deploy/kustomize/dev/db-secrets/` — DB-credential Secrets
- `deploy/kustomize/dev/kind/` — the Kind aggregation overlay
  (via the modern `labels:` directive with `includeSelectors: false`)
- `deploy/kustomize/secret-broker/base/secret-encryption-key.yaml`
  — the DEV-only AES key stub

Production deployments MUST NOT consume any of these resources. The
follow-up `agentkeeper` operator (FR-081 / AGE-10) will add a
deploy-time admission gate; in this feature the label is the static
signal contributors and CISO can grep for. Production overlays
override the encryption-key Secret with a real KMS-rooted value.

---

## 10. Make-target reference

The full twelve-target contract — inputs, outputs, exit codes, and
idempotency properties — is in
[`specs/010-kind-up-dev/contracts/make-target-contract.md`](../specs/010-kind-up-dev/contracts/make-target-contract.md).

The targets a contributor calls daily:

| Target | What it does | Idempotent? |
|--------|--------------|-------------|
| `make kind-up` | Composes `kind-create` → `kind-build` → `kind-load` → `kind-load-infra` → `kind-deploy-platform` → `kind-deploy-stack` → `kind-wait`. | Yes |
| `make kind-down` | Deletes the cluster (no-op if absent). | Yes |
| `make kind-status` | At-a-glance health table; non-zero on any unready row. | Yes (pure-read) |
| `make kind-wait` | Ordered readiness loop with per-step progress lines. | Yes (pure-read) |
| `make kind-port-forward` | Foreground supervisor for four `kubectl port-forward` children; `Ctrl+C` for clean teardown. | No (long-running) |
| `make kind-example` | One-command end-to-end demo: register → role → path-rule → credentials → session → read-secret → audit-ping. Requires port-forwards active. Exits 0 in ≤30 s. See §4 and [`kind/scripts/example.sh`](../kind/scripts/example.sh). | No (creates fresh resources) |
| `make mcp-demo` | One-command MCP demo on the full platform (`e2e/mcp-demo` overlay): allowed reads, path-scoped denial, audit trail, API-key revocation, post-revocation block. Self-contained (no port-forward setup). See [`docs/mcp-demo.md`](mcp-demo.md) and [`kind/scripts/mcp-demo.sh`](../kind/scripts/mcp-demo.sh). | Yes (idempotent re-run) |
| `make kind-deploy-stack` | Re-applies the dev/kind overlay against an existing cluster. | Yes |
| `make test-kind` | Runs `tests/system/kind/*_test.go` (`//go:build kind`). Opt-in — NOT wired into `make test` or `make test-system`. | No (long-running) |
| `make kind-port-forward-bg` | Background port-forward variant; returns control after `/healthz` 2xx on all four ports. PIDs and logs written to `.cache/kind/port-forward/`. See §3. | No (daemon) |
| `make kind-port-forward-stop` | Stops background port-forward children and removes `.cache/kind/port-forward/`; idempotent (no-op if not running). See §3. | Yes |

The other five (`kind-build`, `kind-load`, `kind-load-infra`,
`kind-deploy-platform`, `kind-up-kustomize`) are composed by `kind-up`
and rarely called directly outside debugging.

---

## 11. Where to file follow-ups

- **`PROVIDER=openbao` end-to-end**: comment on AGE-7.
- **`agentkeeper` operator** (Helm replacement, admission gate for
  the `dev-only` label): comment on AGE-10.
- **Multi-node Kind**: open a new issue tagged `kind-followup`.
- **GitHub Actions Kind smoke**: comment on AGE-10.
- **Anything else**: open a new issue and link this guide.
