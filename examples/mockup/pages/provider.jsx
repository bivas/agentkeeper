/* global React, I, StatusBadge, Toggle, Field, Modal */
const { useState: useStateP } = React;

function ProviderPage({ goto }) {
  const { PROVIDERS } = window.AK_DATA;
  const [selected, setSelected] = useStateP(PROVIDERS[0].id);
  const prov = PROVIDERS.find(p => p.id === selected);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Providers</h1>
          <div className="sub">Storage backends used by the broker. Each provider has its own connection, auth method, and KV mount.</div>
        </div>
        <div className="actions">
          <button className="btn">{I.refresh} Test all</button>
          <button className="btn primary">{I.plus} Add provider</button>
        </div>
      </div>

      <div className="row" style={{gap: 6, marginBottom: 16, flexWrap:"wrap"}}>
        {PROVIDERS.map(p => (
          <div key={p.id} onClick={()=>setSelected(p.id)}
               style={{
                 cursor: "pointer",
                 padding: "12px 14px", border: "1px solid var(--border)",
                 borderRadius: 8, minWidth: 240,
                 background: selected===p.id ? "var(--accent-soft)" : "var(--surface)",
                 borderColor: selected===p.id ? "var(--accent)" : "var(--border)",
                 display: "flex", alignItems:"center", gap: 12
               }}>
            <div style={{
              width: 36, height: 36, borderRadius: 8,
              display:"grid", placeItems: "center",
              background: "var(--surface-2)", border: "1px solid var(--border)",
              fontFamily: "var(--font-mono)", fontWeight: 700, fontSize: 14
            }}>{p.type === "openbao" ? "Ob" : "Fs"}</div>
            <div style={{flex: 1}}>
              <div style={{fontWeight: 600, fontSize: 13}}>{p.name}</div>
              <div className="muted mono" style={{fontSize: 11}}>{p.address}</div>
            </div>
            <div style={{display:"flex", flexDirection:"column", alignItems:"flex-end", gap: 4}}>
              <StatusBadge status={p.health}/>
              {p.active ? <span className="badge accent">in use</span> : <span className="badge">inactive</span>}
            </div>
          </div>
        ))}
      </div>

      {prov?.type === "openbao" ? <OpenBaoConfig prov={prov}/> : <FileConfig prov={prov}/>}
    </div>
  );
}

function FileConfig({ prov }) {
  return (
    <div className="grid-2">
      <div className="card">
        <div className="card-head"><h3>Filesystem provider</h3>
          <span className="sub">For development. Secrets stored on disk under a base directory.</span>
        </div>
        <div className="card-body" style={{display:"flex", flexDirection:"column", gap: 12}}>
          <Field label="Provider name">
            <input className="input" defaultValue={prov.name}/>
          </Field>
          <Field label="Base directory" hint="Mounted volume on the broker. Path-traversal is rejected.">
            <input className="input mono" defaultValue={prov.address}/>
          </Field>
          <Field label="Encryption" hint="When disabled, secrets are stored as base64 — encoding, not security.">
            <div className="row"><Toggle on={true} onChange={()=>{}}/>AES-GCM encryption at rest</div>
          </Field>
          <Field label="Encryption key file">
            <input className="input mono" defaultValue="/etc/agentkeeper/secret/encryption.key"/>
          </Field>
        </div>
      </div>
      <ProviderHealth prov={prov}/>
    </div>
  );
}

function OpenBaoConfig({ prov }) {
  const [method, setMethod] = useStateP(prov.authMethod);
  const [tls, setTls] = useStateP(true);
  const [showTest, setShowTest] = useStateP(false);

  return (
    <>
      <div className="grid-2">
        <div className="card">
          <div className="card-head">
            <h3>Connection</h3>
            <span className="sub">OpenBao KV backend</span>
            <div className="actions"><button className="btn sm" onClick={()=>setShowTest(true)}>{I.bolt} Test connection</button></div>
          </div>
          <div className="card-body" style={{display:"flex", flexDirection:"column", gap: 14}}>
            <div className="grid-2">
              <Field label="Provider name"><input className="input" defaultValue={prov.name}/></Field>
              <Field label="Environment">
                <select className="select" defaultValue="prod"><option>prod</option><option>stg</option><option>dev</option></select>
              </Field>
            </div>
            <Field label="Address" hint="OpenBao API endpoint. HTTPS strongly recommended in production.">
              <input className="input mono" defaultValue={prov.address}/>
            </Field>
            <Field label="Namespace" hint="Optional enterprise namespace. Empty disables.">
              <input className="input mono" defaultValue={prov.namespace}/>
            </Field>
            <div className="grid-3">
              <Field label="KV mount"><input className="input mono" defaultValue={prov.kvMount}/></Field>
              <Field label="KV version">
                <select className="select" defaultValue={prov.kvVersion}><option>v2</option><option>v1</option></select>
              </Field>
              <Field label="Path prefix"><input className="input mono" defaultValue={prov.pathPrefix}/></Field>
            </div>
          </div>
        </div>

        <ProviderHealth prov={prov}/>
      </div>

      <div className="card" style={{marginTop: 16}}>
        <div className="card-head"><h3>Authentication</h3>
          <span className="sub">How the broker authenticates to OpenBao. All credentials are loaded from files — never from environment or config.</span>
        </div>
        <div className="card-body" style={{display:"flex", flexDirection:"column", gap: 16}}>
          <div className="row" style={{gap: 8}}>
            {[
              ["jwt",     "JWT / OIDC", "Production-grade. Broker signs short-lived JWT with PEM key."],
              ["approle", "AppRole",    "For CI/automation — role-id + secret-id files."],
              ["token",   "Static token","Dev-only. Reads root token from a file."],
            ].map(([k,l,d]) => (
              <div key={k} onClick={()=>setMethod(k)}
                   style={{
                     flex: 1, padding: "12px 14px", borderRadius: 8,
                     border: "1px solid", cursor: "pointer",
                     borderColor: method===k ? "var(--accent)" : "var(--border)",
                     background: method===k ? "var(--accent-soft)" : "var(--surface)",
                   }}>
                <div className="row" style={{justifyContent:"space-between"}}>
                  <strong>{l}</strong>
                  {method===k ? <span className="badge accent"><span className="dot"/>active</span> : null}
                </div>
                <div className="muted" style={{fontSize: 11.5, marginTop: 4}}>{d}</div>
              </div>
            ))}
          </div>

          {method === "jwt" ? (
            <div className="grid-2" style={{gap: 14}}>
              <Field label="Mount path"><input className="input mono" defaultValue="jwt"/></Field>
              <Field label="Algorithm">
                <select className="select" defaultValue="RS256"><option>RS256</option><option>ES256</option><option>HS256</option></select>
              </Field>
              <Field label="Signing key file" hint="PEM file managed by cert-manager."><input className="input mono" defaultValue="/etc/agentkeeper/openbao/signing-key.pem"/></Field>
              <Field label="Issuer (iss)"><input className="input mono" defaultValue="agentkeeper-broker"/></Field>
              <Field label="Audience (aud)"><input className="input mono" defaultValue="openbao"/></Field>
              <Field label="Role"><input className="input mono" defaultValue="broker"/></Field>
              <Field label="Token TTL"><input className="input mono" defaultValue="5m"/></Field>
            </div>
          ) : method === "approle" ? (
            <div className="grid-2" style={{gap: 14}}>
              <Field label="Mount path"><input className="input mono" defaultValue="approle"/></Field>
              <Field label="Role-id file"><input className="input mono" defaultValue="/etc/agentkeeper/openbao/role_id"/></Field>
              <Field label="Secret-id file" span={2}><input className="input mono" defaultValue="/etc/agentkeeper/openbao/secret_id"/></Field>
            </div>
          ) : (
            <Field label="Token file" hint="Reads the OpenBao token from disk at startup.">
              <input className="input mono" defaultValue="/etc/agentkeeper/openbao/token"/>
            </Field>
          )}
        </div>
      </div>

      <div className="card" style={{marginTop: 16}}>
        <div className="card-head"><h3>TLS</h3>
          <span className="sub">Certificate verification for the OpenBao connection.</span>
        </div>
        <div className="card-body" style={{display:"flex", flexDirection:"column", gap: 14}}>
          <div className="row" style={{justifyContent:"space-between"}}>
            <div>
              <div style={{fontWeight: 600}}>Verify TLS</div>
              <div className="muted" style={{fontSize: 12}}>Disable only when testing against a self-signed dev server.</div>
            </div>
            <Toggle on={tls} onChange={setTls}/>
          </div>
          {tls && <div className="grid-3">
            <Field label="CA file"><input className="input mono" defaultValue="/etc/agentkeeper/tls/ca.crt"/></Field>
            <Field label="Client cert file"><input className="input mono" defaultValue="/etc/agentkeeper/tls/tls.crt"/></Field>
            <Field label="Client key file"><input className="input mono" defaultValue="/etc/agentkeeper/tls/tls.key"/></Field>
          </div>}
        </div>
      </div>

      <div className="card" style={{marginTop: 16}}>
        <div className="card-head"><h3>Audit correlation headers</h3>
          <span className="sub">Forwarded on every OpenBao request when a SessionContext is present (MCP mode).</span>
        </div>
        <div className="card-body" style={{display:"grid", gridTemplateColumns:"max-content 1fr", gap: "6px 14px", fontSize: 12.5}}>
          <span className="mono">X-Agentkeeper-Client-ID</span>      <span className="muted">UUID of the calling client</span>
          <span className="mono">X-Agentkeeper-Session-ID</span>     <span className="muted">Broker session UUID</span>
          <span className="mono">X-Agentkeeper-Correlation-ID</span> <span className="muted">Per-request correlation id</span>
        </div>
      </div>

      <div className="row" style={{marginTop: 16, justifyContent:"flex-end"}}>
        <button className="btn">Discard</button>
        <button className="btn primary">Save changes</button>
      </div>

      {showTest ? <TestConnModal onClose={()=>setShowTest(false)} prov={prov}/> : null}
    </>
  );
}

function ProviderHealth({ prov }) {
  return (
    <div className="card">
      <div className="card-head"><h3>Health</h3>
        <span className="sub">Live status of the provider as reported by the broker.</span>
      </div>
      <div className="card-body" style={{display:"flex", flexDirection:"column", gap: 12}}>
        <div className="provider-banner" style={{padding:"12px 14px"}}>
          <div className="logo">{prov.type==="openbao" ? "Ob" : "Fs"}</div>
          <div className="meta">
            <div className="title">{prov.name}</div>
            <div className="desc mono">{prov.address}</div>
          </div>
          <StatusBadge status={prov.health}/>
        </div>
        <dl className="kv-list">
          <dt>Initialised</dt><dd><span className="badge ok"><span className="dot"/>true</span></dd>
          <dt>Sealed</dt><dd><span className="badge ok"><span className="dot"/>false</span></dd>
          <dt>Token TTL</dt><dd className="mono">4m 12s of 5m</dd>
          <dt>Last health check</dt><dd className="mono">just now</dd>
          <dt>Reads (24h)</dt><dd className="mono">14,287</dd>
          <dt>Failed reads (24h)</dt><dd className="mono">3</dd>
          <dt>Avg latency p95</dt><dd className="mono">14 ms</dd>
        </dl>
      </div>
    </div>
  );
}

function TestConnModal({ onClose, prov }) {
  return (
    <Modal title="Test provider connection" sub={prov.address} onClose={onClose}
           footer={<><button className="btn" onClick={onClose}>Close</button><button className="btn primary">Re-run</button></>}>
      {[
        ["DNS resolution",       "ok",  "openbao.prod.internal → 10.4.18.22"],
        ["TLS handshake",        "ok",  "x509: agentkeeper-ca, valid 89d"],
        ["GET sys/health",       "ok",  "initialized=true sealed=false standby=false"],
        ["Auth login (jwt)",     "ok",  "token issued, ttl=5m, role=broker"],
        ["KV mount probe (kv)",  "ok",  "kv-v2 detected"],
        ["LIST kv/agentkeeper/", "ok",  "142 entries"],
      ].map(([k, s, msg]) => (
        <div key={k} className="row" style={{padding:"6px 0", borderBottom:"1px solid var(--border)"}}>
          <StatusBadge status={s}/>
          <span style={{fontWeight: 500}}>{k}</span>
          <span style={{flex:1}}/>
          <span className="muted mono" style={{fontSize: 11.5}}>{msg}</span>
        </div>
      ))}
    </Modal>
  );
}

window.ProviderPage = ProviderPage;
