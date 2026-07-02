#!/usr/bin/env bash
# kind/scripts/e2e/render-check.sh — offline render gate for e2e overlays
# (overlay-render-contract.md RC-1..RC-4 for file; RC-5..RC-8 for openbao).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
KUSTOMIZE="${REPO_ROOT}/.cache/tools/bin/kustomize"
VARIANT="${1:-file}"

if [[ ! -x "${KUSTOMIZE}" ]]; then
    echo "render-check: run 'make tools' first (missing ${KUSTOMIZE})" >&2
    exit 2
fi

OVERLAY="${REPO_ROOT}/deploy/kustomize/e2e/${VARIANT}"
if [[ ! -d "${OVERLAY}" ]]; then
    echo "render-check: missing overlay at ${OVERLAY}" >&2
    exit 1
fi

# RC-1 / RC-5: kustomize build exits 0
rendered="$("${KUSTOMIZE}" build "${OVERLAY}")"

check_replicas_one() {
    local label="$1"
    local bad_replicas
    bad_replicas="$(python3 - "${rendered}" <<'PY'
import sys

text = sys.argv[1]
docs = text.split("\n---\n")
violations = []
for doc in docs:
    if not doc.strip():
        continue
    kind = None
    replicas = None
    for line in doc.splitlines():
        if line.startswith("kind: "):
            kind = line.split(": ", 1)[1].strip()
        if kind in ("Deployment", "StatefulSet") and line.startswith("  replicas:"):
            replicas = line.split(":", 1)[1].strip()
    if kind in ("Deployment", "StatefulSet"):
        if replicas != "1":
            violations.append(f"{kind}:replicas={replicas!r}")
if violations:
    print("; ".join(violations))
PY
)"
    if [[ -n "${bad_replicas}" ]]; then
        echo "render-check: ${label} failed — ${bad_replicas}" >&2
        exit 1
    fi
}

if [[ "${VARIANT}" == "file" ]]; then
    # RC-2: composed set in namespace agentkeeper
    required=(
        "kind: StatefulSet"
        "name: postgres"
        "kind: Deployment"
        "name: client-admin"
        "name: session-manager"
        "name: client-auditor"
        "name: secret-broker"
        "name: dashboard-api"
        "name: dashboard-web"
        "kind: Job"
        "name: secret-seeder"
    )
    for needle in "${required[@]}"; do
        if ! grep -q "${needle}" <<<"${rendered}"; then
            echo "render-check: RC-2 failed — rendered output missing ${needle}" >&2
            exit 1
        fi
    done
    if ! grep -q 'namespace: agentkeeper' <<<"${rendered}"; then
        echo "render-check: RC-2 failed — namespace agentkeeper not present" >&2
        exit 1
    fi

    # RC-3: no cert-manager / openbao leakage; broker uses file provider
    if grep -q 'cert-manager.io/' <<<"${rendered}"; then
        echo "render-check: RC-3 failed — cert-manager.io resource present" >&2
        exit 1
    fi
    if grep -qE '^  name: openbao$' <<<"${rendered}"; then
        echo "render-check: RC-3 failed — openbao Service/workload present" >&2
        exit 1
    fi
    if grep -q 'app: openbao' <<<"${rendered}"; then
        echo "render-check: RC-3 failed — openbao workload present" >&2
        exit 1
    fi
    if ! grep -q 'type: "file"' <<<"${rendered}"; then
        echo "render-check: RC-3 failed — broker provider.type file not found" >&2
        exit 1
    fi
    if grep -q 'type: "openbao"' <<<"${rendered}"; then
        echo "render-check: RC-3 failed — broker provider.type openbao leaked into file overlay" >&2
        exit 1
    fi

    # RC-4: every Deployment/StatefulSet has replicas: 1
    check_replicas_one "RC-4"

    echo "render-check: deploy/kustomize/e2e/${VARIANT} OK (RC-1..RC-4)"
    exit 0
fi

if [[ "${VARIANT}" == "openbao" ]]; then
    # RC-6: services + dashboard + openbao workload + init job + cert-manager
    required=(
        "kind: StatefulSet"
        "name: postgres"
        "kind: Deployment"
        "name: client-admin"
        "name: session-manager"
        "name: client-auditor"
        "name: secret-broker"
        "name: dashboard-api"
        "name: dashboard-web"
        "kind: StatefulSet"
        "name: openbao"
        "kind: Service"
        "port: 8200"
        "kind: Job"
        "name: openbao-init"
        "kind: ClusterIssuer"
        "name: agentkeeper-ca"
        "kind: Certificate"
        "name: broker-jwt-signing-key"
        "name: broker-openbao-client"
        "name: openbao-server"
    )
    for needle in "${required[@]}"; do
        if ! grep -q "${needle}" <<<"${rendered}"; then
            echo "render-check: RC-6 failed — rendered output missing ${needle}" >&2
            exit 1
        fi
    done
    if ! grep -q 'namespace: agentkeeper' <<<"${rendered}"; then
        echo "render-check: RC-6 failed — namespace agentkeeper not present" >&2
        exit 1
    fi

    # RC-7: broker uses openbao provider; no file provider config
    if ! grep -q 'type: "openbao"' <<<"${rendered}"; then
        echo "render-check: RC-7 failed — broker provider.type openbao not found" >&2
        exit 1
    fi
    if ! grep -q 'address: "https://openbao:8200"' <<<"${rendered}"; then
        echo "render-check: RC-7 failed — broker openbao address not found" >&2
        exit 1
    fi
    if grep -q 'type: "file"' <<<"${rendered}"; then
        echo "render-check: RC-7 failed — provider.type file leaked into openbao overlay" >&2
        exit 1
    fi

    # RC-8: broker→openbao egress + openbao ingress-from-broker netpols present
    if ! grep -q 'name: secret-broker-openbao-egress' <<<"${rendered}"; then
        echo "render-check: RC-8 failed — secret-broker-openbao-egress NetworkPolicy missing" >&2
        exit 1
    fi
    if ! grep -q 'name: openbao-ingress' <<<"${rendered}"; then
        echo "render-check: RC-8 failed — openbao ingress NetworkPolicy missing" >&2
        exit 1
    fi

    # RC-4 applies to openbao variant too (FR-004)
    check_replicas_one "RC-4"

    echo "render-check: deploy/kustomize/e2e/${VARIANT} OK (RC-5..RC-8)"
    exit 0
fi

echo "render-check: unknown variant '${VARIANT}' (accepted: file, openbao)" >&2
exit 64
