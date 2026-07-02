# Contract: OpenBao server workload + `openbao-init` (openbao variant)

The net-new server behind the `openbao` Service the broker overlay already targets. Reproduces, in-cluster and idempotently, the tested Testcontainers recipe (`tests/system/openbao_helpers_test.go` — `enableJWTAuth`, `createSecretReadPolicy`). Lives at `deploy/kustomize/openbao/base/` (DEV-only).

## Server (`app: openbao`)

| Property | Value |
|----------|-------|
| Kind | StatefulSet, `replicas: 1` (FR-004) |
| Service | `openbao` (ClusterIP) port `8200` → matches broker `provider.openbao.address: https://openbao:8200` and egress netpol `podSelector app: openbao :8200` |
| Storage | PVC-backed file storage (persists init/seal state) |
| Image | `ghcr.io/openbao/openbao:latest` (GHCR, FR-101) |
| Listener | `:8200`, TLS via cert-manager `openbao-server` cert (SANs `openbao`, `openbao.agentkeeper.svc`, `openbao.agentkeeper.svc.cluster.local`), chaining to `agentkeeper-ca` so broker mTLS (`skip_verify: false`) validates it |
| NetworkPolicy | ingress `from app: secret-broker :8200`; egress DNS |

## `openbao-init` Job (`component: openbao-init`)

Runs once, ordered before readiness passes (data-model VR-6). Idempotent (safe re-run: skip already-initialised/enabled steps).

| # | Action | Contract |
|---|--------|----------|
| 1 | `operator init` | `SecretShares:1`, `SecretThreshold:1` (dev-grade); persist unseal key + root token to an in-cluster Secret |
| 2 | `operator unseal` | server reaches `Initialized && !Sealed` |
| 3 | enable KV v2 | mount `secret`, `version=2` (broker `kv.mount=secret`/`version=v2`) |
| 4 | enable JWT auth | mount `jwt` |
| 5 | configure JWT | `auth/jwt/config.jwt_validation_pubkeys = [<PEM>]` where `<PEM>` is the RSA public key extracted from cert-manager Secret `broker-jwt-signing-key` `tls.crt` |
| 6 | write policy | `secret-reader`: `read`,`list` on `secret/*`, `secret/data/*`, `secret/metadata/*` |
| 7 | create role | `broker`: `role_type=jwt`, `bound_audiences=[openbao]`, `bound_issuer=agentkeeper-broker`, `user_claim=sub`, `token_policies=[secret-reader]` |

**Acceptance (VR-7 / FR-007 / SC-004)**: a broker-minted JWT (issuer `agentkeeper-broker`, aud `openbao`, RS256, role `broker`) authenticates and reads `secret/*`. Proven by the openbao-variant `make e2e-smoke`.

**Failure semantics**: if any step fails, the Job fails (non-zero) with the offending step in its logs; the readiness gate must not proceed to smoke (fail loudly, not race). `kubectl wait --for=condition=Complete job/openbao-init` is the gate.

## Notes / deferred

- **Dev-grade sealing**: single-share unseal + persisted root token is DEV-only (kind demo). HA / auto-unseal (cloud KMS) is Out of Scope.
- **Reloader**: rotation-only prerequisite; unnecessary for a short-lived demo (90-day certs). Documented, not required for `e2e-smoke`.
- **Broker side is unchanged**: the broker consumes `secret-broker/overlays/openbao` verbatim (FR-006/FR-016).
