#!/usr/bin/env bash
# kind/scripts/status.sh — one-shot health table for the agentkeeper
# stack in ${KB_NAMESPACE}.
#
# Contract (make-target-contract.md §kind-status):
#   * Columns covered: Deployments (Ready/Available), StatefulSets
#     (readyReplicas vs replicas), PVCs (Bound/Pending), Services
#     (Type/ClusterIP/Endpoints).
#   * Exit 0 only when EVERY Deployment is Available, EVERY
#     StatefulSet has readyReplicas == replicas, EVERY PVC is Bound,
#     and EVERY Service has at least one Endpoint.
#   * Exit 1 with the failing rows highlighted otherwise.
#   * Pure-read on the cluster — idempotent (FR-009).
#
# The output shape is intentionally human-readable; downstream system
# tests that need machine-parseable signals call kubectl directly
# (see tests/system/kind/us3_kind_wait_recovery_test.go), not this
# script.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

CONTEXT="kind-${KIND_CLUSTER_NAME}"

# kbctl is a thin wrapper around the wrapped form so error codes
# bubble up. Returns the kubectl exit code unchanged.
kbctl() {
    kubectl --context "${CONTEXT}" -n "${KB_NAMESPACE}" "$@"
}

# overall status — flipped to 1 if any check below fails.
status=0

print_header() {
    local title="$1"
    echo
    echo "=== ${title} ==="
}

# Deployments — every row MUST be Available.
check_deployments() {
    print_header "Deployments"
    local raw
    if ! raw=$(kbctl get deployments \
            -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.replicas}{"\t"}{.status.readyReplicas}{"\t"}{.status.availableReplicas}{"\n"}{end}' 2>/dev/null); then
        echo "kind-status: failed to list Deployments in namespace ${KB_NAMESPACE}" >&2
        status=1
        return
    fi
    if [[ -z "${raw}" ]]; then
        echo "(no Deployments in ${KB_NAMESPACE})"
        status=1
        return
    fi
    printf '%-20s %-8s %-8s %-12s %s\n' "NAME" "DESIRED" "READY" "AVAILABLE" "STATUS"
    while IFS=$'\t' read -r name desired ready available; do
        [[ -z "${name}" ]] && continue
        desired="${desired:-0}"
        ready="${ready:-0}"
        available="${available:-0}"
        local row_status="OK"
        if [[ "${available}" != "${desired}" || "${ready}" != "${desired}" ]]; then
            row_status="NOT_READY"
            status=1
        fi
        printf '%-20s %-8s %-8s %-12s %s\n' "${name}" "${desired}" "${ready}" "${available}" "${row_status}"
    done <<< "${raw}"
}

# StatefulSets — every row MUST satisfy readyReplicas == replicas.
check_statefulsets() {
    print_header "StatefulSets"
    local raw
    if ! raw=$(kbctl get statefulsets \
            -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.replicas}{"\t"}{.status.readyReplicas}{"\n"}{end}' 2>/dev/null); then
        echo "kind-status: failed to list StatefulSets in namespace ${KB_NAMESPACE}" >&2
        status=1
        return
    fi
    if [[ -z "${raw}" ]]; then
        echo "(no StatefulSets in ${KB_NAMESPACE})"
        return
    fi
    printf '%-20s %-8s %-8s %s\n' "NAME" "DESIRED" "READY" "STATUS"
    while IFS=$'\t' read -r name desired ready; do
        [[ -z "${name}" ]] && continue
        desired="${desired:-0}"
        ready="${ready:-0}"
        local row_status="OK"
        if [[ "${ready}" != "${desired}" ]]; then
            row_status="NOT_READY"
            status=1
        fi
        printf '%-20s %-8s %-8s %s\n' "${name}" "${desired}" "${ready}" "${row_status}"
    done <<< "${raw}"
}

# PVCs — every row MUST be Bound.
check_pvcs() {
    print_header "PersistentVolumeClaims"
    local raw
    if ! raw=$(kbctl get pvc \
            -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.phase}{"\t"}{.spec.volumeName}{"\n"}{end}' 2>/dev/null); then
        echo "kind-status: failed to list PVCs in namespace ${KB_NAMESPACE}" >&2
        status=1
        return
    fi
    if [[ -z "${raw}" ]]; then
        echo "(no PVCs in ${KB_NAMESPACE})"
        return
    fi
    printf '%-30s %-12s %s\n' "NAME" "PHASE" "VOLUME"
    while IFS=$'\t' read -r name phase volume; do
        [[ -z "${name}" ]] && continue
        if [[ "${phase}" != "Bound" ]]; then
            status=1
        fi
        printf '%-30s %-12s %s\n' "${name}" "${phase:-Unknown}" "${volume:-—}"
    done <<< "${raw}"
}

# Services — every row MUST have at least one Endpoint subset.
check_services() {
    print_header "Services"
    local raw
    if ! raw=$(kbctl get services \
            -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.type}{"\t"}{.spec.clusterIP}{"\n"}{end}' 2>/dev/null); then
        echo "kind-status: failed to list Services in namespace ${KB_NAMESPACE}" >&2
        status=1
        return
    fi
    if [[ -z "${raw}" ]]; then
        echo "(no Services in ${KB_NAMESPACE})"
        return
    fi
    printf '%-25s %-12s %-16s %-10s %s\n' "NAME" "TYPE" "CLUSTER-IP" "ENDPOINTS" "STATUS"
    while IFS=$'\t' read -r name svc_type cluster_ip; do
        [[ -z "${name}" ]] && continue
        local endpoints
        endpoints=$(kbctl get endpoints "${name}" \
            -o jsonpath='{.subsets}' 2>/dev/null || true)
        local count="0"
        if [[ -n "${endpoints}" && "${endpoints}" != "[]" && "${endpoints}" != "null" ]]; then
            count=$(kbctl get endpoints "${name}" \
                -o jsonpath='{.subsets[*].addresses[*].ip}' 2>/dev/null \
                | tr -s ' ' '\n' | grep -c . || true)
        fi
        local row_status="OK"
        if (( count < 1 )); then
            row_status="NO_ENDPOINTS"
            status=1
        fi
        printf '%-25s %-12s %-16s %-10s %s\n' "${name}" "${svc_type:-—}" "${cluster_ip:-—}" "${count}" "${row_status}"
    done <<< "${raw}"
}

main() {
    check_deployments
    check_statefulsets
    check_pvcs
    check_services
    if (( status != 0 )); then
        echo
        echo "kind-status: one or more rows are not in the expected ready state" >&2
        exit 1
    fi
    echo
    echo "kind-status: all Deployments / StatefulSets / PVCs / Services are healthy"
}

main "$@"
