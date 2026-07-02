#!/usr/bin/env bash
# kind/scripts/e2e/render-check.sh — offline render gate for e2e overlays
# (overlay-render-contract.md RC-1..RC-4 for file; RC-5..RC-8 added in T022).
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

# RC-1: kustomize build exits 0
rendered="$("${KUSTOMIZE}" build "${OVERLAY}")"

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
    echo "render-check: RC-4 failed — ${bad_replicas}" >&2
    exit 1
fi

echo "render-check: deploy/kustomize/e2e/${VARIANT} OK (RC-1..RC-4)"
