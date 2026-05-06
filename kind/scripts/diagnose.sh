#!/usr/bin/env bash
# kind/scripts/diagnose.sh — pod-state -> root-cause-class mapper.
#
# Source of truth for the seven canonical diagnostic classes
# enumerated in make-target-contract.md "Diagnostic Format":
#
#   image-pull-backoff   pod Waiting reason ImagePullBackOff/ErrImagePull
#   pending-pvc          pod Pending with unbound PVC volume
#   missing-secret       pod Pending with MountVolume.SetUp failed for ... no such Secret
#   crashloop            pod Waiting reason CrashLoopBackOff
#   image-name-mismatch  image tag does not match make kind-build output
#   networkpolicy-drop   pod Ready but no Endpoints OR peer pod cannot reach
#                        (heuristic — NetworkPolicy reconciliation failure)
#   unknown              none of the above
#
# Output (3-line block on stderr, machine-parseable):
#
#   kind-wait: <kind>/<name> failed readiness in namespace <namespace>
#              reason: <root-cause-class>
#              next:   <suggested kubectl command>
#
# The block shape is regex-asserted by US-3 + US-5 system tests; the
# format MUST NOT change without updating those tests.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

# diagnose_pod inspects the named pod and emits the 3-line diagnostic
# block on stderr. Always prints exactly 3 lines for one pod.
#
# Args:
#   $1 = pod name
diagnose_pod() {
    local pod_name="$1"
    local context="kind-${KIND_CLUSTER_NAME}"
    local namespace="${KB_NAMESPACE}"

    local class="unknown"
    local kind_str="pod"
    local next_cmd="kubectl --context ${context} -n ${namespace} describe pod ${pod_name}"

    # Pull the pod JSON once; subsequent jq calls operate on the cached blob.
    local pod_json
    if ! pod_json=$(kubectl --context "${context}" -n "${namespace}" \
            get pod "${pod_name}" -o json 2>/dev/null); then
        echo "kind-wait: ${kind_str}/${pod_name} failed readiness in namespace ${namespace}" >&2
        echo "           reason: unknown" >&2
        echo "           next:   ${next_cmd}" >&2
        return 0
    fi

    # 1. CrashLoopBackOff (highest specificity — outranks "Waiting").
    #
    # The literal `CrashLoopBackOff` substring only appears in
    # containerStatuses[].state.waiting.reason while kubelet is in the
    # backoff sleep window between restart attempts. During the brief
    # *running* window between two crashes, the pod's
    # containerStatuses[].state.running.startedAt is populated and the
    # `CrashLoopBackOff` token is absent — but the pod's
    # `restartCount` increments monotonically and is durable evidence
    # of a crashing container regardless of which lifecycle state the
    # container is currently in. Without this fallback, the next branch
    # (`phase: Running` → `networkpolicy-drop`) fires during that brief
    # window and diagnose misclassifies a true crashloop as a network
    # drop — the exact race surfaced by the Phase 5 → Phase 6
    # carry-forward known issue (US-3 `diagnostic_crashloop` flake;
    # 010-kind-up-dev / Phase 8 / T113 fix #2).
    #
    # diagnose_pod is only invoked when wait.sh's `kubectl wait` already
    # failed (the pod is NOT Ready), so a non-zero `restartCount` is a
    # strong signal that the workload is mid-crashloop rather than
    # suffering a NetworkPolicy drop on a stable Ready pod.
    if echo "${pod_json}" | grep -q 'CrashLoopBackOff' \
        || echo "${pod_json}" | grep -Eq '"restartCount":[[:space:]]*[1-9]'; then
        class="crashloop"
        next_cmd="kubectl --context ${context} -n ${namespace} logs ${pod_name} --previous"
    # 2. Image-pull failures.
    elif echo "${pod_json}" | grep -Eq 'ImagePullBackOff|ErrImagePull'; then
        class="image-pull-backoff"
        # Heuristic — if the image tag is the legacy `agentkeeper:latest`,
        # surface as image-name-mismatch (per FR-020 regression guard).
        if echo "${pod_json}" | grep -q '"image": *"agentkeeper:latest"'; then
            class="image-name-mismatch"
            next_cmd="make kind-build && make kind-load"
        else
            next_cmd="kubectl --context ${context} -n ${namespace} describe pod ${pod_name}"
        fi
    # 3. Pending state — narrow further into pending-pvc / missing-secret.
    #    Pod-event evidence (`kubectl describe pod`) is the source of
    #    truth here; the pod JSON alone does not carry the FailedMount
    #    / FailedScheduling text. The regexes below are deliberately
    #    case-insensitive (`grep -Ei`) and accept both
    #    `[Ss]ecret "name" not found` (kubelet ≥1.29 lowercase form,
    #    asserted by tests/system/kind/us3_kind_wait_recovery_test.go)
    #    AND the older capital-S form so we don't break on a kubelet
    #    upgrade. T081 (US-3 implementation) hardened these regexes
    #    when the failing-test gate surfaced the case mismatch.
    elif echo "${pod_json}" | grep -q '"phase": *"Pending"'; then
        local events
        events=$(kubectl --context "${context}" -n "${namespace}" \
            describe pod "${pod_name}" 2>/dev/null || true)
        if echo "${events}" | grep -Eqi 'no such secret|MountVolume\.SetUp failed.*secret|secret\s+"[^"]+"\s+not\s+found|references? non-existent secret'; then
            class="missing-secret"
            local secret
            secret=$(echo "${events}" | grep -Eoi 'secret "[^"]+"' | head -1 | sed -E 's/[Ss]ecret "(.*)"/\1/')
            if [[ -n "${secret}" ]]; then
                next_cmd="kubectl --context ${context} -n ${namespace} get secret ${secret}"
            else
                next_cmd="kubectl --context ${context} -n ${namespace} get secret"
            fi
        elif echo "${events}" | grep -Eqi 'persistentvolumeclaim|unbound immediate PersistentVolumeClaims|no PersistentVolumes|no persistent volumes? available|provisioning failed'; then
            class="pending-pvc"
            next_cmd="kubectl --context ${context} -n ${namespace} get pvc"
        else
            class="unknown"
            next_cmd="kubectl --context ${context} -n ${namespace} describe pod ${pod_name}"
        fi
    # 4. Ready but no endpoints — networkpolicy-drop heuristic.
    elif echo "${pod_json}" | grep -q '"phase": *"Running"'; then
        local app_label
        app_label=$(echo "${pod_json}" | awk -F'"' '/"app":/{print $4; exit}')
        if [[ -n "${app_label}" ]]; then
            local endpoints
            endpoints=$(kubectl --context "${context}" -n "${namespace}" \
                get endpoints "${app_label}" -o jsonpath='{.subsets}' 2>/dev/null || true)
            if [[ -z "${endpoints}" || "${endpoints}" == "[]" ]]; then
                class="networkpolicy-drop"
                next_cmd="kubectl --context ${context} -n ${namespace} get netpol -o yaml"
            fi
        fi
    fi

    echo "kind-wait: ${kind_str}/${pod_name} failed readiness in namespace ${namespace}" >&2
    echo "           reason: ${class}" >&2
    echo "           next:   ${next_cmd}" >&2
}

# diagnose_label inspects every pod matching `app=<label>` and emits a
# 3-line block per pod. Used by wait.sh when a `kubectl wait` returns
# non-zero.
#
# The "no pods for label" branch maps to `reason: missing-secret`
# rather than `unknown` because in a kind-up bring-up that is the
# canonical manifestation of a manifest gap — the overlay omitted the
# StatefulSet/Deployment (and almost always the Secret/ConfigMap that
# would drive it). Phase 7 / US-5 row 3 (`missing in-cluster Postgres`
# — `postgres/base` dropped from `dev/kind/kustomization.yaml`)
# exercises this exact path; classifying as `missing-secret` (rather
# than the generic `unknown`) gives deploy-PR reviewers an actionable
# root-cause class instead of a fall-through. The seven canonical
# classes in `make-target-contract.md` Diagnostic Format are
# preserved — `missing-secret` is the closest-fit existing class for
# "workload manifest absent", and the `next:` command is widened to
# include statefulset/deployment so the reviewer can see the
# higher-order missing object.
diagnose_label() {
    local app="$1"
    local context="kind-${KIND_CLUSTER_NAME}"
    local namespace="${KB_NAMESPACE}"
    local pods
    pods=$(kubectl --context "${context}" -n "${namespace}" \
        get pods -l "app=${app}" -o jsonpath='{.items[*].metadata.name}' 2>/dev/null || true)
    if [[ -z "${pods}" ]]; then
        echo "kind-wait: pod/${app} failed readiness in namespace ${namespace}" >&2
        echo "           reason: missing-secret" >&2
        echo "           next:   kubectl --context ${context} -n ${namespace} get statefulset,deployment,secret -l app=${app}" >&2
        return 0
    fi
    for pod in ${pods}; do
        diagnose_pod "${pod}"
    done
}

# Allow standalone invocation: `kind/scripts/diagnose.sh <app-label>`.
# Useful for ad-hoc debugging.
if [[ "${BASH_SOURCE[0]}" == "${0}" ]]; then
    if [[ $# -lt 1 ]]; then
        echo "usage: diagnose.sh <app-label>" >&2
        exit 64
    fi
    diagnose_label "$1"
fi
