#!/usr/bin/env bash
# kind/scripts/deploy-stack.sh — applies the dev/kind aggregation
# overlay onto an already-running Kind cluster.
#
# Contract (make-target-contract.md §kind-deploy-stack):
#   * Inputs: ${KB_NAMESPACE}, ${PROVIDER}.
#   * Preconditions: cluster exists; ${KB_NAMESPACE} is auto-created
#     here as a fallback (FR-024 — namespace is also pinned in every
#     kustomize base).
#   * Effect: kubectl apply -k deploy/kustomize/dev/kind/.
#   * On failure surfaces the raw kubectl error verbatim on stderr.
#   * Idempotent (kubectl apply -k semantics).
#
# Implementation note: the PROVIDER gate is enforced here too so a
# direct `make kind-deploy-stack PROVIDER=openbao` invocation
# short-circuits with the documented diagnostic before any apply.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
OVERLAY="${REPO_ROOT}/deploy/kustomize/dev/kind"

main() {
    assert_provider
    if [[ ! -d "${OVERLAY}" ]]; then
        echo "kind-deploy-stack: missing aggregation overlay at ${OVERLAY}" >&2
        exit 2
    fi
    ensure_namespace
    echo "kind-deploy-stack: applying ${OVERLAY#${REPO_ROOT}/}"
    # `if ! cmd; then local rc=$?` reads $? as 0 inside the negated
    # then-branch (the `!` already consumed the original exit code), so
    # FR-006 + FR-200 require the `|| rc=$?` capture shape — `||`
    # short-circuits past `set -e` AND preserves the real failure code
    # for the diagnostic + exit. (Cycle 1 / Finding 2 / QR-M2.)
    local rc=0
    kubectl --context "kind-${KIND_CLUSTER_NAME}" \
        apply -k "${OVERLAY}" || rc=$?
    if [[ ${rc} -ne 0 ]]; then
        echo "kind-deploy-stack: kubectl apply -k failed (exit ${rc})" >&2
        exit "${rc}"
    fi
}

main "$@"
