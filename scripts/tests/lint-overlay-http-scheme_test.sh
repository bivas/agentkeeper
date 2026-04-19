#!/usr/bin/env bash
# Agentkeeper FR-105 overlay-scheme tripwire (advisory, non-gating).
#
# After Phase 17a (008-openbao-provider closure), the production OpenBao
# Kustomize overlay at `deploy/kustomize/secret-broker/overlays/openbao/`
# MUST address OpenBao over TLS (`https://openbao:8200`) so the mounted
# mTLS client cert / CA materials are actually exercised end-to-end
# (FR-105 enforcement). This script scans the overlay ConfigMap for the
# pre-closure plain-`http://` scheme and fails loudly if one resurfaces.
#
# Scope (plan §Phase 17 Re-Plan (AGE-359) — Phase 17a + tasks.md T284):
#   - Scans `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`
#     for the literal pattern `address: "http://openbao`.
#   - The generated `overlay-rendered.golden.yaml` in the same directory
#     is a byproduct of `make kustomize-regenerate` and is intentionally
#     excluded — the source-of-truth ConfigMap is the gated artefact.
#   - Excludes `scripts/tests/lint-overlay-http-scheme_test.sh` — this
#     file intentionally names the old scheme for its detection logic;
#     the self-exclusion keeps Phase 17g Gate 9 / any future repo-wide
#     invocation from flagging the script itself.
#
# Status:
#   - **Advisory only.** No CI gate currently depends on this script, and
#     no Makefile target invokes it as a required prerequisite. It exists
#     as a regression tripwire for future edits so that a future operator
#     flipping the scheme back to plain `http://` gets an immediate,
#     readable signal.
#
# Exit codes:
#   0 — no plain-`http://` scheme detected on the overlay address.
#   1 — at least one plain-`http://` scheme reference found.
#   2 — prerequisite tool missing (ripgrep).
#
# Usage:
#   scripts/tests/lint-overlay-http-scheme_test.sh
#
# The script must be runnable from the repo root.

set -euo pipefail

STALE_SCHEME='address: "http://openbao'
TARGET='deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml'

if ! command -v rg >/dev/null 2>&1; then
    echo ">> ERROR: ripgrep (rg) is required for lint-overlay-http-scheme_test.sh" >&2
    exit 2
fi

if [ ! -f "${TARGET}" ]; then
    echo ">> ERROR: expected overlay ConfigMap not found at ${TARGET}" >&2
    exit 2
fi

# --fixed-strings so the literal `address: "http://openbao` sequence is
# matched byte-for-byte; --glob excludes keep Phase 17g Gate 9 (which may
# invoke this script repo-wide) from flagging either this script itself
# or the generated golden manifest.
if rg \
    --fixed-strings \
    --hidden \
    --glob '!scripts/tests/lint-overlay-http-scheme_test.sh' \
    --glob '!deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml' \
    --glob '!.git/**' \
    "${STALE_SCHEME}" \
    "${TARGET}" ; then
    echo ""
    echo ">> FR-105 tripwire: plain-'http://' overlay address detected above." >&2
    echo ">> Expected scheme post-closure: https://openbao:8200" >&2
    echo ">> See specs/008-openbao-provider/plan.md §Phase 17 Re-Plan (AGE-359)." >&2
    exit 1
fi

echo ">> FR-105 tripwire: no plain-'http://' overlay address references found."
exit 0
