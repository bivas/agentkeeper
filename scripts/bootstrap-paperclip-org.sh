#!/usr/bin/env bash
# bootstrap-paperclip-org.sh
#
# Apply docs/organization/** into a Paperclip instance.
#
# Reads:
#   docs/organization/COMPANY.md                                 (company name + description)
#   docs/organization/logo/agentkeeper.png                       (company logo)
#   docs/organization/projects/secret-manager-platform/PROJECT.md (project + goal + workspace)
#   docs/organization/agents/<slug>/AGENTS.md                    (agent hire payloads)
#
# Performs (idempotent — re-runs are no-ops where possible):
#   1. Discover the company (by name) or create it. Force budget = unlimited.
#   2. Upload logo and patch branding.
#   3. Create company goal and PRD label if missing.
#   4. Create the project (with workspace cwd) if missing.
#   5. Hire every agent in topological order (CEO root first), preserving the
#      heartbeat / model / budget settings declared in each manifest.
#   6. Set the `instructionsFilePath` on every agent to the manifest path.
#   7. Best-effort: install referenced Paperclip skills (paperclip-*) from a
#      local Paperclip checkout if PAPERCLIP_REPO_PATH is set or the default
#      sibling path exists.
#   8. Verify and print a final summary.
#
# Required env (only when not local_trusted):
#   PAPERCLIP_API_KEY    bearer token (omit for local_trusted instances)
#
# Optional env:
#   PAPERCLIP_API_URL       default: http://127.0.0.1:3100
#   WORKSPACE_PATH          default: repo root containing this script
#   PAPERCLIP_RUN_ID        audit trail header (passed through if set)
#   PAPERCLIP_REPO_PATH     path to a local Paperclip repo for skill imports
#                           (default: ../paperclip relative to repo root)
#   INSTALL_CURSOR_SKILLS   register Cursor-local skills referenced by manifests
#                           as company-local skills so per-agent skill sync can
#                           resolve them. Default: 1 (on). Set to 0 to disable.
#                           Lookup order per slug: ~/.cursor/skills/<slug>/SKILL.md,
#                           ~/.agents/skills/<slug>/SKILL.md,
#                           <repo>/.agents/skills/<slug>/SKILL.md.
#   DRY_RUN=1               preview only; no API writes
#
# Exit codes:
#   0 = success
#   1 = error (network, validation, or non-2xx response)

set -Eeuo pipefail

# -------------- locate repo root --------------
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" &>/dev/null && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/.." &>/dev/null && pwd)"
ORG_DIR="$REPO_ROOT/docs/organization"

# -------------- defaults --------------
PAPERCLIP_API_URL="${PAPERCLIP_API_URL:-http://127.0.0.1:3100}"
PAPERCLIP_API_KEY="${PAPERCLIP_API_KEY:-}"
WORKSPACE_PATH="${WORKSPACE_PATH:-$REPO_ROOT}"
PAPERCLIP_REPO_PATH="${PAPERCLIP_REPO_PATH:-$REPO_ROOT/../paperclip}"
DRY_RUN="${DRY_RUN:-0}"

UNLIMITED_BUDGET=9999999

# -------------- pretty logging --------------
if [[ -t 1 ]]; then
    C_RESET=$'\033[0m'; C_RED=$'\033[31m'; C_GREEN=$'\033[32m'; C_YELLOW=$'\033[33m'; C_BLUE=$'\033[34m'; C_DIM=$'\033[2m'
else
    C_RESET=""; C_RED=""; C_GREEN=""; C_YELLOW=""; C_BLUE=""; C_DIM=""
fi
log()    { printf '%s\n' "$*" >&2; }
info()   { printf '%s%s%s\n' "$C_BLUE" "$*" "$C_RESET" >&2; }
ok()     { printf '%s✓ %s%s\n' "$C_GREEN" "$*" "$C_RESET" >&2; }
warn()   { printf '%s! %s%s\n' "$C_YELLOW" "$*" "$C_RESET" >&2; }
fail()   { printf '%s✗ %s%s\n' "$C_RED" "$*" "$C_RESET" >&2; exit 1; }
section(){ printf '\n%s── %s ─────────────────────────%s\n' "$C_BLUE" "$*" "$C_RESET" >&2; }

# -------------- preflight --------------
need_cmd() { command -v "$1" >/dev/null 2>&1 || fail "Required command missing: $1"; }
need_cmd curl
need_cmd jq
need_cmd python3
python3 -c 'import yaml' 2>/dev/null || fail "PyYAML not installed (pip install --user pyyaml)"

[[ -d "$ORG_DIR" ]] || fail "docs/organization not found at $ORG_DIR"
[[ -f "$ORG_DIR/COMPANY.md" ]] || fail "Missing $ORG_DIR/COMPANY.md"

LOGO_PATH="$ORG_DIR/logo/agentkeeper.png"
[[ -f "$LOGO_PATH" ]] || warn "Logo not found at $LOGO_PATH — branding step will be skipped"

# -------------- HTTP helpers --------------
auth_header() {
    [[ -n "$PAPERCLIP_API_KEY" ]] && printf -- '-HAuthorization: Bearer %s' "$PAPERCLIP_API_KEY"
}
run_id_header() {
    [[ -n "${PAPERCLIP_RUN_ID:-}" ]] && printf -- '-HX-Paperclip-Run-Id: %s' "$PAPERCLIP_RUN_ID"
}

# Side-channel for HTTP status codes (so $(api ...) subshells can communicate
# the status to the parent shell). Each `api` call overwrites this file.
HTTP_CODE_FILE="$(mktemp -t paperclip-bootstrap-http.XXXXXX)"
trap 'rm -f "$HTTP_CODE_FILE"' EXIT

# api METHOD PATH [JSON_BODY]
# Echos the response body to stdout. Writes the HTTP status code to
# $HTTP_CODE_FILE, which `api_check_2xx` reads.
api() {
    local method="$1" path="$2" body="${3:-}"
    local url="${PAPERCLIP_API_URL}${path}"
    local tmp; tmp="$(mktemp)"
    local args=(-sS -X "$method" "$url" -o "$tmp" -w '%{http_code}')
    [[ -n "$PAPERCLIP_API_KEY" ]] && args+=(-H "Authorization: Bearer $PAPERCLIP_API_KEY")
    [[ -n "${PAPERCLIP_RUN_ID:-}" ]] && args+=(-H "X-Paperclip-Run-Id: $PAPERCLIP_RUN_ID")
    if [[ -n "$body" ]]; then
        args+=(-H 'Content-Type: application/json' --data-binary "$body")
    fi
    local code
    code="$(curl "${args[@]}" 2>/dev/null || echo "000")"
    printf '%s' "$code" > "$HTTP_CODE_FILE"
    cat "$tmp"
    rm -f "$tmp"
}

http_code() {
    [[ -s "$HTTP_CODE_FILE" ]] && cat "$HTTP_CODE_FILE" || echo "000"
}

api_check_2xx() {
    local c; c="$(http_code)"
    [[ "$c" =~ ^2 ]] || return 1
}

# -------------- health probe --------------
section "Connectivity"
HEALTH="$(api GET /api/health)"
if ! api_check_2xx; then
    fail "Cannot reach Paperclip at $PAPERCLIP_API_URL (HTTP $(http_code)). Is it running?"
fi
DEPLOYMENT_MODE="$(echo "$HEALTH" | jq -r '.deploymentMode // "unknown"')"
ok "Paperclip up at $PAPERCLIP_API_URL (deployment=$DEPLOYMENT_MODE)"
if [[ "$DEPLOYMENT_MODE" != "local_trusted" && -z "$PAPERCLIP_API_KEY" ]]; then
    fail "PAPERCLIP_API_KEY is required for non-local_trusted deployments"
fi

# -------------- parse manifests --------------
section "Parsing manifests"
parse_all() {
    python3 <<PY
import os, json, re, sys
import yaml
ORG="$ORG_DIR"
out={}

# COMPANY.md
with open(os.path.join(ORG,"COMPANY.md")) as f:
    text=f.read()
m=re.match(r"^---\s*\n(.*?)\n---\s*\n", text, re.DOTALL)
fm=yaml.safe_load(m.group(1)) or {}
out["company"]={"slug":fm.get("slug"),"name":fm.get("name"),"description":fm.get("description"),"version":fm.get("version"),"tags":fm.get("tags") or []}

# PROJECT.md (single project assumed)
proj=None
proj_dir=os.path.join(ORG,"projects")
if os.path.isdir(proj_dir):
    for sub in sorted(os.listdir(proj_dir)):
        pmd=os.path.join(proj_dir,sub,"PROJECT.md")
        if os.path.isfile(pmd):
            with open(pmd) as f: t=f.read()
            mm=re.match(r"^---\s*\n(.*?)\n---\s*\n", t, re.DOTALL)
            if mm:
                pf=yaml.safe_load(mm.group(1)) or {}
                ws=((pf.get("metadata") or {}).get("paperclip") or {}).get("workspace") or {}
                goal=((pf.get("metadata") or {}).get("paperclip") or {}).get("goal") or {}
                proj={
                    "slug":pf.get("slug"),
                    "name":pf.get("name"),
                    "description":pf.get("description"),
                    "status":pf.get("status","active"),
                    "workspace":{
                        "name":ws.get("name") or pf.get("slug"),
                        "repoUrl":ws.get("repoUrl"),
                        "repoRef":ws.get("repoRef","main"),
                        "isPrimary":bool(ws.get("isPrimary",True)),
                    },
                    "goal":{
                        "title":goal.get("title") or pf.get("name"),
                        "description":goal.get("description") or pf.get("description"),
                        "level":goal.get("level","company"),
                        "status":goal.get("status","active"),
                    },
                }
                break
out["project"]=proj

# Agents
agents=[]
adir=os.path.join(ORG,"agents")
for sub in sorted(os.listdir(adir)):
    md=os.path.join(adir,sub,"AGENTS.md")
    if not os.path.isfile(md): continue
    with open(md) as f: t=f.read()
    mm=re.match(r"^---\s*\n(.*?)\n---\s*\n", t, re.DOTALL)
    if not mm: continue
    fm=yaml.safe_load(mm.group(1)) or {}
    if fm.get("kind")!="agent" or not fm.get("slug"): continue
    pc=((fm.get("metadata") or {}).get("paperclip") or {})
    if not pc:
        sys.stderr.write(f"ERROR: {md} — metadata.paperclip is empty/null. The frontmatter YAML is likely indented incorrectly (fields hoisted to the document root instead of nested under metadata.paperclip).\n")
        sys.exit(2)
    ac=pc.get("adapterConfig") or {}
    rt=pc.get("runtimeConfig") or {}
    hb=rt.get("heartbeat") or {}
    cap=pc.get("capabilities") or ""
    if not ac.get("model"):
        sys.stderr.write(f"ERROR: {md} — metadata.paperclip.adapterConfig.model is missing.\n")
        sys.exit(2)
    if not hb:
        sys.stderr.write(f"ERROR: {md} — metadata.paperclip.runtimeConfig.heartbeat is missing.\n")
        sys.exit(2)
    if isinstance(cap,str): cap=" ".join(cap.split())
    rt_to=fm.get("reportsTo")
    parent_slug=None
    if rt_to:
        m2=re.match(r"agents/([^/]+)/AGENTS\.md", rt_to)
        if m2: parent_slug=m2.group(1)
    # Optional per-agent session-rotation policy. Manifest may use either
    # 'sessionCompaction' (canonical) or 'sessionRotation' (alias) under
    # metadata.paperclip.runtimeConfig.heartbeat. Recognised keys:
    # enabled (bool), maxSessionRuns (int), maxRawInputTokens (int),
    # maxSessionAgeHours (int). Setting maxSessionRuns: 1 forces a fresh
    # session per invocation (use only when model freshness > token cost).
    sc_raw = hb.get("sessionCompaction") or hb.get("sessionRotation")
    session_compaction = None
    if isinstance(sc_raw, dict):
        session_compaction = {}
        if "enabled" in sc_raw:           session_compaction["enabled"]           = bool(sc_raw["enabled"])
        if "maxSessionRuns" in sc_raw:    session_compaction["maxSessionRuns"]    = int(sc_raw["maxSessionRuns"])
        if "maxRawInputTokens" in sc_raw: session_compaction["maxRawInputTokens"] = int(sc_raw["maxRawInputTokens"])
        if "maxSessionAgeHours" in sc_raw: session_compaction["maxSessionAgeHours"] = int(sc_raw["maxSessionAgeHours"])
    heartbeat_payload = {
        "enabled":bool(hb.get("enabled",False)),
        "intervalSec":int(hb.get("intervalSec",3600)),
        "wakeOnDemand":bool(hb.get("wakeOnDemand",True)),
    }
    if session_compaction is not None:
        heartbeat_payload["sessionCompaction"] = session_compaction
    agents.append({
        "slug":fm["slug"],
        "name":fm["name"],
        "title":fm.get("title"),
        "role":fm.get("role","general"),
        "icon":fm.get("icon"),
        "parentSlug":parent_slug,
        "capabilities":cap,
        "skills":fm.get("skills") or [],
        "manifestPath":f"docs/organization/agents/{sub}/AGENTS.md",
        "adapterType":pc.get("adapterType","cursor"),
        "model":ac.get("model"),
        "heartbeat":heartbeat_payload,
        "budgetMonthlyCents":int(pc.get("budgetMonthlyCents",0) or 0),
    })
out["agents"]=agents
print(json.dumps(out))
PY
}
PARSED="$(parse_all)" || fail "Failed to parse manifests"

COMPANY_NAME="$(echo "$PARSED" | jq -r '.company.name')"
COMPANY_DESC="$(echo "$PARSED" | jq -r '.company.description // ""')"
PROJECT_NAME="$(echo "$PARSED" | jq -r '.project.name // ""')"
PROJECT_REPO_URL="$(echo "$PARSED" | jq -r '.project.workspace.repoUrl // ""')"
AGENT_COUNT="$(echo "$PARSED" | jq -r '.agents | length')"
ok "Parsed: company=$COMPANY_NAME, project=$PROJECT_NAME, agents=$AGENT_COUNT, workspace=$WORKSPACE_PATH"

[[ "$DRY_RUN" == "1" ]] && { warn "DRY_RUN=1 — exiting before any writes"; echo "$PARSED" | jq .; exit 0; }

# -------------- find or create company --------------
section "Company"
COMPANIES_JSON="$(api GET /api/companies)"
api_check_2xx || fail "GET /api/companies failed (HTTP $(http_code)): $COMPANIES_JSON"

COMPANY_ID="$(echo "$COMPANIES_JSON" | jq -r --arg name "$COMPANY_NAME" '.[] | select(.name==$name) | .id' | head -n1)"

if [[ -z "$COMPANY_ID" ]]; then
    info "Creating company '$COMPANY_NAME'..."
    PAYLOAD="$(jq -nc --arg name "$COMPANY_NAME" --arg desc "$COMPANY_DESC" --argjson budget $UNLIMITED_BUDGET '{name:$name, description:$desc, budgetMonthlyCents:$budget}')"
    RESP="$(api POST /api/companies "$PAYLOAD")"
    api_check_2xx || fail "Create company failed (HTTP $(http_code)): $RESP"
    COMPANY_ID="$(echo "$RESP" | jq -r .id)"
    ok "Created company $COMPANY_NAME ($COMPANY_ID)"
else
    ok "Company $COMPANY_NAME already exists ($COMPANY_ID)"
fi

# Always force unlimited budget on existing companies
CURR_BUDGET="$(api GET "/api/companies/$COMPANY_ID" | jq -r '.budgetMonthlyCents // 0')"
if [[ "$CURR_BUDGET" != "$UNLIMITED_BUDGET" ]]; then
    info "Setting company budget to unlimited ($UNLIMITED_BUDGET)..."
    api PATCH "/api/companies/$COMPANY_ID" "$(jq -nc --argjson b $UNLIMITED_BUDGET '{budgetMonthlyCents:$b}')" >/dev/null
    api_check_2xx || fail "Budget patch failed (HTTP $(http_code))"
    ok "Budget = $UNLIMITED_BUDGET"
else
    ok "Budget already unlimited"
fi

# -------------- logo + branding --------------
if [[ -f "$LOGO_PATH" ]]; then
    section "Logo & branding"
    CURRENT_LOGO="$(api GET "/api/companies/$COMPANY_ID" | jq -r '.logoAssetId // empty')"
    if [[ -n "$CURRENT_LOGO" ]]; then
        ok "Logo already set (assetId=$CURRENT_LOGO) — skipping upload"
    else
        info "Uploading $LOGO_PATH..."
        UP_TMP="$(mktemp)"
        UP_CODE="$(curl -sS -o "$UP_TMP" -w '%{http_code}' \
            -X POST "$PAPERCLIP_API_URL/api/companies/$COMPANY_ID/logo" \
            ${PAPERCLIP_API_KEY:+-H "Authorization: Bearer $PAPERCLIP_API_KEY"} \
            ${PAPERCLIP_RUN_ID:+-H "X-Paperclip-Run-Id: $PAPERCLIP_RUN_ID"} \
            -F "file=@${LOGO_PATH};type=image/png" 2>/dev/null || echo "000")"
        UP_RESP="$(cat "$UP_TMP")"; rm -f "$UP_TMP"
        if [[ ! "$UP_CODE" =~ ^2 ]]; then
            fail "Logo upload failed (HTTP $UP_CODE): $UP_RESP"
        fi
        LOGO_ASSET_ID="$(echo "$UP_RESP" | jq -r .assetId)"
        ok "Uploaded logo asset $LOGO_ASSET_ID"

        info "Patching company branding..."
        api PATCH "/api/companies/$COMPANY_ID/branding" \
            "$(jq -nc --arg id "$LOGO_ASSET_ID" '{logoAssetId:$id}')" >/dev/null
        api_check_2xx || fail "Branding patch failed (HTTP $(http_code))"
        ok "Branding linked"
    fi
fi

# -------------- goal --------------
section "Goal"
GOAL_TITLE="$(echo "$PARSED" | jq -r '.project.goal.title // empty')"
GOAL_ID=""
if [[ -n "$GOAL_TITLE" ]]; then
    GOAL_LIST="$(api GET "/api/companies/$COMPANY_ID/goals")"
    GOAL_ID="$(echo "$GOAL_LIST" | jq -r --arg t "$GOAL_TITLE" '.[]? | select(.title==$t) | .id' | head -n1)"
    if [[ -z "$GOAL_ID" ]]; then
        info "Creating company goal '$GOAL_TITLE'..."
        GOAL_PAYLOAD="$(echo "$PARSED" | jq -c '{title:.project.goal.title, description:.project.goal.description, level:.project.goal.level, status:.project.goal.status}')"
        RESP="$(api POST "/api/companies/$COMPANY_ID/goals" "$GOAL_PAYLOAD")"
        api_check_2xx || fail "Goal create failed (HTTP $(http_code)): $RESP"
        GOAL_ID="$(echo "$RESP" | jq -r .id)"
        ok "Goal created ($GOAL_ID)"
    else
        ok "Goal already exists ($GOAL_ID)"
    fi
fi

# -------------- PRD label --------------
section "PRD label"
LABELS="$(api GET "/api/companies/$COMPANY_ID/labels")"
PRD_ID="$(echo "$LABELS" | jq -r '.[]? | select(.name=="PRD") | .id' | head -n1)"
if [[ -z "$PRD_ID" ]]; then
    info "Creating PRD label..."
    RESP="$(api POST "/api/companies/$COMPANY_ID/labels" '{"name":"PRD","color":"#7C3AED"}')"
    api_check_2xx || fail "Label create failed (HTTP $(http_code)): $RESP"
    ok "PRD label created"
else
    ok "PRD label already exists"
fi

# -------------- project --------------
section "Project"
PROJECT_ID=""
if [[ -n "$PROJECT_NAME" ]]; then
    PROJECTS="$(api GET "/api/companies/$COMPANY_ID/projects")"
    PROJECT_ID="$(echo "$PROJECTS" | jq -r --arg n "$PROJECT_NAME" '.[]? | select(.name==$n) | .id' | head -n1)"
    if [[ -z "$PROJECT_ID" ]]; then
        info "Creating project '$PROJECT_NAME'..."
        PRJ_PAYLOAD="$(echo "$PARSED" | jq -c \
            --arg cwd "$WORKSPACE_PATH" \
            --arg goalId "$GOAL_ID" \
            '{
                name:.project.name,
                description:.project.description,
                status:.project.status,
                goalIds: ( [$goalId] | map(select(. != "")) ),
                workspace:{
                    name:.project.workspace.name,
                    cwd:$cwd,
                    repoUrl:.project.workspace.repoUrl,
                    repoRef:.project.workspace.repoRef,
                    isPrimary:.project.workspace.isPrimary
                }
            }')"
        RESP="$(api POST "/api/companies/$COMPANY_ID/projects" "$PRJ_PAYLOAD")"
        api_check_2xx || fail "Project create failed (HTTP $(http_code)): $RESP"
        PROJECT_ID="$(echo "$RESP" | jq -r .id)"
        ok "Project created ($PROJECT_ID)"
    else
        ok "Project '$PROJECT_NAME' already exists ($PROJECT_ID)"
    fi
fi

# -------------- best-effort skill install (BEFORE agents — so we can
#                  resolve manifest skill references during per-agent sync) --------------
section "Company skills"

# 9a. Install the bundled `paperclip` skill from a local Paperclip checkout if
#     present. This skill is the cornerstone of every agent and ships with the
#     Paperclip repo; we import it directly from the package source.
PAPERCLIP_SKILL_DIR="$PAPERCLIP_REPO_PATH/skills/paperclip"
if [[ -d "$PAPERCLIP_SKILL_DIR" ]]; then
    EXISTING_SKILLS="$(api GET "/api/companies/$COMPANY_ID/skills")"
    if echo "$EXISTING_SKILLS" | jq -e '.[]? | select(.slug=="paperclip")' >/dev/null 2>&1; then
        ok "Skill 'paperclip' already installed"
    else
        info "Importing 'paperclip' skill from $PAPERCLIP_SKILL_DIR..."
        IMPORT_PAYLOAD="$(jq -nc --arg src "$PAPERCLIP_SKILL_DIR" '{source:$src}')"
        RESP="$(api POST "/api/companies/$COMPANY_ID/skills/import" "$IMPORT_PAYLOAD")"
        if api_check_2xx; then
            COUNT="$(echo "$RESP" | jq -r '.imported | length // 0')"
            ok "Imported $COUNT skill(s) from paperclip repo"
        else
            warn "paperclip skill import failed (HTTP $(http_code)): $RESP"
        fi
    fi
else
    warn "Paperclip repo not found at $PAPERCLIP_REPO_PATH — paperclip skill not installed"
fi

# 9b. Register Cursor-local skills (~/.cursor/skills/<slug>) as company
#     skills so they resolve in per-agent skill sync. ON by default —
#     set INSTALL_CURSOR_SKILLS=0 to disable. We collect every skill
#     referenced by any manifest, dedupe, and create company-local skills
#     for any that aren't already installed and have a SKILL.md on disk.
if [[ "${INSTALL_CURSOR_SKILLS:-1}" == "1" ]]; then
    info "Registering Cursor-local skills referenced by manifests..."
    REFERENCED_SKILLS="$(echo "$PARSED" | jq -r '[.agents[].skills[]?] | unique | .[]')"
    EXISTING_SKILLS="$(api GET "/api/companies/$COMPANY_ID/skills")"
    while IFS= read -r SK; do
        [[ -z "$SK" ]] && continue
        if echo "$EXISTING_SKILLS" | jq -e --arg s "$SK" '.[]? | select(.slug==$s)' >/dev/null 2>&1; then
            continue
        fi
        SK_FILE=""
        for CAND in "$HOME/.cursor/skills/$SK/SKILL.md" "$HOME/.agents/skills/$SK/SKILL.md" "$REPO_ROOT/.agents/skills/$SK/SKILL.md"; do
            [[ -f "$CAND" ]] && { SK_FILE="$CAND"; break; }
        done
        if [[ -z "$SK_FILE" ]]; then
            warn "  skill '$SK' referenced but no local SKILL.md found — agent skill sync will skip it"
            continue
        fi
        # Extract the description from frontmatter for the API body.
        SK_DESC="$(python3 -c "
import sys, re, yaml
text=open('$SK_FILE').read()
m=re.match(r'^---\\s*\\n(.*?)\\n---\\s*\\n', text, re.DOTALL)
if not m: sys.exit(0)
fm=yaml.safe_load(m.group(1)) or {}
d=fm.get('description') or ''
print(' '.join(str(d).split()))
")"
        SK_BODY="$(awk 'BEGIN{c=0} /^---$/{c++; if(c==2){f=1; next}} f' "$SK_FILE")"
        SK_PAYLOAD="$(jq -nc --arg name "$SK" --arg slug "$SK" --arg desc "$SK_DESC" --arg md "$SK_BODY" \
            '{name:$name, slug:$slug, description:$desc, markdown:$md}')"
        RESP="$(api POST "/api/companies/$COMPANY_ID/skills" "$SK_PAYLOAD")"
        if api_check_2xx; then
            ok "  registered skill '$SK' (from $SK_FILE)"
        else
            warn "  skill '$SK' registration failed (HTTP $(http_code)): $RESP"
        fi
    done <<< "$REFERENCED_SKILLS"
fi

# Build slug → installed boolean map for skill-sync resolution.
INSTALLED_SKILLS_JSON="$(api GET "/api/companies/$COMPANY_ID/skills")"
api_check_2xx || INSTALLED_SKILLS_JSON='[]'

# -------------- upsert agents (Pass 1: create or PATCH; no reportsTo) --------------
section "Agents — Pass 1 (create/update)"

# Cache live agents (slug→id via name normalization).
refresh_agents_cache() {
    LIVE_AGENTS="$(api GET "/api/companies/$COMPANY_ID/agents")"
    api_check_2xx || fail "List agents failed (HTTP $(http_code))"
}
refresh_agents_cache

# Resolve a manifest slug to a live agent id by:
#   1) exact urlKey match (Paperclip auto-derives urlKey from name)
#   2) lower-cased name match
slug_to_id() {
    local slug="$1"
    echo "$LIVE_AGENTS" | jq -r --arg s "$slug" '
        ([.[]? | select((.urlKey // "")==$s)] | first | .id // empty) //
        ([.[]? | select(((.name // "") | ascii_downcase | gsub("[^a-z0-9]+";"-") | gsub("(^-+)|(-+$)";""))==$s)] | first | .id // empty) //
        empty
    ' | head -n1
}

# slug → live id map populated as we go.
declare -A SLUG_TO_ID

UPDATED=0; CREATED=0; FAILED=0
declare -a SUMMARY

# Iterate in manifest order (no topo sort needed — reportsTo is set in Pass 2).
for SLUG in $(echo "$PARSED" | jq -r '.agents[].slug'); do
    AGENT_JSON="$(echo "$PARSED" | jq -c --arg s "$SLUG" '.agents[] | select(.slug==$s)')"
    NAME="$(echo "$AGENT_JSON" | jq -r .name)"
    MANIFEST_PATH="$(echo "$AGENT_JSON" | jq -r .manifestPath)"

    # Build the canonical payload once — used for both POST and PATCH.
    BASE_PAYLOAD="$(echo "$AGENT_JSON" | jq -c \
        --arg cwd "$WORKSPACE_PATH" \
        --arg manifestAbs "$REPO_ROOT/$MANIFEST_PATH" \
        '{
            name:.name,
            role:.role,
            title:.title,
            icon:.icon,
            capabilities:.capabilities,
            budgetMonthlyCents:.budgetMonthlyCents,
            adapterType:.adapterType,
            adapterConfig:{
                model:.model,
                cwd:$cwd,
                instructionsFilePath:$manifestAbs
            },
            runtimeConfig:{
                heartbeat:.heartbeat
            },
            metadata:{ model:.model }
        } | with_entries(select(.value != null))')"

    EXISTING_ID="$(slug_to_id "$SLUG")"
    if [[ -n "$EXISTING_ID" ]]; then
        info "Updating $NAME ($EXISTING_ID)..."
        # PATCH /api/agents/{id} with replaceAdapterConfig:false (default merge)
        # so secret bindings and other adapter keys we don't manage are preserved.
        RESP="$(api PATCH "/api/agents/$EXISTING_ID" "$BASE_PAYLOAD")"
        if ! api_check_2xx; then
            warn "PATCH failed for $NAME (HTTP $(http_code)): $RESP"
            SUMMARY+=("FAIL  $NAME — PATCH HTTP $(http_code)")
            FAILED=$((FAILED+1)); continue
        fi
        AGENT_ID="$EXISTING_ID"
        UPDATED=$((UPDATED+1))
        ok "  updated → $AGENT_ID"
    else
        info "Creating $NAME..."
        RESP="$(api POST "/api/companies/$COMPANY_ID/agents" "$BASE_PAYLOAD")"
        if ! api_check_2xx; then
            warn "POST failed for $NAME (HTTP $(http_code)): $RESP"
            SUMMARY+=("FAIL  $NAME — POST HTTP $(http_code)")
            FAILED=$((FAILED+1)); continue
        fi
        AGENT_ID="$(echo "$RESP" | jq -r '.id // empty')"
        if [[ -z "$AGENT_ID" ]]; then
            warn "POST response missing id for $NAME: $RESP"
            SUMMARY+=("FAIL  $NAME — no-id-in-response")
            FAILED=$((FAILED+1)); continue
        fi
        CREATED=$((CREATED+1))
        ok "  created → $AGENT_ID"
    fi

    SLUG_TO_ID[$SLUG]="$AGENT_ID"

    # Idempotent guarantee: explicitly PATCH the instructions path via the
    # dedicated route. Some server versions ignore adapterConfig.instructionsFilePath
    # on PATCH unless this route is used.
    api PATCH "/api/agents/$AGENT_ID/instructions-path" \
        "$(jq -nc --arg p "$REPO_ROOT/$MANIFEST_PATH" '{path:$p}')" >/dev/null
    if ! api_check_2xx; then
        warn "instructions-path PATCH failed for $NAME (HTTP $(http_code))"
        SUMMARY+=("FAIL  $NAME — instructions-path HTTP $(http_code)")
        FAILED=$((FAILED+1))
    else
        SUMMARY+=("OK    $NAME — $AGENT_ID")
    fi
done

refresh_agents_cache

# -------------- Pass 2: set reportsTo --------------
section "Agents — Pass 2 (reporting lines)"

REPORT_FAILS=0
for SLUG in $(echo "$PARSED" | jq -r '.agents[].slug'); do
    AGENT_JSON="$(echo "$PARSED" | jq -c --arg s "$SLUG" '.agents[] | select(.slug==$s)')"
    NAME="$(echo "$AGENT_JSON" | jq -r .name)"
    PARENT_SLUG="$(echo "$AGENT_JSON" | jq -r '.parentSlug // empty')"
    AGENT_ID="${SLUG_TO_ID[$SLUG]:-}"
    [[ -z "$AGENT_ID" ]] && AGENT_ID="$(slug_to_id "$SLUG")"
    [[ -z "$AGENT_ID" ]] && { warn "  skip $NAME (no live id)"; continue; }

    if [[ -z "$PARENT_SLUG" ]]; then
        # Root agent — explicitly clear reportsTo to handle re-runs after
        # an agent's parent slot changed in the manifest.
        CURR_PARENT="$(echo "$LIVE_AGENTS" | jq -r --arg id "$AGENT_ID" '.[] | select(.id==$id) | .reportsTo // empty')"
        if [[ -n "$CURR_PARENT" ]]; then
            info "  $NAME — clearing reportsTo (root)"
            api PATCH "/api/agents/$AGENT_ID" '{"reportsTo":null}' >/dev/null
            api_check_2xx || { warn "  clear failed (HTTP $(http_code))"; REPORT_FAILS=$((REPORT_FAILS+1)); }
        fi
        continue
    fi

    PARENT_ID="${SLUG_TO_ID[$PARENT_SLUG]:-}"
    [[ -z "$PARENT_ID" ]] && PARENT_ID="$(slug_to_id "$PARENT_SLUG")"
    if [[ -z "$PARENT_ID" ]]; then
        warn "  $NAME — cannot resolve parent slug=$PARENT_SLUG"
        REPORT_FAILS=$((REPORT_FAILS+1)); continue
    fi

    CURR_PARENT="$(echo "$LIVE_AGENTS" | jq -r --arg id "$AGENT_ID" '.[] | select(.id==$id) | .reportsTo // empty')"
    if [[ "$CURR_PARENT" == "$PARENT_ID" ]]; then
        ok "  $NAME → $PARENT_SLUG (already set)"
    else
        info "  $NAME → $PARENT_SLUG ($PARENT_ID)"
        api PATCH "/api/agents/$AGENT_ID" "$(jq -nc --arg p "$PARENT_ID" '{reportsTo:$p}')" >/dev/null
        if ! api_check_2xx; then
            warn "  PATCH reportsTo failed (HTTP $(http_code))"
            REPORT_FAILS=$((REPORT_FAILS+1))
        fi
    fi
done

# -------------- Pass 3: per-agent skill sync --------------
section "Agents — Pass 3 (skill sync)"

INSTALLED_SLUGS="$(echo "$INSTALLED_SKILLS_JSON" | jq -r '.[]?.slug')"

for SLUG in $(echo "$PARSED" | jq -r '.agents[].slug'); do
    AGENT_JSON="$(echo "$PARSED" | jq -c --arg s "$SLUG" '.agents[] | select(.slug==$s)')"
    NAME="$(echo "$AGENT_JSON" | jq -r .name)"
    AGENT_ID="${SLUG_TO_ID[$SLUG]:-}"
    [[ -z "$AGENT_ID" ]] && AGENT_ID="$(slug_to_id "$SLUG")"
    [[ -z "$AGENT_ID" ]] && continue

    DECLARED="$(echo "$AGENT_JSON" | jq -r '.skills[]?')"
    RESOLVABLE=()
    MISSING=()
    while IFS= read -r SK; do
        [[ -z "$SK" ]] && continue
        if echo "$INSTALLED_SLUGS" | grep -Fxq "$SK"; then
            RESOLVABLE+=("$SK")
        else
            MISSING+=("$SK")
        fi
    done <<< "$DECLARED"

    SYNC_PAYLOAD="$(printf '%s\n' "${RESOLVABLE[@]:-}" | jq -R . | jq -sc '{desiredSkills: map(select(length>0))}')"
    api POST "/api/agents/$AGENT_ID/skills/sync" "$SYNC_PAYLOAD" >/dev/null
    if ! api_check_2xx; then
        warn "  $NAME — skill sync HTTP $(http_code)"
    else
        if [[ ${#RESOLVABLE[@]} -eq 0 && -z "${RESOLVABLE[*]:-}" ]]; then
            ok "  $NAME — no installed skills to assign"
        else
            ok "  $NAME — synced [${RESOLVABLE[*]:-}]"
        fi
    fi
    if [[ ${#MISSING[@]} -gt 0 ]]; then
        warn "    skipped (not installed): ${MISSING[*]}"
    fi
done

# -------------- verify --------------
section "Verification"
refresh_agents_cache
MISSING_PATHS="$(echo "$LIVE_AGENTS" | jq -r '.[] | select(.adapterConfig.instructionsFilePath == null or .adapterConfig.instructionsFilePath == "") | .name')"
if [[ -n "$MISSING_PATHS" ]]; then
    warn "Agents missing instructionsFilePath:"
    echo "$MISSING_PATHS" | sed 's/^/   - /' >&2
fi

# -------------- summary table --------------
section "Summary"
printf '%-26s %-13s %-38s %s\n' "Agent" "Status" "Model" "Heartbeat" >&2
printf '%-26s %-13s %-38s %s\n' "$(printf -- '-%.0s' {1..26})" "$(printf -- '-%.0s' {1..13})" "$(printf -- '-%.0s' {1..38})" "$(printf -- '-%.0s' {1..20})" >&2
echo "$LIVE_AGENTS" | jq -r '.[] | [
    .name,
    .status,
    (.adapterConfig.model // "?"),
    ((.runtimeConfig.heartbeat.enabled // false | tostring) + "@" + ((.runtimeConfig.heartbeat.intervalSec // 0) | tostring) + "s")
] | @tsv' | while IFS=$'\t' read -r n s m h; do
    printf '%-26s %-13s %-38s %s\n' "$n" "$s" "$m" "$h" >&2
done

echo >&2
ok "Created: $CREATED · Updated: $UPDATED · Failed: $FAILED · Reporting-line failures: $REPORT_FAILS"
echo "company_id=$COMPANY_ID"
echo "project_id=$PROJECT_ID"
echo "goal_id=$GOAL_ID"
TOTAL_FAILED=$((FAILED + REPORT_FAILS))
[[ "$TOTAL_FAILED" -gt 0 ]] && exit 1 || exit 0
