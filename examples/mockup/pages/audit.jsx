/* global React, I, StatusBadge, Modal */
const { useState: useStateA, useMemo: useMemoA } = React;

function AuditPage({ goto }) {
  const { AUDIT } = window.AK_DATA;
  const [q, setQ] = useStateA("");
  const [result, setResult] = useStateA("all");
  const [src, setSrc] = useStateA("all");
  const [picked, setPicked] = useStateA(null);

  const filtered = AUDIT.filter(e =>
    (result==="all" || e.result===result) &&
    (src==="all" || e.source===src) &&
    (!q || (e.actor.name + " " + e.action + " " + e.target).toLowerCase().includes(q.toLowerCase()))
  );

  const sources = ["all","secret-broker","session-manager","client-admin","client-auditor"];

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Audit log</h1>
          <div className="sub">Every security-relevant action across the platform. Append-only · JSONL · forwarded to <code>client-auditor</code>.</div>
        </div>
        <div className="actions">
          <button className="btn">{I.download} Export JSONL</button>
          <button className="btn">{I.external} Stream</button>
        </div>
      </div>

      <div className="card" style={{marginBottom: 12}}>
        <div className="card-body" style={{display:"flex", gap: 12, alignItems:"center", flexWrap:"wrap"}}>
          <div className="search" style={{flex: 1, minWidth: 280}}>
            {I.search}
            <input placeholder="Filter by actor, action, target, correlation id…" value={q} onChange={e=>setQ(e.target.value)}/>
          </div>
          <div className="row" style={{gap: 6}}>
            <span className="muted" style={{fontSize:11}}>RESULT</span>
            {["all","success","denied","error"].map(k=>(
              <button key={k} className={`btn sm ${result===k?"primary":""}`} onClick={()=>setResult(k)}>{k}</button>
            ))}
          </div>
          <div className="row" style={{gap: 6}}>
            <span className="muted" style={{fontSize:11}}>SOURCE</span>
            <select className="select" style={{width: 180}} value={src} onChange={e=>setSrc(e.target.value)}>
              {sources.map(s => <option key={s} value={s}>{s}</option>)}
            </select>
          </div>
          <div className="row" style={{gap: 6}}>
            <span className="muted" style={{fontSize:11}}>WINDOW</span>
            <select className="select" style={{width: 140}}>
              <option>Last 15 min</option><option>Last hour</option><option>Last 24h</option><option>Last 7d</option>
            </select>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <h3>Events</h3>
          <span className="sub">{filtered.length} of {AUDIT.length}</span>
          <LiveBadge style={{marginLeft: 6}}>streaming · 24 / min</LiveBadge>
          <div className="actions">
            <button className="btn ghost sm">{I.refresh} Refresh</button>
          </div>
        </div>
        <div className="card-body tight">
          <div className="event-row" style={{
            background: "var(--surface-2)",
            borderBottom: "1px solid var(--border)",
            color: "var(--text-3)",
            fontSize: 10.5,
            letterSpacing: "0.06em",
            textTransform: "uppercase",
            fontWeight: 600,
            cursor: "default"
          }}>
            <div>Time (UTC)</div>
            <div>Result</div>
            <div>Actor</div>
            <div>Action · Target</div>
            <div>Correlation</div>
          </div>
          <div style={{maxHeight: 540, overflow:"auto"}}>
            {filtered.map((e,i)=>(
              <div className="event-row" key={i} onClick={()=>setPicked(e)}>
                <div className="time">{e.t}</div>
                <div><StatusBadge status={e.result}/></div>
                <div className="actor">
                  <div style={{display:"flex", alignItems:"center", gap: 8}}>
                    <span className="badge" style={{minWidth: 56, justifyContent:"center"}}>{e.actor.type}</span>
                    <span>{e.actor.name}</span>
                  </div>
                </div>
                <div className="target">
                  <span className="mono" style={{color: "var(--accent)"}}>{e.action}</span>
                  <span className="muted"> · </span>
                  <span className="mono">{e.target}</span>
                  {e.reason ? <span className="muted" style={{marginLeft: 6}}>· {e.reason}</span> : null}
                </div>
                <div className="muted code">{e.cid}</div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {picked ? <EventModal event={picked} onClose={()=>setPicked(null)}/> : null}
    </div>
  );
}

function EventModal({ event, onClose }) {
  const payload = {
    id: "550e8400-e29b-41d4-a716-446655440000",
    timestamp: "2026-05-17T10:42:03.114Z",
    schemaVersion: "1.0",
    action: event.action,
    actor: { id: event.actor.name + "-uuid", type: event.actor.type, name: event.actor.name, roles: [event.actor.role].filter(r=>r&&r!=="—") },
    target: { id: event.target.replace(/\W/g,"-"), type: event.action.startsWith("secret") ? "secret" : (event.action.startsWith("session") ? "session" : "client"), name: event.target },
    result: { status: event.result, ...(event.reason?{reason: event.reason}:{}) },
    source: { service: event.source, instance: "pod-7d8c4-x9j" },
    correlationId: event.cid,
    metadata: { environment: "production", region: "eu-west-1" },
  };
  return (
    <Modal title={`Event · ${event.action}`} sub={event.cid} width={680} onClose={onClose}
           footer={<button className="btn primary" onClick={onClose}>Done</button>}>
      <div className="grid-2">
        <div>
          <div className="muted" style={{fontSize: 11, marginBottom: 4}}>RESULT</div>
          <StatusBadge status={event.result}/>
        </div>
        <div>
          <div className="muted" style={{fontSize: 11, marginBottom: 4}}>WHEN</div>
          <div className="mono" style={{fontSize: 12}}>2026-05-17T10:42:03Z</div>
        </div>
        <div>
          <div className="muted" style={{fontSize: 11, marginBottom: 4}}>ACTOR</div>
          <div className="row">
            <span className="badge">{event.actor.type}</span>
            <span>{event.actor.name}</span>
          </div>
        </div>
        <div>
          <div className="muted" style={{fontSize: 11, marginBottom: 4}}>TARGET</div>
          <div className="mono" style={{fontSize: 12}}>{event.target}</div>
        </div>
      </div>
      <hr className="sep"/>
      <div className="muted" style={{fontSize: 11, marginBottom: 4}}>JSONL PAYLOAD</div>
      <pre style={{
        margin: 0, padding: 12, background: "var(--surface-2)",
        border: "1px solid var(--border)", borderRadius: 6,
        fontFamily: "var(--font-mono)", fontSize: 11,
        whiteSpace: "pre-wrap", wordBreak: "break-word",
        maxHeight: 280, overflow: "auto"
      }}>{JSON.stringify(payload, null, 2)}</pre>
    </Modal>
  );
}

window.AuditPage = AuditPage;
