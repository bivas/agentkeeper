#!/usr/bin/env bash
# kind/scripts/wait.sh — ordered readiness loop for the agentkeeper
# stack.
#
# Order (FR-007 / R7): postgres -> client-admin -> session-manager
# -> secret-broker -> client-auditor.
#
# Per milestone:
#   "kind-wait: waiting for <name>"           on entry
#   "kind-wait: <name> Ready (PT<dur>S)"      on success
#
# On failure invokes kind/scripts/diagnose.sh which emits the canonical
# 3-line diagnostic block on stderr, then exits non-zero with a
# single failure-summary line on stderr naming the offender.
#
# Standalone-runnable (FR-007): `kind/scripts/wait.sh` works without
# an enclosing make recipe.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"
# shellcheck source=diagnose.sh
source "$(dirname "${BASH_SOURCE[0]}")/diagnose.sh"

# Total milestones the loop publishes. Hard-coded so the ">> [N/5]"
# prefix stays stable for the system test regex.
TOTAL_STEPS=5

# wait_for_pod waits for a pod with the given app label to reach Ready
# within KIND_TIMEOUT. On timeout it invokes diagnose_label to emit the
# 3-line diagnostic block and returns non-zero.
#
# Args:
#   $1 = step index (1..TOTAL_STEPS)
#   $2 = app label
#   $3 = workload kind ("Deployment" or "StatefulSet" — informational only)
wait_for_pod() {
    local step="$1"
    local app="$2"
    local kind_str="$3"
    local context="kind-${KIND_CLUSTER_NAME}"

    echo "kind-wait: waiting for ${app}"
    local start_ms
    start_ms=$(awk 'BEGIN{srand(); printf "%.0f", systime()*1000}' 2>/dev/null \
        || python3 -c 'import time; print(int(time.time()*1000))' 2>/dev/null \
        || echo 0)

    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            wait --for=condition=Ready --timeout="${KIND_TIMEOUT}" \
            pod -l "app=${app}" >/dev/null 2>&1; then
        diagnose_label "${app}"
        echo "kind-wait: ${kind_str}/${app} failed readiness within ${KIND_TIMEOUT}" >&2
        return 1
    fi

    local end_ms
    end_ms=$(awk 'BEGIN{srand(); printf "%.0f", systime()*1000}' 2>/dev/null \
        || python3 -c 'import time; print(int(time.time()*1000))' 2>/dev/null \
        || echo 0)
    local duration_ms=$(( end_ms - start_ms ))
    if (( duration_ms < 0 )); then
        duration_ms=0
    fi
    local pt
    pt=$(format_pt_duration "${duration_ms}")
    echo ">> [${step}/${TOTAL_STEPS}] ${app} Ready (${pt})"
    echo "kind-wait: ${app} Ready (${pt})"
}

main() {
    wait_for_pod 1 postgres        StatefulSet
    wait_for_pod 2 client-admin    Deployment
    wait_for_pod 3 session-manager Deployment
    wait_for_pod 4 secret-broker   Deployment
    wait_for_pod 5 client-auditor  Deployment
}

main "$@"
