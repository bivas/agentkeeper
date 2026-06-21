/* global React, Badge, Drawer, TypedConfirm */
const { useState, useEffect, useMemo, useCallback } = React;

const STATUS_ORDER = ["active", "expired", "revoked"];
const POLL_OPTIONS = [
  { label: "Off", ms: 0 },
  { label: "2s", ms: 2000 },
  { label: "5s", ms: 5000 },
  { label: "10s", ms: 10000 },
];

function statusVariant(status) {
  const map = { active: "ok", expired: "warn", revoked: "danger" };
  return map[status] || "info";
}

function cloneSessions(source) {
  const out = {};
  Object.keys(source).forEach((clientId) => {
    out[clientId] = source[clientId].map((s) => ({ ...s }));
  });
  return out;
}

function SessionsPage({ goto, route }) {
  const D = window.AK_DATA;
  const [sessions, setSessions] = useState(() => cloneSessions(D.SESSIONS));
  const [pollMs, setPollMs] = useState(0);
  const [lastRefresh, setLastRefresh] = useState(() => new Date());
  const [drawerSession, setDrawerSession] = useState(null);
  const [drawerClient, setDrawerClient] = useState(null);
  const [revokeClientOpen, setRevokeClientOpen] = useState(null);

  useEffect(() => {
    if (!pollMs) return undefined;
    const id = setInterval(() => setLastRefresh(new Date()), pollMs);
    return () => clearInterval(id);
  }, [pollMs]);

  const clientsWithSessions = useMemo(() => {
    return D.CLIENTS.filter((c) => (sessions[c.id] || []).length > 0);
  }, [D.CLIENTS, sessions]);

  const revokeSession = useCallback((clientId, sessionId) => {
    setSessions((prev) => ({
      ...prev,
      [clientId]: prev[clientId].map((s) =>
        s.id === sessionId ? { ...s, status: "revoked" } : s
      ),
    }));
    setDrawerSession((prev) =>
      prev && prev.id === sessionId ? { ...prev, status: "revoked" } : prev
    );
  }, []);

  const revokeClientSessions = useCallback((clientId) => {
    setSessions((prev) => ({
      ...prev,
      [clientId]: prev[clientId].map((s) =>
        s.status === "active" ? { ...s, status: "revoked" } : s
      ),
    }));
    setDrawerSession((prev) =>
      prev && prev.clientId === clientId ? { ...prev, status: "revoked" } : prev
    );
  }, []);

  const viewAudit = useCallback(
    (session, client) => {
      const hashPrefix = session.tokenHash.slice(0, 5);
      const match = D.AUDIT.find(
        (e) =>
          e.target.includes(hashPrefix) ||
          e.target.includes(session.id.slice(0, 8))
      );
      if (match) {
        goto("audit", { correlationId: match.cid });
      } else {
        goto("audit", { clientId: client.id });
      }
    },
    [D.AUDIT, goto]
  );

  const openSession = (session, client) => {
    setDrawerSession({ ...session, clientId: client.id });
    setDrawerClient(client);
  };

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Sessions</h1>
          <div className="sub">
            Active bearer tokens grouped by client · last refresh{" "}
            {lastRefresh.toLocaleTimeString()}
          </div>
        </div>
        <div className="actions row">
          <span className="faint" style={{ fontSize: 12 }}>
            Polling
          </span>
          <select
            className="select"
            style={{ width: "auto" }}
            value={pollMs}
            onChange={(e) => setPollMs(Number(e.target.value))}
          >
            {POLL_OPTIONS.map((o) => (
              <option key={o.ms} value={o.ms}>
                {o.label}
              </option>
            ))}
          </select>
          {pollMs > 0 ? (
            <Badge variant="ok" dot className="live">
              every {pollMs / 1000}s
            </Badge>
          ) : (
            <Badge variant="info">off</Badge>
          )}
        </div>
      </div>

      <div className="card">
        <div className="card-body tight">
          <div className="sess-table-header">
            <span />
            <span>Client / Session</span>
            <span>Status</span>
            <span>Created</span>
            <span>Expires</span>
            <span>Source</span>
            <span />
          </div>

          {clientsWithSessions.map((client) => {
            const clientSessions = sessions[client.id] || [];
            const activeCount = clientSessions.filter((s) => s.status === "active").length;

            return (
              <div key={client.id}>
                <div className="sess-group-row">
                  <span className="faint">▾</span>
                  <span>
                    <strong>{client.displayName}</strong>
                    <span className="faint" style={{ marginLeft: 8 }}>
                      {activeCount} active
                    </span>
                  </span>
                  <span />
                  <span />
                  <span />
                  <span />
                  <span className="row" style={{ justifyContent: "flex-end" }}>
                    <button
                      type="button"
                      className="btn sm danger"
                      disabled={activeCount === 0}
                      onClick={(e) => {
                        e.stopPropagation();
                        setRevokeClientOpen(client);
                      }}
                    >
                      Revoke all
                    </button>
                  </span>
                </div>

                {STATUS_ORDER.map((status) => {
                  const group = clientSessions.filter((s) => s.status === status);
                  if (!group.length) return null;

                  return (
                    <React.Fragment key={status}>
                      <div
                        className="sess-item-row"
                        style={{
                          background: "var(--surface)",
                          cursor: "default",
                          paddingLeft: 36,
                          fontWeight: 600,
                          fontSize: 11,
                          color: "var(--text-3)",
                          textTransform: "uppercase",
                          letterSpacing: "0.06em",
                        }}
                      >
                        {status} ({group.length})
                      </div>
                      {group.map((session) => (
                        <div
                          key={session.id}
                          className="sess-item-row"
                          onClick={() => openSession(session, client)}
                        >
                          <span className="sess-id mono uuid">
                            <b>{session.id.slice(0, 8)}</b>…
                          </span>
                          <Badge variant={statusVariant(session.status)} dot className="sess-status">
                            {session.status}
                          </Badge>
                          <span className="sess-time">{session.createdAt}</span>
                          <span className="sess-expires">{session.expiresAt}</span>
                          <span className="sess-source">{session.source}</span>
                          <span className="sess-actions">
                            <button
                              type="button"
                              className="btn sm"
                              onClick={(e) => {
                                e.stopPropagation();
                                openSession(session, client);
                              }}
                            >
                              Details
                            </button>
                          </span>
                        </div>
                      ))}
                    </React.Fragment>
                  );
                })}
              </div>
            );
          })}
        </div>
      </div>

      <Drawer
        open={!!drawerSession}
        onClose={() => {
          setDrawerSession(null);
          setDrawerClient(null);
        }}
        title="Session detail"
        footer={
          drawerSession && drawerClient ? (
            <>
              <button
                type="button"
                className="btn"
                onClick={() => viewAudit(drawerSession, drawerClient)}
              >
                View audit events
              </button>
              <button
                type="button"
                className="btn danger"
                disabled={drawerSession.status === "revoked"}
                onClick={() =>
                  revokeSession(drawerClient.id, drawerSession.id)
                }
              >
                Revoke session
              </button>
            </>
          ) : null
        }
      >
        {drawerSession && drawerClient ? (
          <dl className="kv-list">
            <dt>Session ID</dt>
            <dd className="mono">{drawerSession.id}</dd>
            <dt>Client</dt>
            <dd>{drawerClient.displayName}</dd>
            <dt>Token hash</dt>
            <dd className="mono">{drawerSession.tokenHash}</dd>
            <dt>API key prefix</dt>
            <dd>
              <code>{drawerSession.apiKeyPrefix}</code>
            </dd>
            <dt>Source</dt>
            <dd>{drawerSession.source}</dd>
            <dt>Status</dt>
            <dd>
              <Badge variant={statusVariant(drawerSession.status)} dot>
                {drawerSession.status}
              </Badge>
            </dd>
            <dt>Created</dt>
            <dd>{drawerSession.createdAt}</dd>
            <dt>Expires</dt>
            <dd>{drawerSession.expiresAt}</dd>
            <dt>Last activity</dt>
            <dd>{drawerSession.lastActivity}</dd>
          </dl>
        ) : null}
      </Drawer>

      {revokeClientOpen ? (
        <TypedConfirm
          open={!!revokeClientOpen}
          onClose={() => setRevokeClientOpen(null)}
          title="Revoke all client sessions"
          message={`Revoke every session for ${revokeClientOpen.displayName}?`}
          expected={revokeClientOpen.displayName}
          confirmLabel="Revoke all"
          onConfirm={() => {
            revokeClientSessions(revokeClientOpen.id);
            setRevokeClientOpen(null);
          }}
        />
      ) : null}
    </div>
  );
}

window.SessionsPage = SessionsPage;
