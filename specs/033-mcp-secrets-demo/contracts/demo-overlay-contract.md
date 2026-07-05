# Contract: Demo Overlay + Seed Additions (`e2e/mcp-demo`)

**Feature**: `033-mcp-secrets-demo` | **Artifacts**: Kustomize overlay + seed YAML

Defines the only deployment-topology deltas the demo introduces: a thin overlay carrying
the demo-only revalidation-interval override (FR-011/FR-012/SC-007) and the three demo
seeds added to the canonical seed source + reference copy (FR-003/FR-014/FR-020/SC-008).

## 1. `deploy/kustomize/e2e/mcp-demo/` — the demo bring-up overlay

Composes the existing file-default aggregation and adds exactly one delta.

```yaml
# deploy/kustomize/e2e/mcp-demo/kustomization.yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: agentkeeper

resources:
  - ../file            # reuses dev/kind (4 services + postgres + seed-job) + dashboard/base

# Demo-only broker config merge: shorten the caller-identity revalidation interval so
# the revoke-to-blocked transition is presentable live (FR-011/SC-004). disableNameSuffixHash
# keeps the ConfigMap name stable so the broker Deployment's volume ref still resolves
# (mirrors dev/kind + e2e/file).
generatorOptions:
  disableNameSuffixHash: true

configMapGenerator:
  - name: secret-broker-config
    behavior: merge
    files:
      - config.yaml=configs/secret-broker-config.yaml
```

`configs/secret-broker-config.yaml` is a full re-render of the broker config
(`deploy/kustomize/dev/kind/configs/secret-broker-config.yaml`) with **only** this delta:

```yaml
identity:
  revalidation_interval: "5s"    # DEMO-ONLY (base default: "60s")
  session_ttl: "5m"
  session_rotation_threshold: 0.8
```

**Invariants (render gate)**:
- `kustomize build deploy/kustomize/e2e/mcp-demo` exits 0.
- The rendered `secret-broker-config` ConfigMap contains
  `identity.revalidation_interval: "5s"`.
- The rendered resource set equals `e2e/file`'s (same workloads: postgres + 4 services +
  `dashboard-api` + `dashboard-web` + `secret-seeder` Job) — the overlay adds **no**
  new workloads and **no** OpenBao/cert-manager resources (FR-013).
- `deploy/kustomize/dev/kind/configs/secret-broker-config.yaml` (base) and any non-demo
  render still carry `"60s"` — production defaults untouched (FR-012/SC-007).

**Why the deployed broker is unaffected**: the broker Deployment runs `--mode http`,
where `identity.revalidation_interval` is unused. The 5s value takes effect only for the
`secret-broker --mode mcp` process the demo exec's into the pod (which reads the same
mounted config). The override is therefore inherently scoped to the demo (SC-007).

## 2. Seed additions (existing pre-seeding mechanism — FR-003/FR-014)

Append the three demo secrets to the **deployed** seed source consumed by the
`secret-seeder` Job:

```yaml
# deploy/kustomize/dev/kind/seeds.yaml   (append; existing demo/* entries retained)
  - path: payments/db-password
    value: "demo-payments-db-password"

  - path: payments/api-token
    value: "demo-payments-api-token"

  - path: reporting/quarterly-report-key
    value: "demo-reporting-quarterly-report-key"
```

- Values are **demo-only, non-sensitive placeholders** (committed & world-readable;
  `examples/data/README.md` forbids real secrets).
- Seeded encrypted-at-rest by the existing Job via the file-provider AES-GCM codec
  (envelope byte `0x02`); no hand-written plaintext files, no new broker write API
  (FR-003/FR-014).
- "Exactly three demo secrets" (FR-003) = this set; the pre-existing generic kind seeds
  (`demo/greeting`, `demo/api-key`, `demo/example`) remain and are unrelated.

## 3. Doc-parity mirror (FR-020 / SC-008)

Mirror the identical three entries into the reference copy:

```yaml
# examples/data/seeds.yaml   (append the same 3 entries)
```

**Invariant (SC-008)**: `deploy/kustomize/dev/kind/seeds.yaml` and
`examples/data/seeds.yaml` MUST contain the identical set of demo secret entries. The
render/parity check compares the two seed sets (the demo's three paths must appear in
both); a drift fails the gate. (This extends the existing doc-parity convention already
documented in `examples/data/README.md`.)

## Non-goals

- No OpenBao variant (FR-013) — the overlay composes `e2e/file` only.
- No new services, PVCs, NetworkPolicies, or Postgres schema.
- No change to `e2e/file`, `dev/kind`, the service bases, or the `kind-*`/`e2e-*`
  golden/system tests.
