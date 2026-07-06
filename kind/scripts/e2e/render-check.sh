#!/usr/bin/env bash
# kind/scripts/e2e/render-check.sh — offline render gate for e2e overlays
# (overlay-render-contract.md RC-1..RC-4 for file; RC-5..RC-8 for openbao;
# RC-9 resource-list drift for e2e/{file,openbao} and openbao/base).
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

# RC-9: every on-disk resource file is listed in kustomization.yaml and vice versa.
check_resource_list_drift() {
    local dir="$1"
    local label="$2"
    local drift
    drift="$(python3 - "${dir}" <<'PY'
import os
import re
import sys

overlay_dir = sys.argv[1]
kust_path = os.path.join(overlay_dir, "kustomization.yaml")
if not os.path.isfile(kust_path):
    print(f"missing kustomization.yaml in {overlay_dir}", file=sys.stderr)
    sys.exit(1)

with open(kust_path, encoding="utf-8") as fh:
    content = fh.read()

def is_local_ref(path: str) -> bool:
    return not (path.startswith("../") or path.startswith("../../"))

listed = set()
for raw in content.splitlines():
    line = raw.split("#", 1)[0].rstrip()
    if not line.strip():
        continue
    stripped = line.strip()

    m = re.match(r"^- path:\s*(.+)$", stripped)
    if m:
        listed.add(m.group(1).strip().strip("'\""))
        continue

    m = re.match(r"^- config\.yaml=(.+)$", stripped)
    if m:
        listed.add(m.group(1).strip().strip("'\""))
        continue

    m = re.match(r"^- ([^:]+)$", stripped)
    if m:
        ref = m.group(1).strip().strip("'\"")
        if is_local_ref(ref) and ref.endswith((".yaml", ".yml")):
            listed.add(ref)

on_disk = set()
for root, _, filenames in os.walk(overlay_dir):
    for filename in filenames:
        if filename == "kustomization.yaml":
            continue
        rel = os.path.relpath(os.path.join(root, filename), overlay_dir)
        on_disk.add(rel)

missing_from_kust = sorted(on_disk - listed)
unreferenced_on_disk = sorted(listed - on_disk)
errors = []
if missing_from_kust:
    errors.append("on disk but not listed: " + ", ".join(missing_from_kust))
if unreferenced_on_disk:
    errors.append("listed but absent on disk: " + ", ".join(unreferenced_on_disk))
if errors:
    print("; ".join(errors))
    sys.exit(1)
PY
)" || {
        echo "render-check: RC-9 failed for ${label} — ${drift}" >&2
        exit 1
    }
}

# Note (mcp-demo cross-variant coupling): deploy/kustomize/e2e/mcp-demo is
# included in this RC-9 drift sweep — and check_mcp_demo_overlay below runs
# unconditionally — even when VARIANT=openbao, since 033-mcp-secrets-demo's
# gates are file-provider-only invariants that must hold regardless of which
# variant this script was invoked for.
for drift_dir in \
    "${REPO_ROOT}/deploy/kustomize/e2e/file" \
    "${REPO_ROOT}/deploy/kustomize/e2e/openbao" \
    "${REPO_ROOT}/deploy/kustomize/e2e/mcp-demo" \
    "${REPO_ROOT}/deploy/kustomize/openbao/base"; do
    check_resource_list_drift "${drift_dir}" "${drift_dir#"${REPO_ROOT}"/}"
done

# mcp-demo overlay invariants (033-mcp-secrets-demo / demo-overlay-contract.md §1).
check_mcp_demo_overlay() {
    local mcp_overlay="${REPO_ROOT}/deploy/kustomize/e2e/mcp-demo"
    local file_overlay="${REPO_ROOT}/deploy/kustomize/e2e/file"
    local base_config="${REPO_ROOT}/deploy/kustomize/dev/kind/configs/secret-broker-config.yaml"

    if [[ ! -d "${mcp_overlay}" ]]; then
        echo "render-check: mcp-demo failed — missing overlay at ${mcp_overlay}" >&2
        exit 1
    fi

    local mcp_rendered file_rendered
    mcp_rendered="$("${KUSTOMIZE}" build "${mcp_overlay}")" || {
        echo "render-check: mcp-demo failed — kustomize build exited non-zero" >&2
        exit 1
    }

    if ! grep -q 'revalidation_interval: "5s"' <<<"${mcp_rendered}"; then
        echo "render-check: mcp-demo failed — identity.revalidation_interval \"5s\" not in rendered output" >&2
        exit 1
    fi

    if grep -q 'cert-manager.io/' <<<"${mcp_rendered}"; then
        echo "render-check: mcp-demo failed — cert-manager.io resource present" >&2
        exit 1
    fi
    if grep -qE '^  name: openbao$' <<<"${mcp_rendered}"; then
        echo "render-check: mcp-demo failed — openbao workload present" >&2
        exit 1
    fi

    file_rendered="$("${KUSTOMIZE}" build "${file_overlay}")"

    local resource_drift
    resource_drift="$(python3 - "${mcp_rendered}" "${file_rendered}" <<'PY'
import sys

def resource_keys(manifests: str) -> set[str]:
    keys: set[str] = set()
    for doc in manifests.split("\n---\n"):
        if not doc.strip():
            continue
        kind = None
        name = None
        for line in doc.splitlines():
            if line.startswith("kind: "):
                kind = line.split(": ", 1)[1].strip()
            if line.startswith("  name: "):
                name = line.split(": ", 1)[1].strip()
        if kind and name:
            keys.add(f"{kind}/{name}")
    return keys

mcp_keys = resource_keys(sys.argv[1])
file_keys = resource_keys(sys.argv[2])
only_mcp = sorted(mcp_keys - file_keys)
only_file = sorted(file_keys - mcp_keys)
if only_mcp or only_file:
  parts = []
  if only_mcp:
    parts.append("only in mcp-demo: " + ", ".join(only_mcp))
  if only_file:
    parts.append("only in e2e/file: " + ", ".join(only_file))
  print("; ".join(parts))
  sys.exit(1)
PY
)" || {
        echo "render-check: mcp-demo failed — resource set drift vs e2e/file — ${resource_drift}" >&2
        exit 1
    }

    if ! grep -q 'revalidation_interval: "60s"' "${base_config}"; then
        echo "render-check: mcp-demo failed — base secret-broker-config source missing \"60s\"" >&2
        exit 1
    fi

    local dev_kind_overlay="${REPO_ROOT}/deploy/kustomize/dev/kind"
    local dev_kind_rendered
    dev_kind_rendered="$("${KUSTOMIZE}" build "${dev_kind_overlay}")" || {
        echo "render-check: mcp-demo failed — kustomize build ${dev_kind_overlay} exited non-zero" >&2
        exit 1
    }
    if ! grep -q 'revalidation_interval: "60s"' <<<"${dev_kind_rendered}"; then
        echo "render-check: mcp-demo failed — dev/kind render leaked demo interval (expected \"60s\")" >&2
        exit 1
    fi

    local file_rendered_config
    file_rendered_config="$("${KUSTOMIZE}" build "${file_overlay}")"
    if ! grep -q 'revalidation_interval: "60s"' <<<"${file_rendered_config}"; then
        echo "render-check: mcp-demo failed — e2e/file render leaked demo interval (expected \"60s\")" >&2
        exit 1
    fi

    check_demo_seed_parity

    echo "render-check: deploy/kustomize/e2e/mcp-demo OK (demo overlay invariants)"
}

# SC-008: demo seed entries in deploy/kustomize/dev/kind/seeds.yaml must match
# examples/data/seeds.yaml (demo-overlay-contract.md §3).
check_demo_seed_parity() {
    local deploy_seeds="${REPO_ROOT}/deploy/kustomize/dev/kind/seeds.yaml"
    local reference_seeds="${REPO_ROOT}/examples/data/seeds.yaml"

    if [[ ! -f "${deploy_seeds}" ]]; then
        echo "render-check: mcp-demo failed — missing ${deploy_seeds}" >&2
        exit 1
    fi
    if [[ ! -f "${reference_seeds}" ]]; then
        echo "render-check: mcp-demo failed — missing ${reference_seeds}" >&2
        exit 1
    fi

    local drift
    drift="$(python3 - "${deploy_seeds}" "${reference_seeds}" <<'PY'
import re
import sys

DEMO_PREFIXES = ("payments/", "reporting/")


def demo_entries(path: str) -> dict[str, dict[str, str]]:
    with open(path, encoding="utf-8") as fh:
        text = fh.read()

    entries: dict[str, dict[str, str]] = {}
    current_path: str | None = None
    current: dict[str, str] = {}

    for line in text.splitlines():
        m_path = re.match(r"^\s*- path:\s*(\S+)", line)
        if m_path:
            if current_path and current_path.startswith(DEMO_PREFIXES):
                entries[current_path] = current
            current_path = m_path.group(1)
            current = {}
            continue
        if current_path is None:
            continue
        m_value = re.match(r'^\s*value:\s*"(.*)"\s*$', line)
        if m_value:
            current["value"] = m_value.group(1)
            continue
        m_b64 = re.match(r'^\s*value_base64:\s*"(.*)"\s*$', line)
        if m_b64:
            current["value_base64"] = m_b64.group(1)

    if current_path and current_path.startswith(DEMO_PREFIXES):
        entries[current_path] = current

    return entries


deploy = demo_entries(sys.argv[1])
reference = demo_entries(sys.argv[2])

errors: list[str] = []
for path in sorted(set(deploy) | set(reference)):
    if path not in deploy:
        errors.append(f"missing in deploy/kind/seeds.yaml: {path}")
        continue
    if path not in reference:
        errors.append(f"missing in examples/data/seeds.yaml: {path}")
        continue
    if deploy[path] != reference[path]:
        errors.append(f"drift at {path}: deploy={deploy[path]!r} reference={reference[path]!r}")

if errors:
    print("; ".join(errors))
    sys.exit(1)
PY
)" || {
        echo "render-check: mcp-demo failed — demo seed doc-parity drift — ${drift}" >&2
        exit 1
    }
}

check_mcp_demo_overlay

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

    echo "render-check: deploy/kustomize/e2e/${VARIANT} OK (RC-1..RC-9)"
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

    echo "render-check: deploy/kustomize/e2e/${VARIANT} OK (RC-5..RC-9)"
    exit 0
fi

if [[ "${VARIANT}" == "mcp-demo" ]]; then
    # mcp-demo invariants are exercised by check_mcp_demo_overlay (always run above).
    echo "render-check: deploy/kustomize/e2e/mcp-demo OK (standalone variant)"
    exit 0
fi

echo "render-check: unknown variant '${VARIANT}' (accepted: file, openbao, mcp-demo)" >&2
exit 64
