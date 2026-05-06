# Secret-Broker OpenBao Overlay

Kustomize overlay that deploys `secret-broker` with the OpenBao secret
provider enabled. Layered on top of `deploy/kustomize/secret-broker/base`.

This overlay is the canonical production manifest for the OpenBao
provider. The dev walkthrough in
[`specs/008-openbao-provider/quickstart.md`](../../../../specs/008-openbao-provider/quickstart.md)
§1–§6 does **not** require this overlay (it uses a static `/tmp/openbao-token`
on the host filesystem).

## Contents

| File | Purpose |
|------|---------|
| `kustomization.yaml` | Overlay entrypoint — composes `base/` + the resources below. |
| `configmap.yaml` | `secret-broker-config` patch with the nested `provider.openbao.*` schema (FR-090). |
| `deployment-patch.yaml` | Strategic-merge patch that mounts cert-manager-generated Secrets at `/var/run/broker/{jwt,openbao}/`. |
| `networkpolicy.yaml` | Egress policy permitting traffic to the `openbao` Service. |
| `certmanager.yaml` | **FR-104 + FR-105** — two `Certificate` resources that produce the broker's JWT signing key and OpenBao mTLS client cert. |
| `overlay-rendered.golden.yaml` | Byte-for-byte golden manifest pinned by `make kustomize-check`. Refresh via `make kustomize-regenerate` when the overlay change is intentional. |

## Prerequisites

### cert-manager ≥ v1.13

The overlay's `certmanager.yaml` declares two `cert-manager.io/v1`
`Certificate` resources. Applying the overlay against a cluster without
cert-manager installed will fail with a CRD-not-found error at apply time.

Install cert-manager once per cluster, using the upstream manifest or Helm
chart:

```bash
kubectl apply -f https://github.com/cert-manager/cert-manager/releases/download/v1.13.5/cert-manager.yaml
kubectl -n cert-manager rollout status deploy/cert-manager-webhook --timeout=120s
```

The overlay does **not** vendor cert-manager itself — cert-manager is a
cluster-scoped platform add-on and is expected to be managed by the
platform/ops team, not this workload.

### `agentkeeper-ca` Issuer / ClusterIssuer

Both Certificates reference `issuerRef: {name: agentkeeper-ca, kind: ClusterIssuer}`.
The overlay assumes that `agentkeeper-ca` is a **pre-existing** `ClusterIssuer`
in the cluster — it is **not** materialized by the overlay (cert-manager best
practice: cluster-scoped issuers are a platform concern).

`certmanager.yaml` ships three commented-out sample issuer manifests so the
operator makes a deliberate choice:

- **Self-signed `ClusterIssuer`** — dev / demo only. Chains of trust never
  leave the cluster; suitable for local testing.
- **Internal-CA `ClusterIssuer`** — recommended for production. Bring your
  own PEM-encoded CA cert+key in a Secret (in the `cert-manager` namespace),
  reference it via `spec.ca.secretName`.
- **Let's Encrypt `ClusterIssuer`** — for publicly-resolvable Gateway /
  Ingress certs only. NOT a substitute for `agentkeeper-ca`; the broker
  certs above target in-cluster SANs that Let's Encrypt cannot sign.

Uncomment the block that matches your cluster topology, move it into a
separate manifest (the overlay stays issuer-less by design), and apply it
before applying the overlay.

### Stakater Reloader

The overlay Deployment carries the
`reloader.stakater.com/auto: "true"` annotation so that
[Stakater Reloader](https://github.com/stakater/Reloader) auto-rolls
the broker on cert-manager Secret rewrites (see
[Rotation Semantics](#rotation-semantics)). Reloader is a
cluster-wide prerequisite — install it once per cluster (the overlay
does not vendor it):

```bash
kubectl apply -f https://raw.githubusercontent.com/stakater/Reloader/master/deployments/kubernetes/reloader.yaml
kubectl -n default rollout status deploy/reloader-reloader --timeout=120s
```

Without Reloader, operators MUST perform a manual
`kubectl rollout restart deploy/secret-broker` within the cert
`duration` window on every renewal (Day 60 JWT, Day 90 mTLS) or the
broker will continue operating with stale in-process cert material
until it is restarted by other means.

## Secret → ConfigMap Path Mapping

Each Certificate targets a `Secret` of the same name. `deployment-patch.yaml`
mounts those Secrets into the broker Pod; `configmap.yaml` references the
resulting file paths in the broker's `provider.openbao.*` config block.

| Certificate `metadata.name` | Secret key | Mount path | ConfigMap field |
|------------------------------|-----------|------------|-----------------|
| `broker-jwt-signing-key`     | `tls.key` | `/var/run/broker/jwt/tls.key` | `provider.openbao.auth.jwt.key_file` |
| `broker-openbao-client`      | `tls.crt` | `/var/run/broker/openbao/tls.crt` | `provider.openbao.tls.client.cert_file` |
| `broker-openbao-client`      | `tls.key` | `/var/run/broker/openbao/tls.key` | `provider.openbao.tls.client.key_file` |
| `broker-openbao-client`      | `ca.crt`  | `/var/run/broker/openbao/ca.crt`  | `provider.openbao.tls.ca.file` |

Cert-manager populates `tls.crt` + `tls.key` + `ca.crt` on every Secret it
issues from a CA-backed issuer; the overlay does not need separate TLS
materials.

## Rotation Semantics

cert-manager auto-renews each `Certificate` at 2/3 of the configured
`duration` (90d → renews at 60d; `renewBefore: 720h` ≈ 30d before
expiry). Renewal rewrites the target `Secret` in place. `rotationPolicy:
Always` is set on both `Certificate` resources so a re-issue also
rotates the private key, not just the certificate.

The broker does **NOT** hot-reload certificate materials in-process.
The drift is two-sided — JWT signing key and mTLS client cert each
reach a cached in-process state via a different code path — and both
halves require a **Pod restart within the cert `duration` window** to
pick up rotated PEM material.

##### JWT signing-key rotation

- `pkg/jwtissuer/issuer.go` (`NewIssuer`) reads `auth.jwt.key_file`
  **once at process startup**, parses the PEM, and caches the parsed
  private key in memory for the broker's lifetime. Startup re-reads the
  file fresh — a restart is not short-circuited by a stale parent
  process.
- Every subsequent `Issue()` call (used by `tryReauthLogin` on token
  re-authentication) signs with that cached in-memory key; **the file
  is never re-read** on re-auth.
- A cert-manager rewrite of `broker-jwt-signing-key` produces fresh
  PEM on disk, but the broker keeps minting JWTs signed with the stale
  private key until the Pod restarts. **Pod restart within the cert
  `duration` window is mandatory.**

##### mTLS client-cert rotation

- `pkg/openbao/provider.go` (`NewProvider`) calls
  `apiCfg.ConfigureTLS(...)` **once at process startup** with the
  configured file paths. That call bakes the loaded cert/key/CA into
  the cached `*api.Client`'s HTTP transport.
- `pkg/openbao/token_lifecycle.go` (`retryReauth`) reuses the **same**
  `*api.Client` and never rebuilds its HTTP transport, so re-auth alone
  will **NEVER** pick up rotated cert material.
- A cert-manager rewrite of `broker-openbao-client` produces fresh PEM
  on disk that the broker cannot see until `NewProvider` runs again,
  which only happens on Pod restart. **Pod restart within the cert
  `duration` window is mandatory.**

##### Canonical mitigation — Stakater Reloader

Both halves share a single canonical auto-rollout mitigation: the
overlay Deployment carries
`spec.template.metadata.annotations.reloader.stakater.com/auto: "true"`
so [Stakater Reloader](https://github.com/stakater/Reloader) fires a
rolling restart whenever cert-manager rewrites either
`broker-jwt-signing-key` or `broker-openbao-client`. The rollout causes
`NewIssuer` and `NewProvider` to re-execute on the fresh Pods, picking
up the rotated PEM for **both** halves simultaneously.

Stakater Reloader is a **cluster-wide prerequisite** alongside
cert-manager ≥ v1.13. Install it once per cluster before applying this
overlay; without Reloader (or an equivalent manual rollout on every
renewal), Day 60 (JWT keypair rotation) and Day 90 (mTLS `NotAfter`)
each become production outages because the broker's cached in-process
material outlives the on-disk PEM.

## DEV-only `secret-broker-encryption-key` Secret (FR-081 placeholder)

The OpenBao overlay inherits the `secret-broker-encryption-key` Secret
from `deploy/kustomize/secret-broker/base/`. **That Secret is a
DEV-only placeholder for the eventual FR-081 operator gate** and is
NOT intended to ship as-is to production:

- The base Secret carries `agentkeeper.io/dev-only: "true"` and a
  fixed plaintext key value chosen for local Kind / Testcontainers
  ergonomics. It is committed in cleartext on purpose so the test
  suite can reproduce broker behaviour without operator
  intervention. Production deployments MUST replace it with one of:
  - a cert-manager-issued key wrapped in a Kubernetes Secret
    (`kind: Certificate` + `secretName: secret-broker-encryption-key`),
    rotated under the same Reloader-driven flow as the OpenBao mTLS
    client cert above, OR
  - a real KMS-backed key reference (External Secrets Operator,
    Hashicorp Vault Secret Sync, AWS Secrets Manager CSI driver, etc.)
    that materialises the Secret from out-of-cluster key material.
- The optional `delete` patch on the inherited Secret in the overlay
  (so the production overlay starts with a clean slate) is
  intentionally **deferred to FR-081**. FR-081 is the canonical
  follow-up that introduces the operator-managed Secret lifecycle for
  this PRD; until that lands, the placeholder remains the
  least-surprise dev fixture. (Cycle 1 / Finding 6 / QR-H1.)

## Verifying the Overlay

```bash
# Render and diff against the golden manifest (FR-104 / FR-105 structural gate).
make kustomize-check

# If the overlay changes are intentional, regenerate the golden.
make kustomize-regenerate
```

`make kustomize-check` pins `metadata.name`, `spec.issuerRef.{name,kind}`,
`spec.secretName`, and `spec.privateKey.{algorithm,size}` byte-for-byte on
both Certificates, as well as the secret-broker Deployment volume wiring to
the two generated Secret names.
