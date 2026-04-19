#!/usr/bin/env bash
# Agentkeeper FR-105 overlay-scheme tripwire (advisory, non-gating).
#
# After Phase 17a (008-openbao-provider closure), the production OpenBao
# Kustomize overlay at `deploy/kustomize/secret-broker/overlays/openbao/`
# MUST address OpenBao over TLS (`https://openbao:8200`) so the mounted
# mTLS client cert / CA materials are actually exercised end-to-end
# (FR-105 enforcement).
#
# This script chains **two assertions** (both must pass; any hit fails
# the script). Scope is bound by tasks.md §Phase 17a T284 at HEAD
# `9002088` and CISO AGE-358 §3 criteria #1 + #5:
#
#   (a) Overlay-scheme sanity: `address: "http://openbao` MUST NOT
#       appear in `deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml`.
#   (b) Sibling sweep (CISO criterion #5): no plain-`http://` URL
#       whose host targets a credential backend (openbao, vault,
#       aws-kms, azure-kv, gcp-kms) anywhere under `deploy/kustomize/`.
#
# Exclusions (apply to BOTH assertions):
#   - `scripts/tests/lint-overlay-http-scheme_test.sh` — this file
#     intentionally names the old scheme for its detection logic;
#     the self-exclusion keeps Phase 17g Gate 9 / any future repo-wide
#     invocation from flagging the script itself.
#   - `deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml`
#     — a byproduct of `make kustomize-regenerate`; the source-of-truth
#     ConfigMap is the gated artefact.
#
# Assertion (b) pattern choice:
#   CISO AGE-358 §3 criterion #5 and AGE-341 / AGE-361 TO guidance
#   recommend the recipe
#       rg -n "http://" deploy/kustomize/ | rg -v "^\s*#" | rg "openbao|vault|aws-kms|azure-kv|gcp-kms"
#   The literal recipe produces filename-match false positives on this
#   tree because the overlay's files sit under `.../overlays/openbao/`,
#   so the trailing `rg` matches the filename path even when the URL on
#   the line targets a non-credential host (e.g. `http://session-manager`).
#   This script implements the recipe's binding INTENT — block any
#   plain-`http://` URL whose HOST targets a credential backend — by
#   anchoring the credential-backend keyword to the URL-host portion of
#   the match (`http://[host-chars]*<backend>`), preserving file + line
#   context on hit.
#
# Status:
#   - **Advisory only.** No CI gate currently depends on this script, and
#     no Makefile target invokes it as a required prerequisite. It exists
#     as a regression tripwire for future edits so that a future operator
#     flipping a credential-backend URL back to plain `http://` gets an
#     immediate, readable signal.
#
# Exit codes:
#   0 — both assertions pass.
#   1 — at least one assertion produced a hit.
#   2 — prerequisite tool missing (ripgrep) or expected input missing.
#
# Usage:
#   scripts/tests/lint-overlay-http-scheme_test.sh
#
# The script must be runnable from the repo root.

set -euo pipefail

STALE_SCHEME='address: "http://openbao'
TARGET='deploy/kustomize/secret-broker/overlays/openbao/configmap.yaml'
KUSTOMIZE_ROOT='deploy/kustomize/'
CREDENTIAL_BACKEND_URL_RE='http://[A-Za-z0-9._-]*(openbao|vault|aws-kms|azure-kv|gcp-kms)'

if ! command -v rg >/dev/null 2>&1; then
    echo ">> ERROR: ripgrep (rg) is required for lint-overlay-http-scheme_test.sh" >&2
    exit 2
fi

if [ ! -f "${TARGET}" ]; then
    echo ">> ERROR: expected overlay ConfigMap not found at ${TARGET}" >&2
    exit 2
fi

if [ ! -d "${KUSTOMIZE_ROOT}" ]; then
    echo ">> ERROR: expected kustomize tree not found at ${KUSTOMIZE_ROOT}" >&2
    exit 2
fi

fail=0

# ---- Assertion (a): overlay ConfigMap scheme flip ---------------------------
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
    echo "" >&2
    echo ">> FR-105 tripwire assertion (a): plain-'http://' overlay address detected above." >&2
    echo ">>   Expected scheme post-closure: https://openbao:8200" >&2
    echo ">>   See specs/008-openbao-provider/plan.md §Phase 17 Re-Plan (AGE-359)." >&2
    fail=1
fi

# ---- Assertion (b): sibling-sweep for plain-http:// credential-backend URLs -
# Match `http://<host-chars>*<backend>` so the backend keyword is anchored
# to the URL host, not the surrounding file path. Excludes match assertion
# (a) so the script and the generated golden manifest never self-trigger.
if rg \
    --line-number \
    --hidden \
    --glob '!scripts/tests/lint-overlay-http-scheme_test.sh' \
    --glob '!deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml' \
    --glob '!.git/**' \
    "${CREDENTIAL_BACKEND_URL_RE}" \
    "${KUSTOMIZE_ROOT}" ; then
    echo "" >&2
    echo ">> FR-105 tripwire assertion (b): plain-'http://' URL(s) targeting a credential backend under ${KUSTOMIZE_ROOT} (above)." >&2
    echo ">>   Credential backends covered: openbao, vault, aws-kms, azure-kv, gcp-kms." >&2
    echo ">>   CISO AGE-358 §3 criterion #5 blocks closure until zero hits." >&2
    fail=1
fi

if [ "${fail}" -ne 0 ]; then
    exit 1
fi

echo ">> FR-105 tripwire: assertion (a) PASS (overlay scheme); assertion (b) PASS (sibling sweep — zero credential-backend plain-http:// hits)."
exit 0
