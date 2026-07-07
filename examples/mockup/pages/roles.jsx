/* global React, I, StatusBadge, Modal, Field */
const { useState: useStateR } = React;

function RolesPage({ goto }) {
  const { ROLES, CLIENTS, SECRETS } = window.AK_DATA;
  const [adding, setAdding] = useStateR(false);
  const [edit, setEdit] = useStateR(null);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Roles</h1>
          <div className="sub">Named capabilities assigned to clients. Roles also gate secret reads via per-secret ACLs.</div>
        </div>
        <div className="actions">
          <button className="btn primary" onClick={()=>setAdding(true)}>{I.plus} New role</button>
        </div>
      </div>

      <div className="card">
        <div className="card-body tight">
          <table className="t">
            <thead><tr><th>Name</th><th>Description</th><th>Scope</th><th style={{textAlign:"right"}}>Clients</th><th style={{textAlign:"right"}}>Secrets allowed</th><th></th></tr></thead>
            <tbody>
              {ROLES.map(r => {
                const clients = CLIENTS.filter(c => c.roles.includes(r.name)).length;
                const secrets = SECRETS.filter(s => s.allow[r.name]).length;
                const isRoot = r.scope === "*";
                return (
                  <tr key={r.id} onClick={()=>setEdit(r)}>
                    <td>
                      <div className="row">
                        <span className={`badge ${isRoot ? "accent" : ""}`}>
                          {isRoot ? <span style={{display:"flex", marginRight: 4}}>{I.shield}</span> : null}
                          {r.name}
                        </span>
                        {r.builtin ? <span className="muted" style={{fontSize:10.5}}>built-in</span> : null}
                      </div>
                    </td>
                    <td className="muted">{r.description}</td>
                    <td>
                      {isRoot ? (
                        <span className="badge accent">root · <span className="mono">*</span></span>
                      ) : (
                        <span style={{display: "flex", gap: 4, flexWrap:"wrap"}}>
                          {r.scope.map(s => <span key={s} className="chip">{s}</span>)}
                        </span>
                      )}
                    </td>
                    <td className="num mono">{clients}</td>
                    <td className="num mono">{secrets}</td>
                    <td className="actions"><span className="muted">{I.caret_r}</span></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {adding ? <RoleModal onClose={()=>setAdding(false)}/> : null}
      {edit   ? <RoleModal role={edit} onClose={()=>setEdit(null)}/> : null}
    </div>
  );
}

function RoleModal({ role, onClose }) {
  const { CLIENTS, SECRETS, ENVIRONMENTS } = window.AK_DATA;
  const clients = role ? CLIENTS.filter(c => c.roles.includes(role.name)) : [];
  const secrets = role ? SECRETS.filter(s => s.allow[role.name]) : [];
  const [scope, setScope] = useStateR(role ? (role.scope === "*" ? "*" : new Set(role.scope)) : new Set());
  const isRoot = scope === "*";
  const toggleEnv = id => {
    if (isRoot) return;
    const n = new Set(scope); n.has(id) ? n.delete(id) : n.add(id); setScope(n);
  };
  return (
    <Modal title={role ? `Role: ${role.name}` : "Create a role"}
           sub={role ? role.description : "Lower-cased name, 1–64 chars. Roles can also be granted ACLs on individual secrets."}
           width={640}
           onClose={onClose}
           footer={<>
             {role && !role.builtin ? <button className="btn danger">Delete role</button> : null}
             <div style={{flex:1}}/>
             <button className="btn" onClick={onClose}>Close</button>
             <button className="btn primary" onClick={onClose}>{role ? "Save changes" : "Create role"}</button>
           </>}>
      <div className="grid-2">
        <Field label="Name"><input className="input mono" defaultValue={role?.name} placeholder="e.g. payments-svc" disabled={role?.builtin}/></Field>
        <Field label="Created"><input className="input" defaultValue={role?.created || "—"} disabled/></Field>
      </div>
      <Field label="Description">
        <textarea className="textarea" defaultValue={role?.description}/>
      </Field>
      <Field label="Scope" hint="Which environments this role applies to. Root scope means every environment, including future ones.">
        <div className="col" style={{gap: 8}}>
          <label style={{
            display: "flex", alignItems: "center", gap: 10,
            padding: "10px 12px",
            border: `1px solid ${isRoot ? "var(--accent)" : "var(--border)"}`,
            background: isRoot ? "var(--accent-soft)" : "var(--surface)",
            borderRadius: 6, cursor: "pointer",
          }} onClick={()=>setScope(isRoot ? new Set() : "*")}>
            <span style={{display: "flex", color: "var(--accent)"}}>{I.shield}</span>
            <div style={{flex: 1}}>
              <div style={{fontWeight: 600}}>Root role</div>
              <div className="muted" style={{fontSize: 11}}>Applies to every environment (<span className="mono">scope: *</span>). Cross-env read/write.</div>
            </div>
            <div className={`checkbox ${isRoot?"on":""}`} style={{
              width: 18, height: 18, borderRadius: 4,
              border: `1.5px solid ${isRoot?"var(--accent)":"var(--border-strong)"}`,
              background: isRoot ? "var(--accent)" : "transparent",
              display: "grid", placeItems: "center", color: "white",
            }}>{isRoot ? I.check : null}</div>
          </label>
          {!isRoot && (
            <div style={{padding: "4px 0"}}>
              <div className="muted" style={{fontSize: 11, marginBottom: 6}}>Or scope to specific environments:</div>
              <div className="row" style={{gap: 6, flexWrap: "wrap"}}>
                {ENVIRONMENTS.map(e => {
                  const on = scope.has(e.id);
                  return (
                    <button key={e.id} onClick={()=>toggleEnv(e.id)}
                            className={`chip`}
                            style={{
                              cursor: "pointer",
                              background: on ? "var(--accent-soft)" : undefined,
                              color: on ? "var(--accent-strong)" : undefined,
                              borderColor: on ? "var(--accent)" : undefined,
                            }}>
                      {on ? "✓ " : ""}{e.id}
                    </button>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </Field>
      {role ? (
        <>
          <Field label={`Clients assigned (${clients.length})`}>
            <div style={{display:"flex", flexWrap:"wrap", gap:6, padding: 10, background:"var(--surface-2)", borderRadius: 6, border:"1px solid var(--border)"}}>
              {clients.length ? clients.map(c => <span className="chip" key={c.id}>{c.displayName}</span>) : <span className="muted">No clients assigned.</span>}
            </div>
          </Field>
          <Field label={`Secrets ACL grants (${secrets.length})`}>
            <div style={{display:"flex", flexWrap:"wrap", gap:6, padding: 10, background:"var(--surface-2)", borderRadius: 6, border:"1px solid var(--border)"}}>
              {secrets.length ? secrets.map(s => <span className="chip mono" key={s.path}>{s.path}</span>) : <span className="muted">No secret ACLs grant access to this role.</span>}
            </div>
          </Field>
        </>
      ) : null}
    </Modal>
  );
}

window.RolesPage = RolesPage;
