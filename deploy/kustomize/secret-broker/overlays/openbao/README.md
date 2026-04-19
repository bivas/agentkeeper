# Secret-Broker OpenBao Overlay

Kustomize overlay that deploys `secret-broker` with the OpenBao secret
provider enabled. Layered on top of `deploy/kustomize/base`.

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
| `secret.yaml` | Placeholder `Secret` declarations (non-cert-manager paths; kept for backward-compat discovery). |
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

- cert-manager auto-renews each `Certificate` at 2/3 of the configured
  `duration` (90d → renews at 60d; `renewBefore: 720h` ≈ 30d before
  expiry). Renewal rewrites the target `Secret` in place.
- The broker reads its PEM materials from the mounted file paths **on
  every token re-authentication** — the JWT signing key is re-read when
  the broker mints a new JWT for OpenBao login, and the mTLS client cert
  is re-read on every OpenBao client rebuild. There is **no in-process
  hot-reload** of certificate materials under this closure; stale
  in-memory material lingers only for the lifetime of the current OpenBao
  session token, which is bounded by the token TTL.
- No Pod restart is required — the kubelet-managed `Secret` projection
  onto `emptyDir` refreshes within the kubelet's standard sync period
  (~60s). Operators who require faster pickup can roll the broker
  Deployment manually.
- `rotationPolicy: Always` is set on both Certificates so a re-issue also
  rotates the private key, not just the certificate.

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
