/* global React, I, StatusBadge, Avatar, Uuid, Tabs, Modal, Field, CopyButton */
const { useState: useStateC, useMemo: useMemoC } = React;

function ClientsPage({ goto, route }) {
  const D = window.AK_DATA;
  const clientId = route.clientId;
  if (clientId) {
    const c = D.CLIENTS.find(c => c.id === clientId);
    if (c) return <ClientDetail client={c} goto={goto} route={route}/>;
  }
  return <ClientsList goto={goto}/>;
}

function RevealUuid({ value, inline }) {
  const [shown, setShown] = useStateC(false);
  const masked = "••••••••-••••-••••-••••-••••••••" + value.slice(-4);
  return (
    <span className="row" style={{gap: 6, display:"inline-flex", alignItems:"center"}}>
      <span className="mono" style={{
        fontSize: inline ? 11 : 11.5,
        color: shown ? "var(--text)" : "var(--text-3)",
        letterSpacing: shown ? 0 : "0.02em"
      }} title={shown ? value : "Click reveal to expose"}>
        {shown ? value : masked}
      </span>
      <button className="btn ghost sm" style={{padding:"2px 6px"}}
              onClick={()=>setShown(s=>!s)} title={shown ? "Hide UUID" : "Reveal UUID"}>
        {shown ? I.eye_off : I.eye}
      </button>
      {shown ? <CopyButton value={value}/> : null}
    </span>
  );
}

function ClientsList({ goto }) {
  const { CLIENTS } = window.AK_DATA;
  const [q, setQ] = useStateC("");
  const [showAdd, setShowAdd] = useStateC(false);
  const [status, setStatus] = useStateC("all");

  const filt = CLIENTS.filter(c =>
    (status === "all" || c.status === status) &&
    (!q || c.displayName.toLowerCase().includes(q.toLowerCase()))
  );

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Clients</h1>
          <div className="sub">Agents, services, and humans that authenticate to the broker. Drill in to inspect roles, path rules, sessions, and audit trail.</div>
        </div>
        <div className="actions">
          <button className="btn"><span style={{display:"flex"}}>{I.upload}</span> Import CSV</button>
          <button className="btn primary" onClick={()=>setShowAdd(true)}><span style={{display:"flex"}}>{I.plus}</span> Register client</button>
        </div>
      </div>

      <div className="row" style={{marginBottom: 12}}>
        <div className="search" style={{width: 280}}>
          {I.search}
          <input placeholder="Search clients by name or UUID…" value={q} onChange={e=>setQ(e.target.value)} />
        </div>
        <div className="row" style={{gap: 6}}>
          {[
            ["all", "All", CLIENTS.length],
            ["active", "Active", CLIENTS.filter(c=>c.status==="active").length],
            ["suspended", "Suspended", CLIENTS.filter(c=>c.status==="suspended").length],
            ["deleted", "Deleted", CLIENTS.filter(c=>c.status==="deleted").length],
          ].map(([k,l,n]) => (
            <button key={k} className={`btn sm ${status===k?"primary":""}`} onClick={()=>setStatus(k)}>{l} <span className="muted mono" style={{marginLeft: 4}}>{n}</span></button>
          ))}
        </div>
        <div style={{flex:1}}/>
        <span className="muted" style={{fontSize: 11.5}}>{filt.length} of {CLIENTS.length}</span>
      </div>

      <div className="card">
        <div className="card-body tight">
          <table className="t">
            <thead>
              <tr>
                <th>Client</th>
                <th>Status</th>
                <th>Roles</th>
                <th>Sessions</th>
                <th>API keys</th>
                <th>Last seen</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {filt.map(c => (
                <tr key={c.id} onClick={()=>goto("clients", { clientId: c.id })}>
                  <td>
                    <div style={{display:"flex", alignItems:"center", gap: 10}}>
                      <Avatar name={c.displayName} size={26}/>
                      <div>
                        <div style={{fontWeight: 500}}>{c.displayName}</div>
                        <div className="muted" style={{fontSize: 11}}>created {c.created}</div>
                      </div>
                    </div>
                  </td>
                  <td><StatusBadge status={c.status}/></td>
                  <td>
                    {c.roles.length ? c.roles.map(r=>(
                      <span key={r} className="chip" style={{marginRight: 4}}>{r}</span>
                    )) : <span className="muted">—</span>}
                  </td>
                  <td className="num mono">{c.sessions}</td>
                  <td className="num mono">{c.apiKeys}</td>
                  <td className="muted">{c.lastSeen}</td>
                  <td className="actions"><span className="muted">{I.caret_r}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {showAdd ? <AddClientModal onClose={()=>setShowAdd(false)}/> : null}
    </div>
  );
}

function AddClientModal({ onClose }) {
  const { ROLES } = window.AK_DATA;
  const [name, setName] = useStateC("");
  const [picked, setPicked] = useStateC(new Set(["reader"]));
  const [created, setCreated] = useStateC(null);
  const togg = r => {
    const n = new Set(picked); n.has(r) ? n.delete(r) : n.add(r); setPicked(n);
  };
  const submit = () => {
    // Generate a deterministic-looking UUID for the new client
    const hex = () => Math.floor(Math.random()*0xffffffff).toString(16).padStart(8, "0");
    const uuid = `${hex()}-${hex().slice(0,4)}-4${hex().slice(1,4)}-a${hex().slice(0,3)}-${hex()}${hex().slice(0,4)}`;
    const apiKey = "agk_live_" + Array.from({length: 32}, () => "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"[Math.floor(Math.random()*62)]).join("");
    setCreated({
      uuid,
      name: name || "new-client",
      roles: [...picked],
      apiKey,
    });
  };
  if (created) return <ClientCreatedModal client={created} onClose={onClose}/>;
  return (
    <Modal title="Register a new client" sub="A client is any agent, service or human that authenticates against the broker."
           onClose={onClose}
           footer={<>
             <button className="btn" onClick={onClose}>Cancel</button>
             <button className="btn primary" onClick={submit} disabled={!name.trim()}>Create client</button>
           </>}>
      <Field label="Display name" hint="Must be unique among active clients. 1–256 characters.">
        <input className="input" placeholder="e.g. payments-svc" value={name} onChange={e=>setName(e.target.value)} autoFocus/>
      </Field>
      <Field label="Initial roles" hint="Roles determine the environment scope and which secrets are reachable. Path rules can be tuned after creation.">
        <div style={{display:"flex", flexWrap:"wrap", gap: 6}}>
          {ROLES.map(r => (
            <button key={r.id} className={`chip ${picked.has(r.name) ? "" : ""}`}
                    style={{cursor:"pointer", background: picked.has(r.name) ? "var(--accent-soft)" : undefined,
                            color: picked.has(r.name) ? "var(--accent-strong)" : undefined,
                            borderColor: picked.has(r.name) ? "var(--accent)" : undefined}}
                    onClick={()=>togg(r.name)}>{picked.has(r.name) ? "✓ " : ""}{r.name}</button>
          ))}
        </div>
      </Field>
      <Field label="Metadata" hint="Arbitrary key/value pairs. Max 64-char keys, 1024-char values.">
        <div style={{display:"grid", gridTemplateColumns: "1fr 2fr auto", gap: 6}}>
          <input className="input mono" placeholder="team"/>
          <input className="input mono" placeholder="payments-platform"/>
          <button className="btn ghost">{I.plus}</button>
        </div>
      </Field>
    </Modal>
  );
}

/* ============ Client Detail ============ */

function ClientCreatedModal({ client, onClose }) {
  const [step, setStep] = useStateC(0);
  const mcpConfig = JSON.stringify({
    mcpServers: {
      agentkeeper: {
        command: "agentkeeper-broker",
        args: ["serve", "--mcp"],
        env: {
          AGENTKEEPER_BROKER_URL: "https://agentkeeper.paperclip-co.internal",
          AGENTKEEPER_CALLER_IDENTITY: client.apiKey
        }
      }
    }
  }, null, 2);

  return (
    <Modal title="Client registered"
           sub={<><span className="badge ok"><span className="dot"/>active</span>&nbsp;&nbsp;<span className="mono">{client.name}</span></>}
           width={620}
           onClose={onClose}
           footer={<>
             <button className="btn" onClick={onClose}>Close</button>
             <button className="btn primary" onClick={onClose}>Done</button>
           </>}>
      <div className="card" style={{background: "var(--surface-2)"}}>
        <div className="card-body" style={{display: "flex", flexDirection: "column", gap: 12}}>
          <div>
            <div className="muted" style={{fontSize: 11, marginBottom: 4, fontWeight: 600, letterSpacing: "0.05em"}}>CLIENT UUID</div>
            <div className="row">
              <input className="input mono" readOnly value={client.uuid} style={{fontSize: 11.5}}/>
              <CopyButton value={client.uuid}/>
            </div>
            <div className="hint muted" style={{fontSize: 11, marginTop: 4}}>This is the canonical identifier for the client across all services.</div>
          </div>
          <div>
            <div className="row" style={{marginBottom: 4}}>
              <div className="muted" style={{fontSize: 11, fontWeight: 600, letterSpacing: "0.05em"}}>API KEY · SHOWN ONCE</div>
              <span className="badge warn"><span className="dot"/>copy now</span>
            </div>
            <div className="row">
              <input className="input mono" readOnly value={client.apiKey} style={{fontSize: 11.5}}/>
              <CopyButton value={client.apiKey}/>
            </div>
            <div className="hint muted" style={{fontSize: 11, marginTop: 4}}>
              Stored hash-only. AgentKeeper cannot retrieve this value again — re-issue from the client's API keys tab if lost.
            </div>
          </div>
        </div>
      </div>

      <div>
        <div className="tabs" style={{marginBottom: 12}}>
          <button className={step===0?"active":""} onClick={()=>setStep(0)}>MCP config</button>
          <button className={step===1?"active":""} onClick={()=>setStep(1)}>HTTP / curl</button>
          <button className={step===2?"active":""} onClick={()=>setStep(2)}>Next steps</button>
        </div>

        {step === 0 && (
          <>
            <div className="muted" style={{fontSize: 12, marginBottom: 8}}>
              Add this block to your MCP client config (Claude Desktop, Cursor, etc.). The broker will pre-bind to <code>{client.name}</code> at startup — no per-call session token needed.
            </div>
            <CodeBlock value={mcpConfig}/>
            <div className="muted" style={{fontSize: 11.5, marginTop: 8}}>
              Path: <code>~/.config/claude/claude_desktop_config.json</code>
            </div>
          </>
        )}

        {step === 1 && (
          <>
            <div className="muted" style={{fontSize: 12, marginBottom: 8}}>
              In HTTP mode, exchange the API key for a short-lived bearer session, then call the broker:
            </div>
            <CodeBlock value={`# 1. Resolve the API key to a session
curl -X POST https://agentkeeper.paperclip-co.internal/v1/api-keys/resolve \\
  -H "Content-Type: application/json" \\
  -d '{"key": "${client.apiKey}"}'
# → { "client_id": "${client.uuid}", "session_token": "..." }

# 2. Fetch a secret using the session token
curl https://agentkeeper.paperclip-co.internal/v1/secrets/access \\
  -H "Authorization: Bearer $SESSION_TOKEN" \\
  -d '{"path": "ai/anthropic-key"}'`}/>
          </>
        )}

        {step === 2 && (
          <ol style={{paddingLeft: 18, margin: 0, display: "flex", flexDirection: "column", gap: 8, fontSize: 12.5}}>
            <li>Grant path rules so this client can access secrets — open the client's <strong>Path rules</strong> tab.</li>
            <li>Assign any additional roles. {client.roles.length ? <>Currently: {client.roles.map(r=><span key={r} className="chip" style={{marginRight:4}}>{r}</span>)}</> : "No roles assigned yet."}</li>
            <li>Verify the connection from the agent host — the first <code>session.create</code> event will appear in the audit log.</li>
          </ol>
        )}
      </div>
    </Modal>
  );
}

function CodeBlock({ value }) {
  return (
    <div style={{position: "relative"}}>
      <pre style={{
        margin: 0, padding: 12, paddingRight: 38,
        background: "var(--surface-2)",
        border: "1px solid var(--border)", borderRadius: 6,
        fontFamily: "var(--font-mono)", fontSize: 11,
        whiteSpace: "pre", overflow: "auto",
        maxHeight: 220,
        color: "var(--text)"
      }}>{value}</pre>
      <div style={{position: "absolute", top: 6, right: 6}}>
        <CopyButton value={value}/>
      </div>
    </div>
  );
}

function ClientDetail({ client, goto, route }) {
  const D = window.AK_DATA;
  const [tab, setTab] = useStateC(route.tab || "overview");
  const pathRules = D.PATH_RULES[client.id] || [];
  const sessions  = D.SESSIONS[client.id] || [];
  const apiKeys   = D.API_KEYS[client.id] || [];
  const trail = D.trailFor(client);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <div className="crumbs" style={{marginBottom: 6}}>
            <a onClick={()=>goto("clients")}>Clients</a>
            <span className="sep">/</span>
            <span className="here">{client.displayName}</span>
          </div>
          <div style={{display:"flex", alignItems:"center", gap: 12}}>
            <Avatar name={client.displayName} size={36}/>
            <div>
              <h1 style={{margin:0}}>{client.displayName}</h1>
              <div className="row" style={{gap: 8, marginTop: 4}}>
                <StatusBadge status={client.status}/>
                <RevealUuid value={client.id}/>
                <span className="muted" style={{fontSize: 11.5}}>last seen {client.lastSeen}</span>
              </div>
            </div>
          </div>
        </div>
        <div className="actions">
          <button className="btn">{I.edit} Edit</button>
          <button className="btn">{client.status==="active" ? "Suspend" : "Reactivate"}</button>
          <button className="btn danger">{I.trash} Delete</button>
        </div>
      </div>

      <Tabs value={tab} onChange={setTab} items={[
        { id: "overview", label: "Overview" },
        { id: "roles",    label: "Roles",       count: client.roles.length },
        { id: "paths",    label: "Path rules",  count: pathRules.length },
        { id: "sessions", label: "Sessions",    count: sessions.length },
        { id: "keys",     label: "API keys",    count: apiKeys.length },
        { id: "audit",    label: "Audit trail" },
      ]}/>

      {tab === "overview" && <ClientOverview client={client} trail={trail}/>}
      {tab === "roles"    && <ClientRoles client={client}/>}
      {tab === "paths"    && <ClientPaths client={client} rules={pathRules}/>}
      {tab === "sessions" && <ClientSessions client={client} sessions={sessions}/>}
      {tab === "keys"     && <ClientKeys client={client} keys={apiKeys}/>}
      {tab === "audit"    && <ClientAudit trail={trail} client={client}/>}
    </div>
  );
}

function ClientOverview({ client, trail }) {
  return (
    <div className="detail-grid">
      <div className="col">
        <div className="card">
          <div className="card-head"><h3>Identity</h3></div>
          <div className="card-body">
            <dl className="kv-list">
              <dt>Display name</dt><dd>{client.displayName}</dd>
              <dt>UUID</dt><dd><RevealUuid value={client.id} inline/></dd>
              <dt>Status</dt><dd><StatusBadge status={client.status}/></dd>
              <dt>Created</dt><dd>{client.created}</dd>
              <dt>Last activity</dt><dd>{client.lastSeen}</dd>
            </dl>
          </div>
        </div>
        <div className="card">
          <div className="card-head"><h3>Metadata</h3>
            <div className="actions"><button className="btn ghost sm">{I.edit}</button></div>
          </div>
          <div className="card-body">
            <dl className="kv-list">
              <dt>team</dt><dd className="mono">{client.displayName.includes("payments") ? "payments-platform" : "core-platform"}</dd>
              <dt>owner</dt><dd className="mono">ops@paperclip.co</dd>
              <dt>repo</dt><dd className="mono">github.com/paperclip-co/{client.displayName.replace(/[^a-z0-9-]/g,"")}</dd>
              <dt>pager</dt><dd className="mono">#sev-payments</dd>
            </dl>
          </div>
        </div>
      </div>

      <div className="col">
        <div className="grid-3">
          <Tile label="Authorized secrets" value={5} hint="across 3 path rules"/>
          <Tile label="Reads · last 24h"   value="1,284" hint="98.7% allowed"/>
          <Tile label="Active sessions"    value={client.sessions} hint="ephemeral, 5m TTL"/>
        </div>
        <div className="card">
          <div className="card-head"><h3>Recent activity</h3>
            <div className="actions"><button className="btn ghost sm">Open full trail {I.arrow}</button></div>
          </div>
          <div className="card-body tight" style={{maxHeight: 320, overflow:"auto"}}>
            {trail.map((e,i)=>(
              <div className="event-row" key={i}>
                <div className="time">{e.t}</div>
                <div><StatusBadge status={e.result}/></div>
                <div className="actor mono" style={{fontSize: 11}}>{e.action}</div>
                <div className="target">{e.target}</div>
                <div></div>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

function Tile({label, value, hint}) {
  return (
    <div className="stat" style={{padding:"12px 14px"}}>
      <div className="label">{label}</div>
      <div className="val" style={{fontSize: 22}}>{value}</div>
      <div className="muted" style={{fontSize: 11}}>{hint}</div>
    </div>
  );
}

function ClientRoles({ client }) {
  const { ROLES } = window.AK_DATA;
  const [assigned, setAssigned] = useStateC(new Set(client.roles));
  const togg = r => { const n = new Set(assigned); n.has(r) ? n.delete(r) : n.add(r); setAssigned(n); };
  return (
    <div className="card">
      <div className="card-head"><h3>Assigned roles</h3><div className="actions"><button className="btn primary sm">{I.plus} Assign role</button></div></div>
      <div className="card-body tight">
        <table className="t">
          <thead><tr><th>Role</th><th>Description</th><th>Assigned</th><th>Granted by</th><th></th></tr></thead>
          <tbody>
            {ROLES.map(r => {
              const on = assigned.has(r.name);
              return (
                <tr key={r.id} className="no-hover" style={{opacity: on ? 1 : 0.55}}>
                  <td>
                    <div className="row">
                      <span className={`badge ${on ? "accent" : ""}`}>{r.name}</span>
                      {r.builtin ? <span className="muted" style={{fontSize: 10.5}}>built-in</span> : null}
                    </div>
                  </td>
                  <td className="muted">{r.description}</td>
                  <td className="muted">{on ? "2026-03-14" : "—"}</td>
                  <td className="muted">{on ? "ops@paperclip.co" : "—"}</td>
                  <td className="actions">
                    <button className={`btn sm ${on ? "" : "primary"}`} onClick={()=>togg(r.name)}>
                      {on ? "Revoke" : "Assign"}
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function ClientPaths({ client, rules }) {
  const [list, setList] = useStateC(rules);
  const [newP, setNewP] = useStateC("");
  const add = () => {
    if (!newP.trim()) return;
    const type = newP.endsWith("/*") ? "prefix_wildcard" : "exact";
    setList([{ pattern: newP.trim(), type, grantedBy: "ops@paperclip.co", grantedAt: "just now" }, ...list]);
    setNewP("");
  };
  return (
    <div className="card">
      <div className="card-head"><h3>Path rules</h3>
        <span className="sub">Authorization is allow-only. Exact patterns or prefix wildcards (<code>foo/*</code>) match logical secret paths.</span>
      </div>
      <div className="card-body" style={{borderBottom:"1px solid var(--border)"}}>
        <div className="row">
          <input className="input mono" placeholder="e.g. payments/* or stripe/webhook-secret"
                 value={newP} onChange={e=>setNewP(e.target.value)}
                 onKeyDown={e=>e.key==="Enter"&&add()}/>
          <button className="btn primary" onClick={add}>{I.plus} Grant</button>
        </div>
      </div>
      <div className="card-body tight">
        <table className="t">
          <thead><tr><th>Pattern</th><th>Type</th><th>Granted by</th><th>Granted at</th><th></th></tr></thead>
          <tbody>
            {list.length ? list.map((r,i)=>(
              <tr key={i} className="no-hover">
                <td><span className="mono">{r.pattern}</span></td>
                <td>
                  <span className="badge">{r.type === "prefix_wildcard" ? "prefix" : "exact"}</span>
                </td>
                <td className="muted">{r.grantedBy}</td>
                <td className="muted">{r.grantedAt}</td>
                <td className="actions">
                  <button className="btn ghost sm" onClick={()=>setList(list.filter((_,j)=>j!==i))}>{I.trash} Revoke</button>
                </td>
              </tr>
            )) : <tr className="no-hover"><td colSpan={5} style={{textAlign:"center", padding: 22}} className="muted">No path rules — this client has no authorized secrets.</td></tr>}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function ClientSessions({ client, sessions }) {
  return (
    <div className="card">
      <div className="card-head"><h3>Sessions</h3>
        <span className="sub">{sessions.filter(s=>s.status==="active").length} active · ephemeral 5m TTL</span>
        <div className="actions"><button className="btn">Revoke all active</button></div>
      </div>
      <div className="card-body tight">
        {sessions.length ? sessions.map(s => (
          <div className="session-card" key={s.id}>
            <div>
              <div className="row" style={{marginBottom: 4}}>
                <span className="mono">{s.tokenHash}</span>
                <StatusBadge status={s.status}/>
              </div>
              <div className="meta">
                <span>created {s.createdAt}</span>
                <span>expires {s.expiresAt}</span>
                <span>last activity {s.lastActivity}</span>
                <span className="mono">{s.source}</span>
              </div>
            </div>
            <div className="row">
              <button className="btn ghost sm">Inspect</button>
              {s.status === "active" && <button className="btn sm">Revoke</button>}
            </div>
          </div>
        )) : <div className="muted" style={{padding: 22, textAlign:"center"}}>No sessions on record for this client.</div>}
      </div>
    </div>
  );
}

function ClientKeys({ client, keys }) {
  const [reveal, setReveal] = useStateC(null);
  return (
    <>
      <div className="card">
        <div className="card-head"><h3>API keys</h3>
          <span className="sub">Max 5 active. Hash-only storage — plaintext is shown once on creation.</span>
          <div className="actions"><button className="btn primary sm">{I.plus} Create API key</button></div>
        </div>
        <div className="card-body tight">
          <table className="t">
            <thead><tr><th>Prefix</th><th>UUID</th><th>Status</th><th>Created by</th><th>Created</th><th>Last used</th><th></th></tr></thead>
            <tbody>
              {keys.length ? keys.map(k => (
                <tr key={k.id} className="no-hover">
                  <td className="mono">{k.prefix}<span style={{color:"var(--text-3)"}}>{"…"}</span></td>
                  <td><Uuid value={k.id}/></td>
                  <td><StatusBadge status={k.status}/></td>
                  <td className="muted">{k.createdBy}</td>
                  <td className="muted">{k.createdAt}</td>
                  <td className="muted">{k.lastUsed}</td>
                  <td className="actions">
                    {k.status==="active" && <button className="btn sm">Revoke</button>}
                  </td>
                </tr>
              )) : <tr className="no-hover"><td colSpan={7} style={{textAlign:"center", padding:22}} className="muted">No API keys yet — create one to enable MCP pre-bound identity.</td></tr>}
            </tbody>
          </table>
        </div>
      </div>

      {reveal ? (
        <Modal title="API key created" sub="Copy this key now — it cannot be retrieved later." onClose={()=>setReveal(null)}>
          <div className="row"><span className="mono">{reveal}</span><CopyButton value={reveal}/></div>
        </Modal>
      ) : null}
    </>
  );
}

function ClientAudit({ trail, client }) {
  return (
    <div className="card">
      <div className="card-head"><h3>Audit trail</h3>
        <span className="sub">All actions performed by <code>{client.displayName}</code> or against it.</span>
        <div className="actions">
          <button className="btn ghost sm">{I.download} Export JSONL</button>
        </div>
      </div>
      <div className="card-body tight" style={{maxHeight: 520, overflow: "auto"}}>
        {trail.map((e,i)=>(
          <div className="event-row" key={i}>
            <div className="time">{e.t}</div>
            <div><StatusBadge status={e.result}/></div>
            <div className="actor mono">{e.action}</div>
            <div className="target">{e.target}</div>
            <div></div>
          </div>
        ))}
      </div>
    </div>
  );
}

window.ClientsPage = ClientsPage;
