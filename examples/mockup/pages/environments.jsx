/* global React, I, StatusBadge, Modal, Field, CopyButton, Uuid */
const { useState: useStateE, useMemo: useMemoE } = React;

const ENV_COLORS = {
  danger: { bg: "var(--danger-soft)", fg: "var(--danger)" },
  warn:   { bg: "var(--warn-soft)",   fg: "var(--warn)" },
  info:   { bg: "var(--info-soft)",   fg: "var(--info)" },
  ok:     { bg: "var(--ok-soft)",     fg: "var(--ok)" },
  accent: { bg: "var(--accent-soft)", fg: "var(--accent-strong)" },
};

function EnvironmentsPage({ goto }) {
  const D = window.AK_DATA;
  const [selected, setSelected] = useStateE(D.ENVIRONMENTS[0].id);
  const [adding, setAdding] = useStateE(false);

  const env = D.ENVIRONMENTS.find(e => e.id === selected);
  const rootRoles    = D.ROLES.filter(r => r.scope === "*");
  const scopedRoles  = env ? D.ROLES.filter(r => Array.isArray(r.scope) && r.scope.includes(env.id)) : [];
  const envProviders = env ? D.PROVIDERS.filter(p => env.providers.includes(p.id)) : [];
  const envSecrets   = env ? D.SECRETS.filter(s => env.providers.includes(s.provider)).length : 0;
  const envClients   = env ? D.CLIENTS.filter(c => c.roles.some(rn => {
    const r = D.ROLES.find(x => x.name === rn);
    return r && (r.scope === "*" || (Array.isArray(r.scope) && r.scope.includes(env.id)));
  })).length : 0;

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Environments</h1>
          <div className="sub">An environment is an isolation boundary — its own providers, its own scoped roles. Root roles cut across every environment.</div>
        </div>
        <div className="actions">
          <button className="btn primary" onClick={()=>setAdding(true)}>{I.plus} New environment</button>
        </div>
      </div>

      {/* Scoping concept first, root roles second (stacked below) */}
      <ScopingExplainer/>
      <div style={{marginTop: 16}}>
        <RootRolesCard roles={rootRoles}/>
      </div>

      {/* Per-environment configuration */}
      <div className="page-head" style={{marginTop: 24, marginBottom: 12}}>
        <div>
          <h1 style={{fontSize: 16}}>Per-environment configuration</h1>
          <div className="sub">Pick an environment to configure its providers and scoped roles.</div>
        </div>
      </div>

      {/* Environment selector cards */}
      <div className="grid-3" style={{marginBottom: 16}}>
        {D.ENVIRONMENTS.map(e => {
          const isActive = selected === e.id;
          const c = ENV_COLORS[e.color] || ENV_COLORS.accent;
          const providers = D.PROVIDERS.filter(p => e.providers.includes(p.id));
          const secrets = D.SECRETS.filter(s => e.providers.includes(s.provider)).length;
          const rcount = D.ROLES.filter(r => Array.isArray(r.scope) && r.scope.includes(e.id)).length;
          return (
            <div key={e.id} onClick={()=>setSelected(e.id)}
                 style={{
                   cursor: "pointer",
                   border: "1px solid", borderRadius: 10,
                   borderColor: isActive ? c.fg : "var(--border)",
                   background: "var(--surface)",
                   padding: 0,
                   overflow: "hidden",
                   boxShadow: isActive ? `0 0 0 3px ${c.bg}` : null,
                   transition: "all 0.1s",
                 }}>
              <div style={{
                background: c.bg, color: c.fg,
                padding: "10px 14px",
                display: "flex", alignItems: "center", gap: 10,
                borderBottom: "1px solid var(--border)",
              }}>
                <span style={{
                  width: 9, height: 9, borderRadius: 50,
                  background: c.fg, boxShadow: `0 0 0 3px ${c.bg}`
                }}/>
                <strong style={{flex: 1, fontSize: 13}}>{e.name}</strong>
                <span className="mono" style={{fontSize: 11, opacity: 0.8}}>{e.id}</span>
              </div>
              <div style={{padding: "12px 14px"}}>
                <div className="muted" style={{fontSize: 12, marginBottom: 12}}>{e.description}</div>
                <div className="grid-3" style={{gap: 8}}>
                  <EnvStat label="Providers" value={providers.length}/>
                  <EnvStat label="Roles"     value={rcount}/>
                  <EnvStat label="Secrets"   value={secrets}/>
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {/* Selected env detail */}
      <div style={{minWidth: 0}}>
        {env ? <EnvDetail env={env} scopedRoles={scopedRoles} envProviders={envProviders} envClients={envClients} envSecrets={envSecrets} goto={goto}/> : null}
      </div>

      {adding ? <NewEnvModal onClose={()=>setAdding(false)}/> : null}
    </div>
  );
}

function EnvStat({ label, value }) {
  return (
    <div style={{
      padding: "6px 8px",
      background: "var(--surface-2)",
      border: "1px solid var(--border)",
      borderRadius: 6,
      textAlign: "center",
    }}>
      <div className="muted" style={{fontSize: 10.5, letterSpacing: "0.05em", textTransform: "uppercase", fontWeight: 600}}>{label}</div>
      <div className="mono" style={{fontSize: 16, fontWeight: 600, marginTop: 2}}>{value}</div>
    </div>
  );
}

function EnvDetail({ env, scopedRoles, envProviders, envClients, envSecrets, goto }) {
  const D = window.AK_DATA;
  const c = ENV_COLORS[env.color] || ENV_COLORS.accent;
  const [editingProviders, setEditingProviders] = useStateE(false);
  const [editingRoles,     setEditingRoles]     = useStateE(false);

  return (
    <div style={{display: "grid", gridTemplateColumns: "320px minmax(0, 1fr)", gap: "var(--gap)", minWidth: 0}}>
      <div className="col">
      <div className="card">
        <div className="card-head">
          <h3>
            <span className="row">
              <span style={{width: 9, height: 9, borderRadius: 50, background: c.fg}}/>
              {env.name}
            </span>
          </h3>
          <span className="sub mono">{env.id}</span>
          <div className="actions">
            <button className="btn ghost sm">{I.edit}</button>
            {env.id !== "prod" && <button className="btn ghost sm">{I.trash}</button>}
          </div>
        </div>
        <div className="card-body">
          <dl className="kv-list">
            <dt>Description</dt><dd>{env.description}</dd>
            <dt>Providers</dt><dd>{envProviders.length}</dd>
            <dt>Clients with access</dt><dd>{envClients}</dd>
            <dt>Secrets</dt><dd>{envSecrets}</dd>
            <dt>Created</dt><dd>{env.createdAt}</dd>
          </dl>
        </div>
      </div>
      </div>

      <div className="col" style={{minWidth: 0}}>
      <div className="card">
        <div className="card-head">
          <h3>Providers</h3>
          <span className="sub">Storage backends serving this environment.</span>
          <div className="actions">
            <button className="btn sm" onClick={()=>setEditingProviders(true)}>{I.plus} Attach provider</button>
          </div>
        </div>
        <div className="card-body tight">
          {envProviders.length ? envProviders.map(p => (
            <div key={p.id} style={{
              padding: "10px 14px",
              borderBottom: "1px solid var(--border)",
              display: "flex", alignItems: "center", gap: 12,
            }}>
              <div style={{
                width: 32, height: 32, borderRadius: 6, flexShrink: 0,
                display: "grid", placeItems: "center",
                background: "var(--surface-2)", border: "1px solid var(--border)",
                fontFamily: "var(--font-mono)", fontWeight: 700, fontSize: 12,
              }}>{p.type === "openbao" ? "Ob" : "Fs"}</div>
              <div style={{flex: 1, minWidth: 0}}>
                <div style={{fontWeight: 500}}>{p.name}</div>
                <div className="muted mono" style={{
                  fontSize: 11,
                  overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap",
                }}>{p.address}</div>
              </div>
              <StatusBadge status={p.health}/>
              <button className="btn ghost sm" onClick={()=>goto("provider")} style={{flexShrink: 0}}>Configure {I.arrow}</button>
            </div>
          )) : <div className="muted" style={{padding: 22, textAlign: "center"}}>No providers attached. Secrets in this environment have no backend.</div>}
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <h3>Scoped roles</h3>
          <span className="sub">Roles that apply within <code>{env.id}</code>. Root roles are listed separately.</span>
          <div className="actions">
            <button className="btn sm" onClick={()=>setEditingRoles(true)}>{I.plus} Scope a role here</button>
          </div>
        </div>
        <div className="card-body tight">
          {scopedRoles.length ? (
            <table className="t">
              <thead><tr><th>Role</th><th>Description</th><th>Other envs</th><th></th></tr></thead>
              <tbody>
                {scopedRoles.map(r => {
                  const otherEnvs = r.scope.filter(s => s !== env.id);
                  return (
                    <tr key={r.id} className="no-hover">
                      <td>
                        <div className="row">
                          <span className="badge accent">{r.name}</span>
                          {r.builtin ? <span className="muted" style={{fontSize: 10.5}}>built-in</span> : null}
                        </div>
                      </td>
                      <td className="muted">{r.description}</td>
                      <td>
                        {otherEnvs.length ? otherEnvs.map(e => (
                          <span key={e} className="chip" style={{marginRight: 4}}>{e}</span>
                        )) : <span className="muted">—</span>}
                      </td>
                      <td className="actions">
                        <button className="btn ghost sm">Remove from {env.id}</button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          ) : <div className="muted" style={{padding: 22, textAlign: "center"}}>No roles scoped to <code>{env.id}</code> yet.</div>}
        </div>
      </div>
      </div>

      {editingProviders ? <AttachProviderModal env={env} onClose={()=>setEditingProviders(false)}/> : null}
      {editingRoles ? <ScopeRolesModal env={env} onClose={()=>setEditingRoles(false)}/> : null}
    </div>
  );
}

function RootRolesCard({ roles }) {
  const [adding, setAdding] = useStateE(false);
  return (
    <>
      <div className="card">
        <div className="card-head">
          <h3>
            <span className="row">
              <span style={{display: "flex", color: "var(--accent)"}}>{I.shield}</span>
              Root roles
            </span>
          </h3>
          <span className="sub">Cross-environment privileges. Apply to all envs, including future ones.</span>
          <div className="actions">
            <button className="btn primary sm" onClick={()=>setAdding(true)}>{I.plus} New root role</button>
          </div>
        </div>
        <div className="card-body tight">
          <div style={{
            padding: "10px 14px",
            background: "var(--accent-soft)",
            borderBottom: "1px solid var(--border)",
            color: "var(--accent-strong)",
            fontSize: 12,
            display: "flex", gap: 8, alignItems: "flex-start",
          }}>
            <span style={{display:"flex", flexShrink: 0, marginTop: 1}}>{I.shield}</span>
            <span>Root roles bypass environment scoping. Grant sparingly — typically only to break-glass admins, audit/SRE read-all, and platform operators.</span>
          </div>
          {roles.map(r => (
            <div key={r.id} style={{
              padding: "12px 14px",
              borderBottom: "1px solid var(--border)",
              display: "grid", gridTemplateColumns: "auto 1fr auto", gap: 12,
              alignItems: "center",
            }}>
              <span className="badge accent" style={{padding: "4px 10px"}}>
                <span style={{display:"flex", marginRight: 4}}>{I.shield}</span>
                {r.name}
              </span>
              <div>
                <div className="muted" style={{fontSize: 12}}>{r.description}</div>
                <div className="muted" style={{fontSize: 11, marginTop: 2}}>
                  scope: <span className="mono" style={{color: "var(--accent)"}}>*</span>
                  {r.builtin ? <span style={{marginLeft: 8}}>· built-in</span> : null}
                </div>
              </div>
              <button className="btn ghost sm">{I.edit}</button>
            </div>
          ))}
        </div>
      </div>

      {adding ? <NewRootRoleModal onClose={()=>setAdding(false)}/> : null}
    </>
  );
}

function ScopingExplainer() {
  return (
    <div className="card">
      <div className="card-head"><h3>How scoping works</h3></div>
      <div className="card-body" style={{fontSize: 12.5, display: "flex", flexDirection: "column", gap: 10}}>
        <Step n={1} title="Scoped roles">
          A role with <code>scope: ["prod"]</code> can only authorize requests against <strong>prod</strong>'s providers. It is invisible in <code>stg</code> and <code>dev</code>.
        </Step>
        <Step n={2} title="Root roles">
          <code>scope: <span style={{color:"var(--accent)"}}>*</span></code> applies everywhere. The broker evaluates root roles before scoped roles and short-circuits the env check.
        </Step>
        <Step n={3} title="Path rules still apply">
          Scope only decides <em>which environments</em> a role can act in. The client still needs a matching path rule on the secret.
        </Step>
      </div>
    </div>
  );
}

function Step({ n, title, children }) {
  return (
    <div className="row" style={{alignItems: "flex-start", gap: 12}}>
      <div style={{
        width: 22, height: 22, borderRadius: 50,
        background: "var(--accent-soft)", color: "var(--accent-strong)",
        display: "grid", placeItems: "center", flexShrink: 0,
        fontFamily: "var(--font-mono)", fontSize: 11, fontWeight: 700,
      }}>{n}</div>
      <div>
        <div style={{fontWeight: 600, marginBottom: 2}}>{title}</div>
        <div className="muted">{children}</div>
      </div>
    </div>
  );
}

function NewEnvModal({ onClose }) {
  const [color, setColor] = useStateE("info");
  return (
    <Modal title="New environment" sub="Environments isolate providers and role scopes. Naming convention: short lowercase."
           onClose={onClose}
           footer={<>
             <button className="btn" onClick={onClose}>Cancel</button>
             <button className="btn primary" onClick={onClose}>Create environment</button>
           </>}>
      <div className="grid-2">
        <Field label="ID" hint="Used in path-rule matching and audit logs.">
          <input className="input mono" placeholder="e.g. canary"/>
        </Field>
        <Field label="Display name">
          <input className="input" placeholder="e.g. Canary"/>
        </Field>
      </div>
      <Field label="Description">
        <textarea className="textarea" placeholder="What this environment is used for."/>
      </Field>
      <Field label="Accent">
        <div className="row" style={{gap: 8}}>
          {Object.keys(ENV_COLORS).map(k => {
            const c = ENV_COLORS[k];
            return (
              <div key={k} onClick={()=>setColor(k)} style={{
                width: 30, height: 30, borderRadius: 8,
                background: c.bg, border: `2px solid ${color===k ? c.fg : "transparent"}`,
                display: "grid", placeItems: "center", cursor: "pointer",
              }}>
                <span style={{width: 12, height: 12, borderRadius: 50, background: c.fg}}/>
              </div>
            );
          })}
        </div>
      </Field>
    </Modal>
  );
}

function NewRootRoleModal({ onClose }) {
  return (
    <Modal title="New root role" sub="Root roles cut across every environment. Use sparingly."
           onClose={onClose}
           footer={<>
             <button className="btn" onClick={onClose}>Cancel</button>
             <button className="btn primary" onClick={onClose}>Create root role</button>
           </>}>
      <div className="card" style={{
        background: "var(--accent-soft)", border: 0,
        padding: "10px 14px", color: "var(--accent-strong)",
        fontSize: 12, display: "flex", gap: 8, alignItems: "flex-start",
      }}>
        <span style={{display: "flex"}}>{I.shield}</span>
        <span>This role will be able to act in every existing environment <strong>and any future environment</strong>. Make sure that's what you want.</span>
      </div>
      <Field label="Name"><input className="input mono" placeholder="e.g. read-all"/></Field>
      <Field label="Description"><textarea className="textarea"/></Field>
    </Modal>
  );
}

function AttachProviderModal({ env, onClose }) {
  const { PROVIDERS } = window.AK_DATA;
  const available = PROVIDERS.filter(p => !env.providers.includes(p.id));
  return (
    <Modal title={`Attach a provider to ${env.name}`} sub="Providers can serve more than one environment, but most teams keep them 1:1."
           onClose={onClose}
           footer={<><button className="btn" onClick={onClose}>Cancel</button><button className="btn primary" onClick={onClose}>Attach</button></>}>
      {available.length ? available.map(p => (
        <label key={p.id} style={{
          display: "flex", alignItems: "center", gap: 12,
          padding: "10px 12px", border: "1px solid var(--border)", borderRadius: 6,
          cursor: "pointer",
        }}>
          <input type="checkbox"/>
          <div style={{flex: 1}}>
            <div style={{fontWeight: 500}}>{p.name}</div>
            <div className="muted mono" style={{fontSize: 11}}>{p.address}</div>
          </div>
          <StatusBadge status={p.health}/>
        </label>
      )) : <div className="muted">All providers are already attached to this environment.</div>}
    </Modal>
  );
}

function ScopeRolesModal({ env, onClose }) {
  const { ROLES } = window.AK_DATA;
  const candidates = ROLES.filter(r => r.scope !== "*" && !(Array.isArray(r.scope) && r.scope.includes(env.id)));
  return (
    <Modal title={`Scope roles to ${env.name}`} sub="Allow these roles to operate inside this environment."
           onClose={onClose}
           footer={<><button className="btn" onClick={onClose}>Cancel</button><button className="btn primary" onClick={onClose}>Add scope</button></>}>
      {candidates.length ? candidates.map(r => (
        <label key={r.id} style={{
          display: "flex", alignItems: "center", gap: 12,
          padding: "10px 12px", border: "1px solid var(--border)", borderRadius: 6,
          cursor: "pointer",
        }}>
          <input type="checkbox"/>
          <div style={{flex: 1}}>
            <div className="row">
              <span className="badge accent">{r.name}</span>
              {r.builtin ? <span className="muted" style={{fontSize: 10.5}}>built-in</span> : null}
            </div>
            <div className="muted" style={{fontSize: 11, marginTop: 4}}>{r.description}</div>
          </div>
          <div className="muted" style={{fontSize: 11}}>
            current: {r.scope.length ? r.scope.map(s => <span key={s} className="chip" style={{marginRight: 4}}>{s}</span>) : "—"}
          </div>
        </label>
      )) : <div className="muted">No roles available to scope to this environment.</div>}
    </Modal>
  );
}

window.EnvironmentsPage = EnvironmentsPage;
