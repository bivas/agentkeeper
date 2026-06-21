/* global React, Badge, Table, Th, Td, SystemHealth */
const { useMemo } = React;

function OverviewPage({ goto }) {
  const D = window.AK_DATA;

  const activeClients = D.CLIENTS.filter((c) => c.status === "active").length;
  const activeSessions = D.CLIENTS.reduce((sum, c) => {
    const sess = D.SESSIONS[c.id] || [];
    return sum + sess.filter((s) => s.status === "active").length;
  }, 0);
  const auditCount = D.AUDIT.length;
  const providers = D.PROVIDERS.filter((p) => p.active);
  const degraded = providers.filter((p) => p.health !== "ok").length;

  const recentAudit = useMemo(() => D.AUDIT.slice(0, 8), [D.AUDIT]);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Overview</h1>
          <div className="sub">AgentKeeper workspace summary — mock data</div>
        </div>
      </div>

      <div className="stats" style={{ marginBottom: 20 }}>
        <div className="stat" style={{ cursor: "pointer" }} onClick={() => goto("clients")}>
          <div className="label">Active clients</div>
          <div className="val">{activeClients}</div>
          <div className="delta">{D.CLIENTS.length} registered total</div>
        </div>
        <div className="stat" style={{ cursor: "pointer" }} onClick={() => goto("sessions")}>
          <div className="label">Active sessions</div>
          <div className="val">{activeSessions}</div>
          <div className="delta up">Live token sessions</div>
        </div>
        <div className="stat" style={{ cursor: "pointer" }} onClick={() => goto("audit")}>
          <div className="label">Audit events</div>
          <div className="val">{auditCount}</div>
          <div className="delta">Recent activity log</div>
        </div>
        <div className="stat" style={{ cursor: "pointer" }} onClick={() => goto("provider")}>
          <div className="label">Providers</div>
          <div className="val">{providers.length}</div>
          <div className={`delta ${degraded ? "down" : "up"}`}>
            {degraded ? `${degraded} degraded` : "All healthy"}
          </div>
        </div>
      </div>

      <div className="grid-2">
        <div className="card">
          <div className="card-head">
            <h3>System health</h3>
            <div className="actions">
              <SystemHealth />
            </div>
          </div>
          <div className="card-body">
            {D.PROVIDERS.map((p) => (
              <div key={p.id} className="row" style={{ justifyContent: "space-between", padding: "8px 0", borderBottom: "1px solid var(--border)" }}>
                <div>
                  <div style={{ fontWeight: 500, fontSize: 13 }}>{p.name}</div>
                  <div className="muted" style={{ fontSize: 11.5 }}>{p.address}</div>
                </div>
                <Badge variant={p.health === "ok" ? "ok" : "warn"} dot>
                  {p.health === "ok" ? "healthy" : "degraded"}
                </Badge>
              </div>
            ))}
          </div>
        </div>

        <div className="card">
          <div className="card-head">
            <h3>Quick links</h3>
          </div>
          <div className="card-body col">
            {[
              { id: "clients", label: "Clients", count: activeClients },
              { id: "sessions", label: "Sessions", count: activeSessions },
              { id: "secrets", label: "Secrets", count: D.SECRETS.length },
              { id: "roles", label: "Roles", count: D.ROLES.length },
              { id: "environments", label: "Environments", count: D.ENVIRONMENTS.length },
              { id: "audit", label: "Audit log", count: auditCount },
            ].map((link) => (
              <button
                key={link.id}
                type="button"
                className="btn ghost"
                style={{ justifyContent: "space-between", width: "100%" }}
                onClick={() => goto(link.id)}
              >
                <span>{link.label}</span>
                <span className="badge">{link.count}</span>
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="card" style={{ marginTop: 20 }}>
        <div className="card-head">
          <h3>Recent audit events</h3>
          <div className="actions">
            <button type="button" className="btn sm" onClick={() => goto("audit")}>
              View all
            </button>
          </div>
        </div>
        <div className="card-body tight">
          {recentAudit.map((e, i) => (
            <div
              key={i}
              className="event-row"
              onClick={() => goto("audit", { correlationId: e.cid })}
            >
              <span className="time">{e.t}</span>
              <span className="actor">{e.actor.name}</span>
              <span className="action">{e.action}</span>
              <span className="target">{e.target}</span>
              <Badge variant={e.result === "success" ? "ok" : "danger"}>{e.result}</Badge>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

window.OverviewPage = OverviewPage;
