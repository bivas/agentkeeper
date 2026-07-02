# Phase 0 Research: End-to-End Kubernetes Aggregation Overlay (030-e2e-aggregation-overlay)

**Feature**: End-to-end k8s aggregation overlay — dashboard + 4 services + Postgres, file (default) or OpenBao secret provider (GitHub #40; parent epic #16).

**Input**: [`spec.md`](./spec.md). This document resolves every open design question needed to plan the feature and records the decisions, rationale, and rejected alternatives. All findings are grounded in the existing repository conventions (read directly, not assumed).

---

## 0. Existing patterns surveyed (source-of-truth inventory)

| Concern | Where it already lives | What it gives this feature |
|---------|------------------------|----------------------------|
| 4-service + Postgres aggregation | `deploy/kustomize/dev/kind/kustomization.yaml` | The canonical DEV-only overlay composing `postgres/base` + `client-auditor/base` + `client-admin/base` + `session-manager/base` + `secret-broker/base` + `dev/db-secrets/base` + `seed-job.yaml`, with `configMapGenerator … behavior: merge` injecting `auditor.base_url` into the three calling services, `disableNameSuffixHash: true`, and the `agentkeeper.io/dev-only: "true"` label (`labels:` with `includeSelectors: false`). |
| Client-side OpenBao pattern | `deploy/kustomize/secret-broker/overlays/openbao/` | `kustomization.yaml` (base + `networkpolicy.yaml` + `certmanager.yaml`, patches `configmap.yaml` + `deployment-patch.yaml`); nested `provider.openbao.*` config (address `https://openbao:8200`, `kv.mount=secret/version=v2/path_prefix=agentkeeper`, `auth.jwt.mount_path=jwt`, `key_file=/var/run/broker/jwt/tls.key`, `algorithm=RS256`, `issuer=agentkeeper-broker`, `audience=openbao`, `role=broker`, mTLS CA/client from `/var/run/broker/openbao/`); two cert-manager `Certificate`s (`broker-jwt-signing-key`, `broker-openbao-client`) referencing a **pre-existing** `agentkeeper-ca` `ClusterIssuer`; egress `NetworkPolicy` to `app: openbao:8200`; a byte-for-byte golden (`overlay-rendered.golden.yaml`) pinned by `make kustomize-check`. |
| Dashboard-api (BFF) base | `deploy/kustomize/dashboard-api/base/` | Deployment (`app: dashboard-api`, `role: dashboard-bff`, `agentkeeper.io/role: internal-service`, port 8084, `/healthz` + `/readyz`), Service `dashboard-api:8084`, ConfigMap with `operator.dev.{enabled,name,email}` + `upstream.{client_admin,session_manager}` + `downstreams.auditor` + `auditor.base_url` (WRITE-path sink), egress `NetworkPolicy` to `client-admin:8081` + `client-auditor:8088` + DNS. |
| Kind toolchain | `Makefile` (`kind-*` targets), `kind/scripts/*.sh`, `kind/cluster.yaml`, `docs/kind.md` | `PROVIDER ?= file`; `kind-up` = `create → build → load → load-infra → deploy-platform → deploy-stack → wait`; `deploy-stack.sh` applies `dev/kind`; `wait.sh` ordered readiness (postgres → admin → session → broker → auditor → seed-job) + FR-026 label gate; `example.sh` 8-step demo; `lib.sh` `assert_provider` (file → 0; **openbao → exit 1** with the AGE-7 / FR-082 follow-up diagnostic); background port-forward lifecycle. |
| End-to-end mutation→audit invariant | `tests/system/us_bff_users_onboarding_e2e_test.go` (#38) + `assertPairedAuditStep` | The exact "operator-intent + downstream service event share one `correlation_id`" invariant this feature's live-cluster smoke mirrors — through the BFF (`/api/users…`) with `X-Agentkeeper-Operator-*` headers. |
| OpenBao JWT-auth setup recipe | `tests/system/openbao_helpers_test.go` (`enableJWTAuth`, `createSecretReadPolicy`) | The exact server-side config the in-cluster init Job must reproduce: enable `jwt` auth, `auth/jwt/config` with `jwt_validation_pubkeys=[<broker pubkey PEM>]`, policy on `secret/*`+`secret/data/*`+`secret/metadata/*`, role `broker` (`role_type=jwt`, `bound_audiences=[openbao]`, `user_claim=sub`, `token_policies`). OpenBao image = `ghcr.io/openbao/openbao:latest` (GHCR, FR-101). |
| Provider verification gate | `Makefile` `kustomize-check` / `kustomize-regenerate`, `test-system: kustomize-check` | Golden-manifest drift gate; kustomize pinned at `v5.7.1`. |

**Not present in this worktree** (assumed upstream, see §7): the composed dashboard base `deploy/kustomize/dashboard/base/` (nginx + dashboard-api + ConfigMap + NetworkPolicy + Ingress) owned by **#37** (`029-dashboard-kustomize-overlay`, planned in a parallel worktree). Only the `dashboard-api/base/` BFF exists here today.

---

## 1. Decision — Aggregation overlay layout

**Decision**: Introduce a new `deploy/kustomize/e2e/` tree with two variant overlays, reusing existing bases rather than duplicating them:

```
deploy/kustomize/e2e/
├── file/            # default — layers the dashboard onto the proven dev/kind stack
│   └── kustomization.yaml        # resources: [../../dev/kind, ../../dashboard/base]  (+ optional dashboard-api dev-operator config merge)
└── openbao/         # opt-in — same stack but broker→openbao overlay + net-new OpenBao server + cert-manager
    └── kustomization.yaml        # resources: postgres/base, client-admin/base, session-manager/base,
                                  #            client-auditor/base, secret-broker/overlays/openbao,
                                  #            dashboard/base, dev/db-secrets/base, ../../openbao/base,
                                  #            seed-job(+seeds), cert-manager ClusterIssuer(dev self-signed)
                                  #  + configMapGenerator merges for auditor.base_url on the 3 calling services
```

The net-new **OpenBao server workload** lives in its own reusable base `deploy/kustomize/openbao/base/` (see §3) so it composes cleanly and is independently render-testable.

**Rationale**:
- The **file default becomes "the existing dev/kind stack + the dashboard"** — a one-line composition (`resources: [../../dev/kind, ../../dashboard/base]`). This maximizes reuse (FR-001, FR-016, Assumption "existing bases are reused, not rebuilt"), keeps the design as simple as the requirement allows (Constitution II), and inherits `dev/kind`'s proven ConfigMap merges, seed-job, and dev-only labelling unchanged.
- Keeping `dev/kind` and the `kind-up` surface **untouched** preserves the `010-kind-up-dev` contract and its golden/`//go:build kind` system tests — including the intentional `PROVIDER=openbao → exit 1` behaviour those tests assert. The new full-stack + provider-switch behaviour rides on a **separate `e2e-*` surface** (§5) rather than mutating the older gate. This is the lowest-risk path to "leave the existing kustomize verification gate green" (FR-017, SC-008).
- The OpenBao variant cannot simply "layer on `dev/kind`" because `dev/kind` hard-wires `secret-broker/base` + the file `provider.type: file` config. The openbao variant therefore lists components explicitly and swaps in `secret-broker/overlays/openbao` — an honest, if asymmetric, composition. The asymmetry is documented (edge case "provider switch leakage") and enforced by render assertions (§6).

**Alternatives considered**:
- *Extend `deploy/kustomize/dev/kind/` in place to include the dashboard and a provider toggle.* Rejected: mutates the frozen `010` contract, risks its golden + system tests, and overloads a DEV-contributor overlay with the e2e integration concern (violates single-responsibility of the overlay). The `dev/kind` overlay's own header says production paths must not consume it; bolting a provider switch onto it muddies that signal.
- *One overlay with a Kustomize component toggled by build args.* Rejected: Kustomize has no first-class conditional; emulating it with components + two entrypoints is exactly the two-overlay layout above, only less legible.

---

## 2. Decision — Provider switch (`PROVIDER=file` default, `PROVIDER=openbao` opt-in)

**Decision**: `make e2e-up` selects the overlay purely by the `PROVIDER` make variable (default `file`), applying `deploy/kustomize/e2e/${PROVIDER}`. The switch is all-or-nothing: `file` never applies cert-manager, the OpenBao server, or the broker openbao overlay; `openbao` never applies the file `provider.type: file` broker config. An unknown `PROVIDER` fails with `EX_USAGE` (64) listing the accepted set — mirroring the existing `assert_provider` shape in `kind/scripts/lib.sh`.

**Rationale**: FR-009 / SC-005 require a single deployment-time switch defaulting to file with no cross-contamination. Overlay-per-variant makes the switch a directory selection — the leak-proofing is structural (a file-path choice), not conditional logic. The existing repo already models `PROVIDER` as a first-class make variable (`docs/kind.md` §8), so this is idiomatic.

**Rejected**: a single overlay patched at apply time (`kubectl apply -k … then kubectl patch`) — non-atomic, leaks state between switches, and can't be render-verified offline.

---

## 3. Decision — Net-new OpenBao server workload (`deploy/kustomize/openbao/base/`)

**Decision**: Add a reusable, DEV-only OpenBao server base that the openbao variant composes:

- **Workload**: single-replica `StatefulSet` (name `openbao`, label `app: openbao`) — StatefulSet chosen over Deployment because OpenBao holds seal/init state on a PVC; single replica per FR-004.
- **Service**: `openbao` on `8200` (the exact target the broker overlay's `configmap.yaml` address `https://openbao:8200` and its egress `NetworkPolicy` `podSelector app: openbao:8200` already point at — zero broker-side change, FR-006).
- **Server config**: file storage on the PVC + TCP listener on `:8200` with TLS (cert-manager-issued server cert, so the broker's mTLS client trusts it) — OR, for the kind demo, a documented reduced-TLS listener; see §4 on the TLS decision.
- **NetworkPolicy**: ingress on `8200` from `app: secret-broker` (composes with the broker's existing egress-to-openbao rule to complete the path); DNS egress.
- **Init / unseal / JWT-config Job** (`openbao-init`): sequenced after the server is reachable; performs `operator init` (1 share / 1 threshold, dev-grade), `operator unseal`, enable KV v2 at `secret`, enable `jwt` auth at `jwt`, write `auth/jwt/config` with `jwt_validation_pubkeys` = the broker's public key (extracted from the cert-manager `broker-jwt-signing-key` Secret's `tls.crt`), write the `secret-reader` policy (`secret/*`, `secret/data/*`, `secret/metadata/*` → read/list), and create role `broker` (`role_type=jwt`, `bound_audiences=[openbao]`, `bound_issuer=agentkeeper-broker`, `user_claim=sub`, `token_policies=[secret-reader]`). This is the in-cluster, idempotent analogue of `enableJWTAuth`/`createSecretReadPolicy` in `tests/system/openbao_helpers_test.go`.

**Rationale**: The broker overlay is already a *client* of an `openbao` Service it does not own; the missing half is the server. Modelling it as its own base mirrors the "client-side OpenBao pattern to mirror for a server-side workload" directive, keeps it render-testable, and lets the init contract be pinned independently (FR-007, SC-004). Reproducing the tested `openbao_helpers_test.go` recipe guarantees the server accepts the broker's exact JWT (issuer `agentkeeper-broker`, audience `openbao`, RS256).

**Sequencing** (edge case "OpenBao not initialized/unsealed"): the `openbao-init` Job must reach `Complete` **before** the readiness gate declares success and before the smoke runs — enforced by the wait step ordering (§5), not raced. A sealed/un-configured server means the broker cannot resolve secrets; bring-up must block on init completion.

**Rejected alternatives**:
- *OpenBao dev-mode (`server -dev`, in-memory, root-token auto-unseal).* Rejected as the shipped path because it stores nothing on the PVC and auto-unseals with a fixed root token — it can't demonstrate the "initialize and unseal" requirement (FR-007) and hides the JWT-auth wiring. Dev-mode is documented as a fallback only.
- *Helm chart / OpenBao operator.* Rejected — Assumption "no new deployment tooling (Helm, an operator)". Kustomize + a Job stays within the repo's toolchain.
- *initContainer instead of a Job for init/unseal.* Rejected — init/unseal/JWT-config is a one-shot cluster-configuration action (like `secret-seeder`), not a per-pod concern; a `Job` matches the existing `seed-job.yaml` precedent and is observable via `kubectl wait --for=condition=Complete`.

---

## 4. Decision — cert-manager + issuer for the OpenBao variant

**Decision**: The openbao variant requires **cert-manager ≥ v1.13** (declared prerequisite, FR-008) plus an `agentkeeper-ca` `ClusterIssuer`. Because the broker overlay deliberately ships issuer-less (issuers are a platform concern) with three commented sample issuers, the e2e/openbao path provides a **self-signed `agentkeeper-ca` ClusterIssuer** (the documented dev/demo option (a) from `secret-broker/overlays/openbao/certmanager.yaml`) as a kind-only resource, applied by the `make e2e-up PROVIDER=openbao` orchestration (not vendored into the broker overlay). cert-manager itself is installed by the orchestration via the upstream manifest (`kubectl apply -f …/cert-manager.yaml`) — cert-manager is a cluster add-on, never a workload resource.

- The broker's two `Certificate`s (`broker-jwt-signing-key`, `broker-openbao-client`) come from the broker openbao overlay unchanged.
- The OpenBao **server** TLS cert: issue a third cert-manager `Certificate` (`openbao-server`, SANs `openbao`, `openbao.agentkeeper.svc`, `openbao.agentkeeper.svc.cluster.local`) from the same `agentkeeper-ca`, mounted by the server so the broker's mTLS client (`skip_verify: false`, CA from `broker-openbao-client`'s `ca.crt`) validates it. All three certs chain to one CA ⇒ the broker trusts the server and vice-versa.
- **Stakater Reloader** is a documented prerequisite for *rotation* only. For a short-lived kind demo (90-day cert duration), rotation never fires, so Reloader is **optional for the demo** and noted as required only for long-lived clusters. (Matches the broker overlay README.)

**Rationale**: Reuses the exact issuer/cert machinery the broker overlay already documents; a single self-signed CA is the least-surprise dev choice and lets all mTLS/JWT material chain to one trust root without external PKI. Keeping cert-manager install in the orchestration (not the overlay) honours the "issuers/CRDs are a platform concern" convention and the edge case "cert-manager absent → declared, documented failure".

**Rejected**: skipping mTLS on the OpenBao listener to avoid the server cert. Rejected — the broker overlay config sets `tls.skip_verify: false` and mounts a client cert; a plaintext server would force a broker-config change (violates FR-016 "no service/config behaviour change beyond provider selection"). A documented `skip_verify`/plaintext fallback is noted for constrained demos only.

---

## 5. Decision — `make e2e-up` orchestration + smoke, and its relationship to `kind-up`

**Decision**: Add an `e2e-*` make surface that composes the existing `kind-*` building blocks but applies the e2e overlays and honours the full provider switch:

- `make e2e-up` (`PROVIDER=file` default): `kind-create` → `kind-build` (incl. `dashboard-api` + nginx image if the dashboard base needs one) → `kind-load` → apply `deploy/kustomize/e2e/file` → wait (ordered readiness incl. `dashboard-api` + dashboard/nginx). Reuses `kind/scripts/lib.sh` + `wait.sh` helpers.
- `make e2e-up PROVIDER=openbao`: additionally install cert-manager, apply the `agentkeeper-ca` ClusterIssuer, load `ghcr.io/openbao/openbao:latest`, apply `deploy/kustomize/e2e/openbao`, **wait for `job/openbao-init` Complete** (init/unseal/JWT-config) before/within the readiness gate, then seed.
- `make e2e-smoke`: the live-data round trip (both variants) — see §6.
- Teardown reuses `make kind-down` (same cluster name).

The `e2e` scripts live under `kind/scripts/e2e/` (reusing `lib.sh`) and use their **own** provider gate (`file` and `openbao` both valid) — they do **not** call the `010` `assert_provider` (which intentionally rejects openbao and is contract-frozen by the `kind-up` system tests). `docs/kind.md` §8 / §11 explicitly frames `PROVIDER=openbao` end-to-end as the **AGE-7 / FR-082 follow-up** — i.e. this feature — so `e2e-up` is where that follow-up is delivered while `kind-up` stays as documented.

**Rationale**: FR-013 mandates `make e2e-up` (default file) with `PROVIDER=openbao` opt-in that loads images, applies, waits, (on OpenBao) unseals, and seeds. Reusing the `kind-*` primitives avoids re-implementing cluster/build/load/wait; a distinct `e2e-*` namespace avoids regressing the `kind-up` contract. New targets are added to `.PHONY` and kept out of `make all`'s critical path (they need a live cluster) — consistent with how `test-kind` is opt-in and not wired into `make test`.

**Rejected**: overloading `make kind-up` with the dashboard + provider switch (regresses `010` tests, per §1); a standalone shell entrypoint outside `make` (breaks the "Build system: make" standard).

---

## 6. Decision — End-to-end smoke check (both variants)

**Decision**: `make e2e-smoke` (script `kind/scripts/e2e/smoke.sh`) drives the **BFF path** and asserts the correlated audit pair, mirroring `assertPairedAuditStep` from the #38 test:

1. Port-forward the dashboard entrypoint (nginx/Ingress) + client-auditor.
2. `POST /api/users` **through the dashboard BFF** with `X-Agentkeeper-Operator-Name/-Email` (dev-operator identity) → create client; then create an API key (`POST /api/users/{id}/api-keys`) → the credential secret is stored via the secret-broker into the active provider (file or OpenBao).
3. Resolve the stored secret back through the secret-broker (`POST /v1/secrets/access`) to prove round-trip storage/retrieval on the active provider.
4. Query client-auditor (`GET /v1/events`) and assert a **paired operator-intent (`dashboard-api`) + downstream service event** sharing one `correlation_id` (the live analogue of `assertPairedAuditStep`, e.g. `dashboard-api api_key.create` ↔ `session-manager apikey.created`).

The same script runs unchanged against both variants — only the provider behind the broker differs. It reuses `example.sh`'s `curl_json` / step-emitter conventions and the `SESSION_TOKEN`-never-logged security rule.

**Rationale**: FR-014/FR-015 + SC-003/SC-004 require the live-cluster analogue of the #38 Testcontainers invariant, exercised through the dashboard/BFF, on both providers. Reusing the #38 assertion shape guarantees semantic parity ("the platform works end-to-end on real data", not just "pods are Ready").

**Open dependency**: the exact dashboard entrypoint (nginx Service/Ingress name + port) and how the dev-operator identity is injected (`--dev-operator=<name>` flag vs. `operator.dev.enabled=true`/`X-Agentkeeper-Operator-*` headers) are owned by the #37 dashboard base — see §7. The smoke's identity injection is written against the #37 entrypoint once it lands.

---

## 7. Decision — #37 dashboard base as an assumed upstream interface

**Decision**: Treat `deploy/kustomize/dashboard/base/` (nginx + `dashboard-api` Deployments/Services/ConfigMap/NetworkPolicy/Ingress, per the #37 spec `029-dashboard-kustomize-overlay`) as an **assumed upstream dependency**. This feature composes it by reference; it does not author it. The e2e/file overlay lists `../../dashboard/base` as a resource. Final integration — the entrypoint name/port, the nginx `X-Forwarded-*` preservation, and the `--dev-operator` wiring — MUST be verified once #37 lands.

**Rationale**: The user's working scope and the spec Dependencies both flag #37 as an in-flight parallel dependency not visible here. Planning against its documented shape (per the #37 spec) is required to proceed; the assumption is recorded so tasks/implementation re-verify at integration time.

**Interface assumptions (to re-verify against #37)**:
- Path: `deploy/kustomize/dashboard/base/` renders cleanly and composes `dashboard-api/base` (already present here).
- Entrypoint: an nginx Service (and/or Ingress) fronting the BFF; nginx preserves `X-Forwarded-*` upstream→BFF unchanged (FR-011).
- Operator identity: `dashboard-api --dev-operator=<name>` for dev (FR-010); the `dashboard-api` config here exposes `operator.dev.{enabled,name,email}` + `operator.name_header/email_header` (`X-Agentkeeper-Operator-Name/-Email`) — the #37 base is expected to enable the dev path.

---

## 8. Decision — NetworkPolicy composition posture (US4 / FR-012 / SC-006)

**Decision**: Verify the composed posture empirically on a policy-enforcing CNI, and pin the required/denied connection matrix in the quickstart. Surveyed policies:

| Pod | Policy present? | Ingress | Egress |
|-----|-----------------|---------|--------|
| `postgres` | none | default-allow | default-allow |
| `client-admin` | none | default-allow | default-allow |
| `session-manager` | none | default-allow | default-allow |
| `client-auditor` | `client-auditor` | from `agentkeeper.io/role: internal-service` :8088 | DNS |
| `secret-broker` (base) | `secret-broker` | from `role: broker-client` :8080 | session-manager:8082, client-admin:8081, kube-dns, client-auditor:8088 |
| `secret-broker` (openbao) | `+ secret-broker-openbao-egress` | — | + `app: openbao`:8200 |
| `dashboard-api` | `dashboard-api` | none declared | client-admin:8081, client-auditor:8088, DNS |
| `openbao` (net-new, §3) | `openbao` | from `app: secret-broker`:8200 | DNS |

**Findings / risks to verify (US4 is precisely the gate that catches these)**:
1. **Postgres/admin/session-manager are default-allow** (no policy selects them). The composed posture is therefore permissive there; US4's "deny everything else" is only partially enforced today. Adding restrictive policies for those pods is **out of scope** for this composition feature (they belong to the owning service bases) — but the composed posture MUST be *documented* so the gap is understood, not silent.
2. **`dashboard-api` egress omits `session-manager`** (only client-admin + client-auditor + DNS), yet the BFF must reach `session-manager` to create API keys (the #38 `api_key.create → session-manager apikey.created` step; `dashboard-api` config references `session_manager.base_url`). Because `session-manager` is currently default-allow on *ingress*, the connection is not blocked today — but the `dashboard-api` **egress** policy would drop it if session-manager egress is not added. This is a concrete **composition-gap candidate** the US4 verification must exercise (dashboard→session-manager). Resolution likely lands in the #37 dashboard base or the aggregation overlay; flagged here for tasks.
3. **`dashboard-api` config `session_manager.base_url` uses port `8083`** while the `session-manager` Service is `:8082` — an inconsistency inherited from the `dashboard-api` base. Flagged for verification during US2/US4 (may already be reconciled by #37 or a session-manager port change; not this feature's to fix, but the smoke will surface it).
4. **broker→openbao** egress (openbao variant) composes cleanly: broker overlay egress `app: openbao:8200` + the net-new `openbao` ingress `app: secret-broker:8200` (§3) form the complete permitted path with nothing else opened.

**Rationale**: FR-012/SC-006 require verifying the composed union permits every required path and denies the rest, with no silent gap. The survey converts "verify NetworkPolicies compose" into a concrete, testable connection matrix and surfaces the two real risk edges (dashboard→session-manager egress; default-allow backends) up front.

**Rejected**: authoring new restrictive policies for postgres/admin/session-manager here — out of scope (owned by those bases; FR-016 "compose, don't re-author").

---

## 9. Decision — Testing strategy (Constitution I)

**Decision**: Because this is a pure **deployment/topology** feature with essentially no new Go domain logic, TDD is honoured at the **system-test level per user story**, plus an offline **render gate**:

- **Render gate (US1, fast, offline)**: `kustomize build deploy/kustomize/e2e/file` and `…/e2e/openbao` exit 0 and emit the expected composed resource set (dashboard + 4 services + Postgres [+ openbao server + certs]); a resource-list-drift check (file-on-disk ⟺ listed-in-kustomization). Extend/mirror the existing `make kustomize-check` golden pattern for the new overlays.
- **Kind system tests (`//go:build kind`, `make test-kind`)** — one per story, mirroring `tests/system/kind/us{1,3,4,5}_*_test.go`:
  - US1: `make e2e-up` (file) → all workloads Ready @1 replica, dashboard reachable, no cert-manager/OpenBao present.
  - US2: BFF mutation → secret stored/resolved via broker → correlated audit pair (file).
  - US3: `make e2e-up PROVIDER=openbao` → OpenBao init/unseal/JWT configured, broker on openbao overlay, same smoke passes.
  - US4: composed NetworkPolicy matrix — required paths permitted, representative denials refused, both variants.
  - US5: dev-operator identity resolved; `X-Forwarded-*` preserved to BFF.
- **Any new Go** (e.g. a smoke helper) follows unit-test-first; bash scripts are covered by the kind system tests exercising them.

**Rationale**: Constitution I mandates a system test per story and TDD; the constitution's "unit test before production code" is satisfied vacuously where no new Go production code exists, and the render gate + kind system tests provide the executable proof. This is recorded in the Constitution Check (plan.md) as a justified test-shape, not a waiver.

---

## 10. Resolved unknowns summary

| Spec cue | Resolution |
|----------|------------|
| Overlay layout (Assumption: e2e tree vs. extend dev/kind) | New `deploy/kustomize/e2e/{file,openbao}/`; file layers `dev/kind` + `dashboard/base` (§1). |
| Provider switch mechanism | `PROVIDER` make var → overlay directory selection; unknown → EX_USAGE 64 (§2). |
| OpenBao server workload shape | `deploy/kustomize/openbao/base/` StatefulSet + Service `openbao:8200` + PVC + ingress netpol + `openbao-init` Job (§3). |
| JWT auth / policy config | Reproduce `enableJWTAuth`/`createSecretReadPolicy` recipe; pubkey from `broker-jwt-signing-key` Secret `tls.crt` (§3). |
| cert-manager / issuer | cert-manager ≥1.13 installed by orchestration; self-signed `agentkeeper-ca` ClusterIssuer (dev); 3 certs chain to it; Reloader optional for demo (§4). |
| `make e2e-up` design | New `e2e-*` surface reusing `kind-*` primitives; distinct provider gate; not in `make all` (§5). |
| Smoke check | BFF-path mutation + broker resolve + correlated audit-pair assertion, both variants (§6). |
| #37 dashboard base | Assumed upstream `deploy/kustomize/dashboard/base/`; re-verify entrypoint/identity/`X-Forwarded-*` at integration (§7). |
| NetworkPolicy composition | Connection matrix documented; two real gap-candidates flagged for US4 (§8). |
| Testing | Render gate + one kind system test per story; TDD at system-test level (§9). |

No `NEEDS CLARIFICATION` markers remain.
