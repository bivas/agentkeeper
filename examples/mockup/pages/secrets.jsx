/* global React, I, StatusBadge, Modal, Field, CopyButton */
const { useState: useStateS, useMemo: useMemoS } = React;

function SecretsPage({ goto }) {
  const { SECRETS, PROVIDERS, ROLES } = window.AK_DATA;
  const [provider, setProvider] = useStateS(PROVIDERS[0].id);
  const [q, setQ] = useStateS("");
  const [selectedPath, setSelectedPath] = useStateS(SECRETS[0].path);
  const [edit, setEdit] = useStateS(null);
  const [adding, setAdding] = useStateS(false);

  const inProvider = SECRETS.filter(s => s.provider === provider);
  const filtered   = inProvider.filter(s => !q || s.path.toLowerCase().includes(q.toLowerCase()));

  // Build a folder tree from paths
  const tree = useMemoS(() => buildTree(filtered.map(s => s.path)), [filtered, q]);

  const cur = SECRETS.find(s => s.path === selectedPath && s.provider === provider) || inProvider[0];

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Secrets</h1>
          <div className="sub">Logical secret paths and the role-based ACL that gates access. Backend storage is hidden behind providers.</div>
        </div>
        <div className="actions">
          <button className="btn">{I.upload} Import</button>
          <button className="btn primary" onClick={()=>setAdding(true)}>{I.plus} New secret</button>
        </div>
      </div>

      <div className="row" style={{marginBottom: 12}}>
        <div className="row" style={{gap: 6}}>
          {PROVIDERS.map(p => (
            <button key={p.id} className={`btn sm ${provider===p.id?"primary":""}`} onClick={()=>setProvider(p.id)}>
              {p.type === "openbao" ? "Ob" : "Fs"}&nbsp;&nbsp;{p.name}
              <span className="muted mono" style={{marginLeft: 4}}>{SECRETS.filter(s=>s.provider===p.id).length}</span>
            </button>
          ))}
        </div>
        <div className="search" style={{width: 280, marginLeft: 12}}>
          {I.search}
          <input placeholder="Filter paths…" value={q} onChange={e=>setQ(e.target.value)}/>
        </div>
        <div style={{flex:1}}/>
        <span className="muted" style={{fontSize: 11.5}}>{filtered.length} secrets</span>
      </div>

      <div className="detail-grid">
        <div className="card" style={{maxHeight: 580, overflow:"hidden", display:"flex", flexDirection:"column"}}>
          <div className="card-head"><h3>Paths</h3><span className="sub mono">{provider}</span></div>
          <div className="card-body tight" style={{overflow:"auto", padding: 8}}>
            <Tree node={tree} depth={0} selected={selectedPath} onSelect={setSelectedPath}/>
          </div>
        </div>

        {cur ? <SecretDetail secret={cur} onEdit={()=>setEdit(cur)} /> : <div className="muted">No secret selected.</div>}
      </div>

      {edit ? <EditSecretModal secret={edit} onClose={()=>setEdit(null)}/> : null}
      {adding ? <EditSecretModal isNew onClose={()=>setAdding(false)}/> : null}
    </div>
  );
}

function buildTree(paths) {
  const root = { name: "", children: {}, isFile: false, count: 0 };
  for (const p of paths) {
    const parts = p.split("/");
    let cur = root;
    cur.count += 1;
    parts.forEach((seg, i) => {
      if (!cur.children[seg]) cur.children[seg] = { name: seg, children: {}, isFile: false, count: 0, path: parts.slice(0, i+1).join("/") };
      cur = cur.children[seg];
      cur.count += 1;
      if (i === parts.length - 1) cur.isFile = true;
    });
  }
  return root;
}

function Tree({ node, depth, selected, onSelect }) {
  const entries = Object.values(node.children).sort((a,b)=>{
    if (a.isFile !== b.isFile) return a.isFile ? 1 : -1;
    return a.name.localeCompare(b.name);
  });
  return (
    <div className="tree">
      {entries.map(c => (
        <TreeNode key={c.path} node={c} depth={depth} selected={selected} onSelect={onSelect}/>
      ))}
    </div>
  );
}
function TreeNode({ node, depth, selected, onSelect }) {
  const [open, setOpen] = useStateS(true);
  const isFolder = Object.keys(node.children).length > 0;
  const isActive = selected === node.path && node.isFile;
  return (
    <>
      <div className={`tree-row ${isActive?"active":""}`}
           onClick={() => node.isFile ? onSelect(node.path) : setOpen(!open)}
           style={{paddingLeft: 8 + depth*14}}>
        <span style={{display:"flex", color: "var(--text-3)"}}>
          {isFolder ? (open ? I.caret : I.caret_r) : <span style={{width:16}}/>}
        </span>
        <span style={{display:"flex", color: node.isFile ? "var(--accent)" : "var(--text-3)"}}>
          {node.isFile ? I.file : I.folder}
        </span>
        <span className="name">{node.name}</span>
        {!node.isFile ? <span className="count">{node.count}</span> : null}
      </div>
      {isFolder && open ? <Tree node={node} depth={depth+1} selected={selected} onSelect={onSelect}/> : null}
    </>
  );
}

function SecretDetail({ secret, onEdit }) {
  const { ROLES, CLIENTS } = window.AK_DATA;
  const [reveal, setReveal] = useStateS(false);
  const allowedClients = CLIENTS.filter(c => c.roles.some(r => secret.allow[r]));
  return (
    <div className="col">
      <div className="card">
        <div className="card-head">
          <div style={{display:"flex", flexDirection:"column"}}>
            <h3 className="mono" style={{fontSize: 14}}>{secret.path}</h3>
            <div className="sub">version {secret.version} · updated {secret.updatedAt} · rotated {secret.rotated}</div>
          </div>
          <div className="actions">
            <button className="btn ghost sm">{I.copy}</button>
            <button className="btn sm" onClick={onEdit}>{I.edit} Edit</button>
            <button className="btn primary sm">{I.refresh} Rotate</button>
          </div>
        </div>
        <div className="card-body">
          <Field label="Value" hint="Stored AES-GCM encrypted at rest. Backend path is hidden from clients.">
            <div className="row">
              <input className="input mono"
                     value={reveal ? "sk_live_51JxX2hQz9qz0K5pV2Bzl3kAj7mNqQp8wRrYsVtBuCcDdEeFfGgHhIiJjK" : "••••••••••••••••••••••••••••••••••••••••••"}
                     readOnly/>
              <button className="icon-btn" onClick={()=>setReveal(!reveal)} title="reveal">{reveal ? I.eye_off : I.eye}</button>
              <CopyButton value="sk_live_51JxX2hQz9qz0K5pV2Bzl3kAj7mNqQp8wRrYsVtBuCcDdEeFfGgHhIiJjK"/>
            </div>
          </Field>
        </div>
      </div>

      <RoleACL secret={secret}/>

      <div className="card">
        <div className="card-head"><h3>Clients with effective access</h3>
          <span className="sub">{allowedClients.length} clients via roles + path rules</span></div>
        <div className="card-body tight">
          <table className="t">
            <thead><tr><th>Client</th><th>Granted via</th><th>Last read</th></tr></thead>
            <tbody>
              {allowedClients.length ? allowedClients.map(c => (
                <tr key={c.id} className="no-hover">
                  <td>{c.displayName}</td>
                  <td>{c.roles.filter(r=>secret.allow[r]).map(r=><span key={r} className="chip" style={{marginRight: 4}}>{r}</span>)}</td>
                  <td className="muted">{c.lastSeen}</td>
                </tr>
              )) : <tr className="no-hover"><td colSpan={3} style={{textAlign:"center", padding: 16}} className="muted">No clients can currently read this secret.</td></tr>}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

function RoleACL({ secret }) {
  const { ROLES } = window.AK_DATA;
  const [acl, setAcl] = useStateS(secret.allow);
  const toggle = role => setAcl({ ...acl, [role]: !acl[role] });
  return (
    <div className="card">
      <div className="card-head"><h3>Role ACL</h3>
        <span className="sub">Read access — checked roles can <code>GET</code> this secret.</span>
      </div>
      <div className="card-body tight">
        <div className="matrix" style={{"--cols": 1}}>
          <div className="matrix-row head">
            <div className="matrix-cell">Role</div>
            <div className="matrix-cell">Allow read</div>
          </div>
          {ROLES.map(r => (
            <div className="matrix-row" key={r.id}>
              <div className="matrix-cell">
                <span className={`badge ${acl[r.name] ? "accent" : ""}`}>{r.name}</span>
                <span className="muted" style={{fontSize: 11}}>{r.description}</span>
              </div>
              <div className="matrix-cell">
                <div className={`checkbox ${acl[r.name] ? "on" : ""}`} onClick={()=>toggle(r.name)}>
                  {acl[r.name] ? I.check : null}
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function EditSecretModal({ secret, isNew, onClose }) {
  const { PROVIDERS, ROLES } = window.AK_DATA;
  return (
    <Modal title={isNew ? "New secret" : `Edit ${secret.path}`}
           sub={isNew ? "Add a logical secret to a provider and configure who can read it." : "Update metadata, value, and ACLs."}
           width={620}
           onClose={onClose}
           footer={<>
             <button className="btn" onClick={onClose}>Cancel</button>
             <button className="btn primary" onClick={onClose}>{isNew ? "Create secret" : "Save changes"}</button>
           </>}>
      <div className="grid-2">
        <Field label="Logical path"><input className="input mono" defaultValue={secret?.path} placeholder="payments/stripe-secret"/></Field>
        <Field label="Provider">
          <select className="select" defaultValue={secret?.provider}>
            {PROVIDERS.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </Field>
      </div>
      <Field label="Secret value" hint="Will be encrypted at rest using the provider's configured key.">
        <textarea className="textarea mono" placeholder="paste plaintext value here"/>
      </Field>
      <Field label="Role ACL">
        <div className="row" style={{flexWrap:"wrap", gap:6}}>
          {ROLES.map(r => {
            const on = secret?.allow?.[r.name] ?? false;
            return <span key={r.id} className="chip"
                         style={{cursor:"pointer", background: on ? "var(--accent-soft)" : undefined,
                                 color: on ? "var(--accent-strong)" : undefined,
                                 borderColor: on ? "var(--accent)" : undefined}}>
              {on ? "✓ " : ""}{r.name}
            </span>;
          })}
        </div>
      </Field>
    </Modal>
  );
}

window.SecretsPage = SecretsPage;
