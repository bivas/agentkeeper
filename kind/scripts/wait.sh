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

# Total milestones the loop publishes. Hard-coded so the ">> [N/6]"
# prefix stays stable for the system test regex.
# Step 6 = secret-seeder Job completion (US-2 / 012-kind-poc-demo).
TOTAL_STEPS=6

# wait_for_pod waits for a Deployment or StatefulSet rollout to complete
# within KIND_TIMEOUT.  `kubectl rollout status` is used instead of
# `kubectl wait pod -l` because the latter returns immediately (exit 1)
# when no pods match the selector yet — a common race between
# `kubectl apply -k` returning and the controller creating pods.
# `rollout status` correctly waits for the controller to reconcile the
# desired replica count before declaring failure.
#
# Args:
#   $1 = step index (1..TOTAL_STEPS)
#   $2 = app label / resource name (must match the Deployment/StatefulSet name)
#   $3 = workload kind ("Deployment" or "StatefulSet")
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

    local resource
    if [[ "${kind_str}" == "StatefulSet" ]]; then
        resource="statefulset/${app}"
    else
        resource="deployment/${app}"
    fi

    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            rollout status "${resource}" --timeout="${KIND_TIMEOUT}" \
            >/dev/null 2>&1; then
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

# wait_for_job waits for a Kubernetes Job named $2 to reach the Complete
# condition within KIND_TIMEOUT. On timeout it emits a 3-line diagnostic
# block (kubectl logs of the most recent failed pod) and returns non-zero.
#
# Args:
#   $1 = step index (1..TOTAL_STEPS)
#   $2 = Job name
wait_for_job() {
    local step="$1"
    local job="$2"
    local context="kind-${KIND_CLUSTER_NAME}"

    echo "kind-wait: waiting for job/${job}"
    local start_ms
    start_ms=$(awk 'BEGIN{srand(); printf "%.0f", systime()*1000}' 2>/dev/null \
        || python3 -c 'import time; print(int(time.time()*1000))' 2>/dev/null \
        || echo 0)

    # find_job_pod resolves the most recent pod for a job, falling back to an
    # empty string when no pod exists. {.items[-1]} is not supported in all
    # kubectl jsonpath implementations — we use {.items[*]} and take the last
    # token instead.
    find_job_pod() {
        kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            get pod -l "job-name=${job}" \
            --sort-by=.metadata.creationTimestamp \
            -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' \
            2>/dev/null | tail -n1 || true
    }

    # Fast-fail: if the job is already in Failed condition, emit the diagnostic
    # immediately instead of blocking for KIND_TIMEOUT.
    local already_failed
    already_failed=$(kubectl --context "${context}" -n "${KB_NAMESPACE}" \
        get "job/${job}" \
        -o "jsonpath={.status.conditions[?(@.type=='Failed')].status}" \
        2>/dev/null || true)
    if [[ "${already_failed}" == "True" ]]; then
        local pod
        pod=$(find_job_pod)
        echo "kind-wait: job/${job} failed to complete within ${KIND_TIMEOUT}" >&2
        echo "           reason: seed-job-failed" >&2
        if [[ -n "${pod}" ]]; then
            echo "           next:   kubectl --context ${context} -n ${KB_NAMESPACE} logs ${pod}" >&2
        else
            echo "           next:   kubectl --context ${context} -n ${KB_NAMESPACE} describe job/${job}" >&2
        fi
        return 1
    fi

    if ! kubectl --context "${context}" -n "${KB_NAMESPACE}" \
            wait --for=condition=Complete --timeout="${KIND_TIMEOUT}" \
            "job/${job}" >/dev/null 2>&1; then
        # Emit diagnostic: last pod logs for the job.
        local pod
        pod=$(find_job_pod)
        echo "kind-wait: job/${job} failed to complete within ${KIND_TIMEOUT}" >&2
        echo "           reason: seed-job-failed" >&2
        if [[ -n "${pod}" ]]; then
            echo "           next:   kubectl --context ${context} -n ${KB_NAMESPACE} logs ${pod}" >&2
        else
            echo "           next:   kubectl --context ${context} -n ${KB_NAMESPACE} describe job/${job}" >&2
        fi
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
    echo ">> [${step}/${TOTAL_STEPS}] ${job} Complete (${pt})"
    echo "kind-wait: ${job} Complete (${pt})"
}

# verify_fr026_labels enforces the FR-026 / Q1=A pod-template label
# matrix (kustomize-layout.md §3) at the cluster level: every
# secret-broker peer (client-admin, session-manager, secret-broker
# itself) MUST carry `role: broker-client` so the broker's
# NetworkPolicy ingress rule
# (`networkpolicy.yaml` `spec.ingress[].from[].podSelector.matchLabels.role: broker-client`)
# admits their traffic. Reverting the label on a peer is the FR-026
# regression case (Phase 7 / US-5 row 6) — the broker itself comes
# up Ready (NetworkPolicies operate at L3/L4, not at the pod's own
# readiness probe), so the bug is not surfaced by the per-step
# `kubectl wait --for=condition=Ready` loop above. This post-readiness
# label-correctness pass closes that gap by emitting the canonical
# `networkpolicy-drop` 3-line diagnostic naming the offending peer pod.
#
# The `agentkeeper.io/role: internal-service` companion label
# (FR-026 second leg, future-proofing for any auditor-side ingress
# NetworkPolicy) is intentionally NOT enforced here because no
# in-tree NetworkPolicy currently selects on it; adding enforcement
# would create false positives on an FR-064-future overlay that
# legitimately omits the label. The label IS asserted by the
# kustomize golden gate (FR-027) so any in-tree drift surfaces via
# `make kustomize-check`.
verify_fr026_labels() {
    local context="kind-${KIND_CLUSTER_NAME}"
    local namespace="${KB_NAMESPACE}"
    local app
    local label_value
    local pod_name
    for app in client-admin session-manager secret-broker; do
        label_value=$(kubectl --context "${context}" -n "${namespace}" \
            get pod -l "app=${app}" \
            -o jsonpath='{.items[0].metadata.labels.role}' 2>/dev/null || true)
        if [[ "${label_value}" == "broker-client" ]]; then
            continue
        fi
        pod_name=$(kubectl --context "${context}" -n "${namespace}" \
            get pod -l "app=${app}" \
            -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
        if [[ -z "${pod_name}" ]]; then
            pod_name="${app}"
        fi
        echo "kind-wait: pod/${pod_name} failed readiness in namespace ${namespace}" >&2
        echo "           reason: networkpolicy-drop" >&2
        echo "           next:   kubectl --context ${context} -n ${namespace} get netpol secret-broker -o jsonpath='{.spec.ingress[*].from[*].podSelector.matchLabels}' && kubectl --context ${context} -n ${namespace} get pod -l app=${app} -o jsonpath='{.items[0].metadata.labels}'" >&2
        echo "kind-wait: Deployment/${app} failed FR-026 label invariant (role=broker-client missing)" >&2
        return 1
    done
}

main() {
    wait_for_pod 1 postgres        StatefulSet
    wait_for_pod 2 client-admin    Deployment
    wait_for_pod 3 session-manager Deployment
    wait_for_pod 4 secret-broker   Deployment
    wait_for_pod 5 client-auditor  Deployment
    wait_for_job  6 secret-seeder
    verify_fr026_labels
}

main "$@"
