#!/usr/bin/env bash
# kind/scripts/e2e/lib.sh — shared helpers for the e2e-* orchestration surface
# (030-e2e-aggregation-overlay). Distinct from kind/scripts/lib.sh: the frozen
# 010-kind-up-dev assert_provider gate intentionally rejects openbao; this gate
# accepts both file and openbao for make e2e-up.

# assert_e2e_provider validates PROVIDER before any e2e cluster mutation:
#   PROVIDER=file    -> silent return 0
#   PROVIDER=openbao -> silent return 0
#   anything else    -> exit 64 (EX_USAGE) with the accepted set
#
# MUST NOT call assert_provider from kind/scripts/lib.sh.
assert_e2e_provider() {
    case "${PROVIDER}" in
        file|openbao)
            return 0
            ;;
        *)
            echo "e2e: invalid PROVIDER='${PROVIDER}' (accepted: file, openbao)" >&2
            exit 64
            ;;
    esac
}
