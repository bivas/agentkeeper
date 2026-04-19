#!/usr/bin/env bash
# Agentkeeper FR-103 overlay-path tripwire (advisory, non-gating).
#
# After Phase 16a (008-openbao-provider closure), the OpenBao Kustomize
# overlay lives at `deploy/kustomize/secret-broker/overlays/openbao/`
# (renamed from `deploy/kustomize/secret-broker/openbao/` via `git mv`).
# This script scans the working tree for any stale reference to the
# pre-closure path and fails loudly if one resurfaces.
#
# Scope (plan §FR-103 Decision + tasks.md Phase 16a T211):
#   - Scans the entire repo for the literal pre-closure path
#     `deploy/kustomize/secret-broker/openbao/`.
#   - Excludes `specs/008-openbao-provider/**` — historical design artefacts
#     under that directory reference the old path for narrative continuity
#     (the plan is FROZEN and is the source of truth for FR-103 itself).
#   - Excludes `scripts/tests/lint-overlay-path_test.sh` — this file
#     intentionally names the old path for its detection logic.
#
# Status:
#   - **Advisory only.** No CI gate currently depends on this script, and
#     no Makefile target invokes it as a required prerequisite. It exists
#     as a regression tripwire for future renames so that a future operator
#     moving the overlay again gets an immediate, readable signal.
#
# Exit codes:
#   0 — no stale references detected (expected post-closure).
#   1 — at least one stale reference found outside the excluded paths.
#   2 — prerequisite tool missing (ripgrep).
#
# Usage:
#   scripts/tests/lint-overlay-path_test.sh
#
# The script must be runnable from the repo root.

set -euo pipefail

STALE_PATH='deploy/kustomize/secret-broker/openbao/'

if ! command -v rg >/dev/null 2>&1; then
    echo ">> ERROR: ripgrep (rg) is required for lint-overlay-path_test.sh" >&2
    exit 2
fi

# --fixed-strings so the trailing slash is matched literally and we do not
# accidentally flag `deploy/kustomize/secret-broker/overlays/openbao/` (the
# new, canonical path), which is a superstring of the stale prefix only when
# interpreted as a regex with unanchored matching — the fixed-string match
# requires the literal `.../secret-broker/openbao/` sequence with no
# `overlays/` segment in between.
if rg \
    --fixed-strings \
    --hidden \
    --glob '!specs/008-openbao-provider/**' \
    --glob '!scripts/tests/lint-overlay-path_test.sh' \
    --glob '!.git/**' \
    "${STALE_PATH}" \
    . ; then
    echo ""
    echo ">> FR-103 tripwire: stale overlay path reference(s) detected above." >&2
    echo ">> Expected path post-closure: deploy/kustomize/secret-broker/overlays/openbao/" >&2
    echo ">> See specs/008-openbao-provider/plan.md §FR-103 Decision." >&2
    exit 1
fi

echo ">> FR-103 tripwire: no stale overlay path references found."
exit 0
