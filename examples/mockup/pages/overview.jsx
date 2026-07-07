/* global React, I, Spark, StatusBadge, Avatar, Uuid */
const { useState: useStateO, useMemo: useMemoO } = React;

function OverviewPage({ goto }) {
  const { CLIENTS, AUDIT, SECRETS, ROLES, PROVIDERS } = window.AK_DATA;
  const active = CLIENTS.filter(c => c.status === "active").length;
  const liveSess = CLIENTS.reduce((a,c)=>a+c.sessions,0);
  const denies = AUDIT.filter(a=>a.result==="denied"||a.result==="error").length;
  const sparkA = [12,18,14,17,22,19,28,24,26,31,29,36,40,38,43];
  const sparkB = [4,3,5,4,6,3,4,5,4,7,5,6,4,5,8];
  const sparkC = [2,1,0,1,1,0,2,1,1,3,1,2,1,0,1];
  const sparkD = [60,62,64,66,67,67,69,71,70,72,74,75,75,76,78];

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Overview</h1>
          <div className="sub">Live state of the secrets broker for <code>prod / paperclip-co</code>. Last refresh: just now.</div>
        </div>
        <div className="actions">
          <button className="btn"><span style={{display:"flex"}}>{I.refresh}</span> Refresh</button>
          <button className="btn primary" onClick={() => goto("clients")}><span style={{display:"flex"}}>{I.plus}</span> Add client</button>
        </div>
      </div>

      <div className="stats">
        <Stat label="Active clients" value={active} delta="+2 this week" trend="up" spark={sparkA}/>
        <Stat label="Live sessions"  value={liveSess} delta="+5 vs 1h ago" trend="up" spark={sparkB}/>
        <Stat label="Secrets under management" value={SECRETS.length} delta="3 rotated today" spark={sparkD}/>
        <Stat label="Denied/error events (24h)" value={denies + 4} delta="−18% vs yesterday" trend="down" spark={sparkC}/>
      </div>

      <div className="grid-2" style={{ marginTop: 16 }}>
        <LiveTail initial={AUDIT} goto={goto}/>

        <div className="card">
          <div className="card-head">
            <h3>Providers</h3>
            <span className="sub">{PROVIDERS.length} configured</span>
            <div className="actions">
              <button className="btn ghost sm" onClick={() => goto("provider")}>Manage {I.arrow}</button>
            </div>
          </div>
          <div className="card-body tight">
            {PROVIDERS.map(p => (
              <div key={p.id} style={{display:"grid", gridTemplateColumns:"40px 1fr auto", gap: 12, padding: "12px 14px", borderBottom: "1px solid var(--border)", alignItems:"center"}}>
                <div className="provider-banner" style={{padding:0, border:0, background:"transparent"}}>
                  <div className="logo" style={{width: 36, height: 36, fontSize: 13}}>{p.type === "openbao" ? "Ob" : "Fs"}</div>
                </div>
                <div>
                  <div style={{fontWeight: 600}}>{p.name}</div>
                  <div className="muted mono" style={{fontSize: 11}}>{p.address}</div>
                </div>
                <div style={{display:"flex", gap:8, alignItems:"center"}}>
                  <span className="badge">{p.secrets} secrets</span>
                  <StatusBadge status={p.health}/>
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      <div className="grid-2" style={{ marginTop: 16 }}>
        <div className="card">
          <div className="card-head"><h3>Most-accessed secrets · last 24h</h3></div>
          <div className="card-body tight">
            <table className="t">
              <thead><tr><th>Path</th><th>Provider</th><th style={{textAlign:"right"}}>Reads</th><th style={{textAlign:"right"}}>Last access</th></tr></thead>
              <tbody>
                {[
                  ["ai/anthropic-key","openbao-prod", 4187, "2s ago"],
                  ["shared/redis-url","openbao-prod", 3801, "5s ago"],
                  ["payments/stripe-secret","openbao-prod", 2244, "11s ago"],
                  ["ai/openai-key","openbao-prod", 2102, "1m ago"],
                  ["shared/postgres-readonly","openbao-prod", 988, "3m ago"],
                  ["checkout/sendgrid-api","openbao-prod", 412, "8m ago"],
                ].map(r => (
                  <tr key={r[0]} className="no-hover">
                    <td><span className="mono">{r[0]}</span></td>
                    <td><span className="muted mono">{r[1]}</span></td>
                    <td className="num mono">{r[2].toLocaleString()}</td>
                    <td className="num muted">{r[3]}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <div className="card">
          <div className="card-head"><h3>Top clients by request rate</h3></div>
          <div className="card-body tight">
            <table className="t">
              <thead><tr><th>Client</th><th>Roles</th><th style={{textAlign:"right"}}>req/min</th><th style={{textAlign:"right"}}></th></tr></thead>
              <tbody>
                {[
                  ["claude-agent-eu", ["reader"], 244],
                  ["payments-svc",    ["payments-svc","reader"], 198],
                  ["checkout-orchestrator", ["writer","reader"], 132],
                  ["analytics-etl",   ["reader"], 88],
                  ["orders-worker",   ["reader"], 41],
                ].map(r => (
                  <tr key={r[0]} className="no-hover">
                    <td style={{display:"flex", alignItems:"center", gap: 8}}>
                      <Avatar name={r[0]} size={22}/>
                      <span style={{fontWeight: 500}}>{r[0]}</span>
                    </td>
                    <td>{r[1].map(x => <span className="chip" key={x} style={{marginRight: 4}}>{x}</span>)}</td>
                    <td className="num mono">{r[2]}</td>
                    <td style={{paddingLeft: 12}}>
                      <div style={{width: 120, height: 18}}>
                        <Spark data={[r[2]*0.6, r[2]*0.8, r[2]*0.7, r[2]*0.9, r[2], r[2]*0.95, r[2]*1.08]}/>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  );
}

function LiveTail({ initial, goto }) {
  // pool of synthetic events to feed the stream
  const POOL = [
    { result: "success", action: "secret.read",      actor: { name: "claude-agent-eu" },     target: "ai/anthropic-key" },
    { result: "success", action: "secret.read",      actor: { name: "payments-svc" },        target: "payments/stripe-secret" },
    { result: "success", action: "session.validate", actor: { name: "checkout-orch." },      target: "session/44a8c…b1d0" },
    { result: "success", action: "secret.read",      actor: { name: "orders-worker" },       target: "shared/redis-url" },
    { result: "denied",  action: "authz.evaluate",   actor: { name: "llm-helpdesk-bot" },    target: "ops/github-pat",        reason: "no matching path rule" },
    { result: "success", action: "secret.read",      actor: { name: "analytics-etl" },       target: "analytics/bigquery-sa" },
    { result: "success", action: "session.create",   actor: { name: "payments-svc" },        target: "session/1c20a…ee92" },
    { result: "success", action: "secret.read",      actor: { name: "claude-agent-eu" },     target: "ai/openai-key" },
    { result: "success", action: "secret.read",      actor: { name: "ci-deploy" },           target: "ops/ssh-deploy-key" },
    { result: "error",   action: "session.validate", actor: { name: "unknown" },             target: "session/—",             reason: "token not found" },
  ];

  const [streaming, setStreaming] = useStateO(true);
  const [events, setEvents]       = useStateO(() => initial.slice(0, 9));
  const [buffered, setBuffered]   = useStateO(0);

  // Event stream — every 2.6s a new event arrives.
  React.useEffect(() => {
    const t = setInterval(() => {
      if (streaming) {
        setEvents(es => {
          const next = POOL[Math.floor(Math.random()*POOL.length)];
          const now = new Date();
          const t = `${String(now.getHours()).padStart(2,"0")}:${String(now.getMinutes()).padStart(2,"0")}:${String(now.getSeconds()).padStart(2,"0")}`;
          const cid = "req-" + Math.random().toString(16).slice(2,7);
          return [{ ...next, t, cid }, ...es].slice(0, 20);
        });
      } else {
        setBuffered(b => b + 1);
      }
    }, 2600);
    return () => clearInterval(t);
  }, [streaming]);

  const togglePause = () => {
    if (!streaming) {
      setEvents(es => {
        const inject = [];
        for (let i = 0; i < Math.min(buffered, 6); i++) {
          const e = POOL[Math.floor(Math.random()*POOL.length)];
          const now = new Date(Date.now() - i*1000);
          const t = `${String(now.getHours()).padStart(2,"0")}:${String(now.getMinutes()).padStart(2,"0")}:${String(now.getSeconds()).padStart(2,"0")}`;
          inject.push({ ...e, t, cid: "req-" + Math.random().toString(16).slice(2,7) });
        }
        return [...inject, ...es].slice(0, 20);
      });
      setBuffered(0);
    }
    setStreaming(s => !s);
  };

  return (
    <div className="card">
      <div className="card-head">
        <h3>Recent audit events</h3>
        <LiveBadge
          active={streaming}
          tone={streaming ? "accent" : "warn"}
          onClick={togglePause}
          title={streaming ? "Click to pause live tail" : "Click to resume live stream"}
          style={{marginLeft: 6}}
        >
          {streaming ? "streaming" : `paused${buffered ? ` · ${buffered} buffered` : ""}`}
        </LiveBadge>
        <div className="actions">
          <button className="btn ghost sm" onClick={() => goto("audit")}>View all {I.arrow}</button>
        </div>
      </div>
      <div className="card-body tight" style={{maxHeight: 360, overflow: "auto"}}>
        {events.map((e,i)=>(
          <div className="event-row" key={(e.cid || "i")+ "-" + i}
               style={i === 0 && streaming ? { animation: "tailIn 0.4s ease-out" } : null}>
            <div className="time">{e.t}</div>
            <div><StatusBadge status={e.result}/></div>
            <div className="actor">{e.actor.name}</div>
            <div className="target">{e.action} <span className="muted">·</span> {e.target}
              {e.reason ? <span className="muted" style={{marginLeft: 6}}>· {e.reason}</span> : null}
            </div>
            <div className="muted code">{e.cid}</div>
          </div>
        ))}
      </div>
    </div>
  );
}

function Stat({ label, value, delta, trend, spark }) {
  return (
    <div className="stat">
      <div className="label">{label}</div>
      <div className="val">{typeof value==="number" ? value.toLocaleString() : value}</div>
      <div className={`delta ${trend||""}`}>{delta}</div>
      <Spark data={spark}/>
    </div>
  );
}

window.OverviewPage = OverviewPage;
