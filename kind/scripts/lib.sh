#!/usr/bin/env bash
# kind/scripts/lib.sh — shared helpers for the make kind-* surface.
#
# Source this file from every kind/scripts/*.sh. Every helper is
# `set -euo pipefail`-safe (no unguarded reads of unset vars and no
# silent failures swallowed by `||`).
#
# Invariants:
#   * Helpers MUST NOT print to stdout unless they are themselves a
#     progress-line emitter (see make-target-contract.md global
#     "no silent block" rule). Diagnostics go to stderr.
#   * Every external command (kubectl, kind, docker) is wrapped here so
#     individual scripts stay short and consistent.

# Idempotent guard so multiple `source kind/scripts/lib.sh` calls
# (e.g., from nested sub-scripts) are no-ops.
if [[ -n "${__AGENTKEEPER_KIND_LIB_SH:-}" ]]; then
    return 0
fi
__AGENTKEEPER_KIND_LIB_SH=1

# Documented defaults — Make also pins these as `?=` so env / `make
# VAR=...` overrides take precedence. Defining them here lets a
# contributor invoke a script standalone without `make`.
: "${KIND_CLUSTER_NAME:=agentkeeper}"
: "${KB_NAMESPACE:=agentkeeper}"
: "${PROVIDER:=file}"
: "${KIND_TIMEOUT:=5m}"

# kubectl_wrap auto-injects the kind-context + namespace flags so call
# sites stay terse. Pass any kubectl args after the wrap call.
kubectl_wrap() {
    kubectl --context "kind-${KIND_CLUSTER_NAME}" -n "${KB_NAMESPACE}" "$@"
}

# ensure_namespace creates ${KB_NAMESPACE} if it does not already exist.
# Uses the dry-run-then-apply pattern so re-runs are clean
# (`kubectl create ns X` is non-idempotent — fails with AlreadyExists
# on the second call).
ensure_namespace() {
    kubectl --context "kind-${KIND_CLUSTER_NAME}" \
        create namespace "${KB_NAMESPACE}" \
        --dry-run=client -o yaml | \
        kubectl --context "kind-${KIND_CLUSTER_NAME}" apply -f - >/dev/null
}

# assert_provider implements the FR-080 / Decision 6 PROVIDER gate:
#   PROVIDER=file    -> silent return 0 (this feature's scope)
#   PROVIDER=openbao -> exit 1 with the AGE-7 / FR-082 follow-up
#                       diagnostic (printed to stderr)
#   anything else    -> exit 64 (EX_USAGE) with the accepted set
#
# Callers MUST invoke this before any cluster-mutating action so the
# orchestration short-circuits BEFORE creating cluster state.
assert_provider() {
    case "${PROVIDER}" in
        file)
            return 0
            ;;
        openbao)
            echo "make kind-up: PROVIDER=openbao is out of scope for this feature." >&2
            echo "              See AGE-7 / FR-082 for the in-cluster OpenBao bring-up" >&2
            echo "              follow-up issue." >&2
            exit 1
            ;;
        *)
            echo "kind: invalid PROVIDER='${PROVIDER}' (accepted: file, openbao)" >&2
            exit 64
            ;;
    esac
}

# parse_duration accepts a Go-style duration (e.g., 1m30s, 250ms) and
# emits the equivalent number of milliseconds on stdout. Used by the
# wait script to format ISO-8601-ish PT-prefixed durations
# (kind-wait: <name> Ready (PT3.2S)) without invoking Go.
#
# Implementation note: deliberately tiny — no exotic units, no
# fractional seconds. Returns 1 with a stderr diagnostic on parse
# failure so callers can surface a usage error.
parse_duration() {
    local input="$1"
    local total_ms=0
    local current=""
    local i=0
    local ch
    while (( i < ${#input} )); do
        ch="${input:$i:1}"
        case "${ch}" in
            [0-9]|.)
                current="${current}${ch}"
                ;;
            m)
                # disambiguate `m` (minute) from `ms` (millisecond)
                if (( i + 1 < ${#input} )) && [[ "${input:$((i+1)):1}" == "s" ]]; then
                    total_ms=$(awk -v t="${total_ms}" -v c="${current}" 'BEGIN{printf "%.0f", t + c}')
                    current=""
                    i=$((i+1))
                else
                    total_ms=$(awk -v t="${total_ms}" -v c="${current}" 'BEGIN{printf "%.0f", t + c*60*1000}')
                    current=""
                fi
                ;;
            s)
                total_ms=$(awk -v t="${total_ms}" -v c="${current}" 'BEGIN{printf "%.0f", t + c*1000}')
                current=""
                ;;
            h)
                total_ms=$(awk -v t="${total_ms}" -v c="${current}" 'BEGIN{printf "%.0f", t + c*3600*1000}')
                current=""
                ;;
            *)
                echo "kind: parse_duration: unsupported character '${ch}' in '${input}'" >&2
                return 1
                ;;
        esac
        i=$((i+1))
    done
    if [[ -n "${current}" ]]; then
        # bare number — treat as seconds (kubectl `--timeout=300` style)
        total_ms=$(awk -v t="${total_ms}" -v c="${current}" 'BEGIN{printf "%.0f", t + c*1000}')
    fi
    echo "${total_ms}"
}

# format_pt_duration converts a millisecond integer (as produced by
# parse_duration or by a delta of `date +%s%3N`) into the
# `PT<seconds>S` form used by kind-wait progress lines. One decimal
# place for human readability.
format_pt_duration() {
    local ms="$1"
    awk -v ms="${ms}" 'BEGIN{printf "PT%.1fS", ms/1000}'
}

# require_cmd verifies that a command is on $PATH; on failure it emits
# a one-line diagnostic and exits the documented preflight code (127).
# Used by preflight.sh and the bare scripts when invoked standalone.
require_cmd() {
    local name="$1"
    if ! command -v "${name}" >/dev/null 2>&1; then
        echo "kind: required tool '${name}' not on PATH" >&2
        exit 127
    fi
}
