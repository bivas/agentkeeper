#!/usr/bin/env bash
# kind/scripts/port-forward-stop.sh — companion stop script for
# port-forward-bg.sh.  Reads PIDs from .cache/kind/port-forward/pids,
# terminates every child, and removes the bookkeeping directory.
#
# Contract (make-targets-delta.md §kind-port-forward-stop):
#   * If .cache/kind/port-forward/pids does not exist, prints a no-op
#     message and exits 0.
#   * For each recorded PID: send SIGTERM; after 300 ms send SIGKILL if
#     still alive; never error on dead or already-gone PIDs (FR-022).
#   * Removes .cache/kind/port-forward/ entirely.
#   * Always exits 0.
set -euo pipefail

# shellcheck source=lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

CACHE_DIR=".cache/kind/port-forward/${KIND_CLUSTER_NAME}"
PIDS_FILE="${CACHE_DIR}/pids"

main() {
    if [[ ! -f "${PIDS_FILE}" ]]; then
        echo "kind-port-forward-stop: no background forwards running, no-op"
        exit 0
    fi

    # Read PIDs (one per line) — ignore blank lines.
    local pids=()
    while IFS= read -r line; do
        [[ -z "${line}" ]] && continue
        pids+=("${line}")
    done < "${PIDS_FILE}"

    if [[ ${#pids[@]} -eq 0 ]]; then
        echo "kind-port-forward-stop: no PIDs recorded, no-op"
        rm -rf "${CACHE_DIR}"
        exit 0
    fi

    local pids_list
    pids_list="$(IFS=','; echo "${pids[*]}")"
    echo "kind-port-forward-stop: ▶ terminating PIDs ${pids_list}"

    # SIGTERM all PIDs.
    local pid
    for pid in "${pids[@]}"; do
        kill -TERM "${pid}" 2>/dev/null || true
    done

    # Give them 300 ms to exit, then SIGKILL survivors.
    sleep 0.3
    for pid in "${pids[@]}"; do
        if kill -0 "${pid}" 2>/dev/null; then
            kill -KILL "${pid}" 2>/dev/null || true
        fi
    done

    # Remove bookkeeping directory regardless of kill outcomes.
    rm -rf "${CACHE_DIR}"

    echo "kind-port-forward-stop: ✓ all forwards stopped, .cache/kind/port-forward/ removed"
}

main "$@"
