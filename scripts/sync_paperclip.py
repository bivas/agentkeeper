import json
import os
import pathlib
import sys
import urllib.request
import urllib.error
import yaml
import mimetypes
import uuid
import argparse
import subprocess
import re

# --- Configuration ---
API = os.environ.get("PAPERCLIP_API_URL", "http://127.0.0.1:3100")
API_KEY = os.environ.get("PAPERCLIP_API_KEY")
RUN_ID = os.environ.get("PAPERCLIP_RUN_ID")

# Root of the company package
BASE_DIR = pathlib.Path("docs/organization").absolute()
WORKSPACE_DIR = pathlib.Path.cwd().absolute()

def http(method, path, body=None, headers=None, is_json=True):
    default_headers = {"Accept": "application/json"}
    if API_KEY:
        default_headers["Authorization"] = f"Bearer {API_KEY}"
    if RUN_ID and method != "GET":
        default_headers["X-Paperclip-Run-Id"] = RUN_ID
    
    if headers:
        default_headers.update(headers)
    
    data = None
    if body is not None:
        if is_json:
            data = json.dumps(body).encode()
            default_headers["Content-Type"] = "application/json"
        else:
            data = body
    
    url = API + path
    req = urllib.request.Request(url, method=method, data=data, headers=default_headers)
    try:
        with urllib.request.urlopen(req) as resp:
            raw = resp.read().decode()
            return json.loads(raw) if raw.strip() else {}
    except urllib.error.HTTPError as exc:
        err_msg = exc.read().decode(errors='ignore')
        return {"error": exc.code, "message": err_msg}
    except Exception as exc:
        return {"error": "network_error", "message": str(exc)}

def upload_logo(company_id, file_path):
    path = pathlib.Path(file_path)
    if not path.exists():
        print(f"Logo not found: {file_path}")
        return None
    
    content_type, _ = mimetypes.guess_type(str(path))
    content_type = content_type or "image/png"
    
    boundary = uuid.uuid4().hex
    headers = {"Content-Type": f"multipart/form-data; boundary={boundary}"}
    
    body = (
        f"--{boundary}\r\n"
        f'Content-Disposition: form-data; name="file"; filename="{path.name}"\r\n'
        f"Content-Type: {content_type}\r\n\r\n"
    ).encode() + path.read_bytes() + f"\r\n--{boundary}--\r\n".encode()
    
    print(f"Uploading logo to company {company_id}: {path.name}")
    res = http("POST", f"/api/companies/{company_id}/logo", body=body, headers=headers, is_json=False)
    
    if "error" in res:
        print(f"Failed to upload logo: {res}")
        return None
        
    return res.get("assetId")

def load_fm(path):
    if not path.exists(): return {}
    text = path.read_text()
    if not text.startswith("---"): return {}
    parts = text.split("---")
    if len(parts) >= 3:
        return yaml.safe_load(parts[1]) or {}
    return {}

def load_fm_body(path):
    if not path.exists():
        return {}, ""

    text = path.read_text()
    if not text.startswith("---"):
        return {}, text.strip()

    parts = text.split("---", 2)
    if len(parts) < 3:
        return {}, text.strip()

    fm = yaml.safe_load(parts[1]) or {}
    return fm, parts[2].strip()

def write_fm_body(path, fm, body):
    serialized = yaml.safe_dump(fm, sort_keys=False).strip()
    path.write_text(f"---\n{serialized}\n---\n\n{body.lstrip()}\n")

def extract_markdown_section(body, heading):
    pattern = re.compile(
        rf"^##\s+{re.escape(heading)}\s*$\n(?P<section>.*?)(?=^##\s+|\Z)",
        re.MULTILINE | re.DOTALL,
    )
    match = pattern.search(body)
    if not match:
        return ""
    return match.group("section").strip()

def normalize_list_response(value):
    if isinstance(value, list):
        return value
    if isinstance(value, dict):
        return value.get("items", [])
    return []

def merge_dicts(base, override):
    merged = dict(base or {})
    for key, value in (override or {}).items():
        if isinstance(value, dict) and isinstance(merged.get(key), dict):
            merged[key] = merge_dicts(merged[key], value)
        else:
            merged[key] = value
    return merged

def fill_missing_dict(target, source):
    changed = False
    for key, value in (source or {}).items():
        if isinstance(value, dict) and isinstance(target.get(key), dict):
            nested_changed = fill_missing_dict(target[key], value)
            changed = changed or nested_changed
        elif key not in target or target[key] is None:
            target[key] = value
            changed = True
    return changed

def paperclip_yaml_path():
    return BASE_DIR / ".paperclip.yaml"

def load_paperclip_yaml():
    path = paperclip_yaml_path()
    if not path.exists():
        return {"schema": "paperclip/v1"}
    return yaml.safe_load(path.read_text()) or {"schema": "paperclip/v1"}

def save_paperclip_yaml(config):
    path = paperclip_yaml_path()
    path.write_text(yaml.safe_dump(config, sort_keys=False))

def is_local_adapter(adapter_type):
    return adapter_type in {"opencode_local", "codex_local", "claude_local", "gemini_local"}

def build_agent_runtime_config(fm):
    agent_config = {}
    adapter = fm.get("adapter") or {}
    adapter_type = adapter.get("type")
    adapter_config = dict(adapter.get("config") or {})
    default_model = (fm.get("model") or {}).get("default")

    if default_model:
        adapter_config.setdefault("model", default_model)
    if adapter_type:
        agent_config["adapter"] = {"type": adapter_type}
        if adapter_config:
            if is_local_adapter(adapter_type):
                adapter_config.setdefault("cwd", str(WORKSPACE_DIR))
            agent_config["adapter"]["config"] = adapter_config
    if fm.get("runtimeConfig"):
        agent_config["runtimeConfig"] = fm["runtimeConfig"]
    return agent_config

def fill_agent_frontmatter_from_yaml(fm, yaml_config):
    changed = False
    yaml_adapter = json.loads(json.dumps(yaml_config.get("adapter") or {}))
    if isinstance(yaml_adapter.get("config"), dict):
        yaml_adapter["config"].pop("cwd", None)

    if yaml_adapter:
        fm_adapter = fm.setdefault("adapter", {})
        changed = fill_missing_dict(fm_adapter, yaml_adapter) or changed

    if yaml_config.get("runtimeConfig"):
        runtime_config = fm.setdefault("runtimeConfig", {})
        changed = fill_missing_dict(runtime_config, yaml_config["runtimeConfig"]) or changed

    model_from_adapter = (fm.get("adapter") or {}).get("config", {}).get("model")
    if model_from_adapter:
        model = fm.setdefault("model", {})
        if model.get("default") is None:
            model["default"] = model_from_adapter
            changed = True

    return changed

def refresh_paperclip_yaml_from_agents():
    print("--- Refreshing Paperclip Runtime YAML ---")
    config = load_paperclip_yaml()
    config.setdefault("schema", "paperclip/v1")
    yaml_agents = dict(config.get("agents") or {})
    refreshed_agents = {}

    agents_dir = BASE_DIR / "agents"
    if not agents_dir.exists():
        config["agents"] = yaml_agents
        save_paperclip_yaml(config)
        return

    for agent_dir in sorted(agents_dir.iterdir()):
        if not agent_dir.is_dir():
            continue
        agent_file = agent_dir / "AGENTS.md"
        fm, body = load_fm_body(agent_file)
        if not fm:
            continue
        slug = fm.get("slug") or agent_dir.name
        prior_config = yaml_agents.get(slug, {})
        if fill_agent_frontmatter_from_yaml(fm, prior_config):
            print(f"Backfill AGENTS.md: {slug}")
            write_fm_body(agent_file, fm, body)

        generated = build_agent_runtime_config(fm)
        refreshed_agents[slug] = merge_dicts(prior_config, generated)

    for slug, prior_config in yaml_agents.items():
        refreshed_agents.setdefault(slug, prior_config)

    config["agents"] = refreshed_agents
    save_paperclip_yaml(config)

def sync_skills(company_id):
    print("--- Syncing Skills ---")
    builtin_skill_map = {
        "paperclip": "paperclipai/paperclip/paperclip",
    }
    skills_dir = BASE_DIR / "skills"
    if not skills_dir.exists():
        return builtin_skill_map

    existing_skills = normalize_list_response(http("GET", f"/api/companies/{company_id}/skills"))
    existing_by_slug = {}
    for skill in existing_skills:
        slug = skill.get("slug")
        if not slug:
            continue
        current = existing_by_slug.get(slug)
        if current is None or str(skill.get("key", "")).startswith(f"company/{company_id}/"):
            existing_by_slug[slug] = skill

    for skill_dir in sorted(skills_dir.iterdir()):
        if not skill_dir.is_dir():
            continue
        skill_file = skill_dir / "SKILL.md"
        if not skill_file.exists():
            continue

        fm, body = load_fm_body(skill_file)
        name = fm.get("name") or skill_dir.name
        slug = fm.get("slug") or skill_dir.name
        if slug in builtin_skill_map:
            print(f"Use built-in skill: {slug}")
            continue
        markdown = skill_file.read_text()

        existing = existing_by_slug.get(slug)
        if existing:
            print(f"Update skill: {slug}")
            res = http(
                "PATCH",
                f"/api/companies/{company_id}/skills/{existing['id']}/files",
                {"path": "SKILL.md", "content": markdown},
            )
        else:
            print(f"Create skill: {slug}")
            res = http(
                "POST",
                f"/api/companies/{company_id}/skills",
                {
                    "name": name,
                    "slug": slug,
                    "description": fm.get("description"),
                    "markdown": body,
                },
            )
        if "error" in res:
            print(f"Failed to sync skill {slug}: {res}")

    skills = normalize_list_response(http("GET", f"/api/companies/{company_id}/skills"))
    skill_map = dict(builtin_skill_map)
    for skill in skills:
        slug = skill.get("slug")
        key = skill.get("key")
        if not slug or not key:
            continue
        if slug not in skill_map or key.startswith(f"company/{company_id}/"):
            skill_map[slug] = key
    return skill_map

def sync_company(target_name=None):
    print("--- Syncing Company ---")
    comp_md = load_fm(BASE_DIR / "COMPANY.md")
    name = target_name or comp_md.get("name")
    
    companies = http("GET", "/api/companies")
    if not isinstance(companies, list):
        companies = companies.get("items", [])
    
    existing = next((c for c in companies if c["name"] == name), None)
    
    payload = {
        "name": name,
        "description": comp_md.get("description", "")
    }
    
    cid = None
    if existing:
        print(f"Update company: {name}")
        cid = existing['id']
        http("PATCH", f"/api/companies/{cid}", payload)
    else:
        print(f"Create company: {name}")
        payload["issuePrefix"] = "".join([w[0] for w in name.split() if w]).upper()[:4]
        res = http("POST", "/api/companies", payload)
        cid = res.get("id")

    # Handle Logo
    logo_path = comp_md.get("avatar") or comp_md.get("branding", {}).get("logo")
    if cid and logo_path:
        full_logo_path = BASE_DIR / logo_path
        asset_id = upload_logo(cid, full_logo_path)
        if asset_id:
            print(f"Setting logoAssetId: {asset_id}")
            http("PATCH", f"/api/companies/{cid}", {"logoAssetId": asset_id})

    return {"id": cid} if cid else {"error": "failed_to_resolve_cid"}

def sync_agents(company_id, skill_map):
    print("--- Syncing Agents & Runtime Config ---")
    paperclip_yaml = load_paperclip_yaml()
    yaml_agents = paperclip_yaml.get("agents", {})

    agents_list = normalize_list_response(http("GET", f"/api/companies/{company_id}/agents"))
    
    by_key = {a["urlKey"]: a for a in agents_list}
    
    agents_dir = BASE_DIR / "agents"
    agent_defs = {}
    for agent_dir in agents_dir.iterdir():
        if not agent_dir.is_dir(): continue
        agent_file = agent_dir / "AGENTS.md"
        fm, body = load_fm_body(agent_file)
        if fm:
            slug = fm["slug"]
            fm["_file_path"] = str(agent_file.absolute())
            fm["_mission"] = extract_markdown_section(body, "Mission")
            agent_defs[slug] = fm

    for slug, fm in agent_defs.items():
        yaml_config = yaml_agents.get(slug, {})
        
        yaml_adapter = yaml_config.get("adapter", {})
        fm_adapter = fm.get("adapter", {})
        adapter_type = fm_adapter.get("type") or yaml_adapter.get("type")
        adapter_config = merge_dicts(
            yaml_adapter.get("config") or {},
            fm_adapter.get("config") or {},
        )
        if is_local_adapter(adapter_type):
            adapter_config.setdefault("cwd", str(WORKSPACE_DIR))
        runtime_config = merge_dicts(
            yaml_config.get("runtimeConfig") or {},
            fm.get("runtimeConfig") or {},
        )
        
        payload = {
            "name": fm["name"],
            "urlKey": fm["slug"],
            "title": fm.get("title"),
            "icon": fm.get("icon"),
            "capabilities": fm.get("_mission") or fm.get("capabilities"),
            "adapterType": adapter_type,
            "adapterConfig": adapter_config,
            "budgetMonthlyCents": fm.get("budgetMonthlyCents", 0),
        }
        
        if runtime_config:
            payload["runtimeConfig"] = runtime_config
            
        metadata = {
            "division": fm.get("division"),
            "model": fm.get("model")
        }
        payload["metadata"] = metadata

        if slug in by_key:
            print(f"Update agent: {slug}")
            agent = http("PATCH", f"/api/agents/{by_key[slug]['id']}", payload)
        else:
            print(f"Hire agent: {slug}")
            agent = http("POST", f"/api/companies/{company_id}/agents", payload)

        if agent and "error" in agent:
            print(f"Failed to sync agent {slug}: {agent}")
            continue
        
        if agent and "id" in agent:
            by_key[slug] = agent
            http("PATCH", f"/api/agents/{agent['id']}/instructions-path", {"path": fm["_file_path"]})
            desired_slugs = fm.get("skills", [])
            desired_keys = [skill_map[s] for s in desired_slugs if s in skill_map]
            missing_slugs = [s for s in desired_slugs if s not in skill_map]
            if missing_slugs:
                print(f"Missing skills for {slug}: {', '.join(missing_slugs)}")
            http("POST", f"/api/agents/{agent['id']}/skills/sync", {"desiredSkills": desired_keys})

    for slug, fm in agent_defs.items():
        reports_to_slug = fm.get("reportsTo")
        if not reports_to_slug: continue
        
        current_agent = by_key.get(slug)
        parent_agent = by_key.get(reports_to_slug)
        
        if current_agent and parent_agent and "id" in current_agent and "id" in parent_agent:
            parent_id = parent_agent["id"]
            if current_agent.get("reportsTo") != parent_id:
                print(f"Set reporting line: {slug} -> {reports_to_slug}")
                http("PATCH", f"/api/agents/{current_agent['id']}", {"reportsTo": parent_id})
    
    return agent_defs

def sync_projects(company_id):
    print("--- Syncing Projects & Augur Symbols ---")
    proj_dir = BASE_DIR / "projects"
    projects_list = normalize_list_response(http("GET", f"/api/companies/{company_id}/projects"))
    
    by_key = {p["urlKey"]: p for p in projects_list}
    
    for child in proj_dir.iterdir():
        if not child.is_dir() or child.name.startswith("_"): continue
        slug = child.name
        fm = load_fm(child / "PROJECT.md")
        if not fm: continue
        
        description = build_description(slug, fm)
        payload = {
            "name": fm["name"],
            "urlKey": slug,
            "description": description
        }
        
        if slug in by_key:
            print(f"Update project: {slug}")
            http("PATCH", f"/api/projects/{by_key[slug]['id']}", payload)
        else:
            print(f"Create project: {slug}")
            http("POST", f"/api/companies/{company_id}/projects", payload)
        
        sync_augur_symbols(slug, fm)

def sync_augur_symbols(slug, fm):
    portfolio = fm.get("portfolio") or {}
    symbols = portfolio.get("symbols") or []
    if not symbols: return
    
    csv_path = pathlib.Path(f"/tmp/{slug}.csv")
    with open(csv_path, "w") as f:
        f.write("exchange,symbol\n")
        for s in symbols:
            f.write(f"{s.get('exchange')},{s['symbol']}\n")
    try:
        if pathlib.Path("bin/augurctl").exists():
            subprocess.run([
                "bin/augurctl", "db", "import", str(csv_path),
                "--name", slug, "--db-user", "augur", "--db-password", "augursecret"
            ], capture_output=True)
    except Exception: pass

def build_description(slug, fm):
    portfolio = fm.get("portfolio") or {}
    symbols = portfolio.get("symbols") or []
    lines = [f"# {fm['name']}", "", f"**Risk profile:** `{portfolio.get('risk_profile')}`", ""]
    lines.append("| Exchange | Symbol | Shares | Value |")
    lines.append("| --- | --- | --- | --- |")
    for s in symbols:
        lines.append(f"| {s.get('exchange')} | **{s['symbol']}** | {s.get('shares', '—')} | {s.get('value_usd', '—')} |")
    return "\n".join(lines)

def sync_routines(company_id, agents_by_slug):
    print("--- Syncing Routines ---")
    tasks_dir = BASE_DIR / "tasks"
    if not tasks_dir.exists(): return
    
    routines_list = normalize_list_response(http("GET", f"/api/companies/{company_id}/routines"))
    by_title = {r["title"]: r for r in routines_list}
    
    agents_data = normalize_list_response(http("GET", f"/api/companies/{company_id}/agents"))
    agents_by_key = {a["urlKey"]: a for a in agents_data}
    
    sched_map = {"hourly": "0 * * * *", "daily": "0 10 * * 1-5", "weekly": "0 10 * * 1"}
    
    for task_dir in tasks_dir.iterdir():
        if not task_dir.is_dir(): continue
        fm, body = load_fm_body(task_dir / "TASK.md")
        if not fm: continue
        
        title = fm["title"]
        owner_slug = fm["owner"]
        owner_agent = agents_by_key.get(owner_slug)
        
        if not owner_agent: continue
            
        schedule = fm.get("schedule")
        cron = sched_map.get(schedule, schedule)
        
        payload = {
            "title": title,
            "description": body,
            "assigneeAgentId": owner_agent["id"],
            "priority": fm.get("priority", "medium"),
            "concurrencyPolicy": "skip_if_active",
            "catchUpPolicy": "skip_missed",
            "variables": fm.get("variables", []),
        }
        
        if title in by_title:
            print(f"Update routine: {title}")
            routine = http("PATCH", f"/api/routines/{by_title[title]['id']}", payload)
            if "error" in routine:
                print(f"Failed to update routine {title}: {routine}")
                routine = by_title[title]
            elif "id" not in routine:
                routine = by_title[title]
        else:
            print(f"Create routine: {title}")
            routine = http("POST", f"/api/companies/{company_id}/routines", payload)
            if "error" in routine or "id" not in routine:
                print(f"Failed to create routine {title}: {routine}")
                continue

        if cron:
            sync_schedule_trigger(routine["id"], cron, fm.get("timezone", "America/New_York"))

def sync_schedule_trigger(routine_id, cron, timezone):
    routine = http("GET", f"/api/routines/{routine_id}")
    if "error" in routine:
        print(f"Failed to read routine triggers for {routine_id}: {routine}")
        return

    triggers = routine.get("triggers") or []
    schedule_trigger = next((t for t in triggers if t.get("kind") == "schedule"), None)
    trigger_payload = {
        "label": "schedule",
        "enabled": True,
        "cronExpression": cron,
        "timezone": timezone,
    }

    if schedule_trigger:
        print(f"Update routine schedule trigger: {routine.get('title', routine_id)}")
        res = http("PATCH", f"/api/routine-triggers/{schedule_trigger['id']}", trigger_payload)
    else:
        print(f"Create routine schedule trigger: {routine.get('title', routine_id)}")
        res = http("POST", f"/api/routines/{routine_id}/triggers", {"kind": "schedule", **trigger_payload})

    if "error" in res:
        print(f"Failed to sync schedule trigger for {routine_id}: {res}")

def main():
    global BASE_DIR, WORKSPACE_DIR

    parser = argparse.ArgumentParser(description='Sync Paperclip company from markdown files.')
    parser.add_argument('--name', help='Target company name')
    parser.add_argument('--validate', action='store_true', help='Use default validation name')
    parser.add_argument(
        '--organization-docs',
        dest='organization_docs',
        default='docs/organization',
        help='Path to the organization docs package. Defaults to docs/organization.',
    )
    parser.add_argument(
        '--workspace',
        default=str(pathlib.Path.cwd()),
        help='Workspace cwd to set on local-code agents. Defaults to the current directory.',
    )
    args = parser.parse_args()

    BASE_DIR = pathlib.Path(args.organization_docs).expanduser().absolute()
    WORKSPACE_DIR = pathlib.Path(args.workspace).expanduser().absolute()

    name = args.name
    if args.validate and not name:
        name = "Augur Validation"

    refresh_paperclip_yaml_from_agents()
    
    company = sync_company(name)
    if "error" in company:
        print(f"Failed to sync company: {company}")
        return
    
    cid = company["id"]
    skill_map = sync_skills(cid)
    agent_defs = sync_agents(cid, skill_map)
    sync_projects(cid)
    sync_routines(cid, agent_defs)
    print(f"\n--- Sync Complete for CID: {cid} ---")

if __name__ == "__main__":
    main()
