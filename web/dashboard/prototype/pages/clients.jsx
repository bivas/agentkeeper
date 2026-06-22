/* global React, Badge, Table, Th, Td, Drawer, TypedConfirm */
const { useState, useMemo, useEffect } = React;

function clientStatusVariant(status) {
  const map = { active: "ok", suspended: "warn", deleted: "danger", revoked: "danger", expired: "warn" };
  return map[status] || "info";
}

function ClientsPage({ goto, route }) {
  const D = window.AK_DATA;
  const [clientOverrides, setClientOverrides] = useState({});
  const [revokedClientIds, setRevokedClientIds] = useState(new Set());
  const [revealKeyId, setRevealKeyId] = useState(null);
  const [revealedKeyValue, setRevealedKeyValue] = useState("");
  const [savedAck, setSavedAck] = useState(false);
  const [revokeSessionsOpen, setRevokeSessionsOpen] = useState(false);
  const [deleteClientOpen, setDeleteClientOpen] = useState(false);

  const clients = useMemo(
    () =>
      D.CLIENTS.map((c) => ({
        ...c,
        status: clientOverrides[c.id]?.status || c.status,
      })).filter((c) => clientOverrides[c.id]?.deleted !== true),
    [D.CLIENTS, clientOverrides]
  );

  const selected =
    route.clientId && clients.find((c) => c.id === route.clientId);

  const openDetail = (clientId) => goto("clients", { clientId });

  if (selected) {
    return (
      <ClientDetail
        client={selected}
        goto={goto}
        revoked={revokedClientIds.has(selected.id)}
        onRevokeSessions={() => {
          setRevokedClientIds((prev) => new Set(prev).add(selected.id));
        }}
        onDelete={() => {
          setClientOverrides((prev) => ({
            ...prev,
            [selected.id]: { ...prev[selected.id], deleted: true, status: "deleted" },
          }));
          goto("clients");
        }}
        revealKeyId={revealKeyId}
        setRevealKeyId={setRevealKeyId}
        revealedKeyValue={revealedKeyValue}
        setRevealedKeyValue={setRevealedKeyValue}
        savedAck={savedAck}
        setSavedAck={setSavedAck}
        revokeSessionsOpen={revokeSessionsOpen}
        setRevokeSessionsOpen={setRevokeSessionsOpen}
        deleteClientOpen={deleteClientOpen}
        setDeleteClientOpen={setDeleteClientOpen}
      />
    );
  }

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Clients</h1>
          <div className="sub">Registered agents and services with API credentials</div>
        </div>
      </div>

      <div className="card">
        <div className="card-body tight">
          <Table>
            <thead>
              <tr>
                <Th>Name</Th>
                <Th>Status</Th>
                <Th>Roles</Th>
                <Th>Sessions</Th>
                <Th>Last seen</Th>
                <Th>Environment</Th>
              </tr>
            </thead>
            <tbody>
              {clients.map((c) => (
                <tr key={c.id} onClick={() => openDetail(c.id)}>
                  <Td>
                    <span className="mono">{c.displayName}</span>
                  </Td>
                  <Td>
                    <Badge variant={clientStatusVariant(c.status)} dot>
                      {c.status}
                    </Badge>
                  </Td>
                  <Td>
                    <div className="row" style={{ gap: 4, flexWrap: "wrap" }}>
                      {c.roles.map((r) => (
                        <span key={r} className="chip">
                          {r}
                        </span>
                      ))}
                    </div>
                  </Td>
                  <Td className="num">{c.sessions}</Td>
                  <Td className="faint">{c.lastSeen}</Td>
                  <Td>{c.env}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      </div>
    </div>
  );
}

function ClientDetail({
  client,
  goto,
  revoked,
  onRevokeSessions,
  onDelete,
  revealKeyId,
  setRevealKeyId,
  revealedKeyValue,
  setRevealedKeyValue,
  savedAck,
  setSavedAck,
  revokeSessionsOpen,
  setRevokeSessionsOpen,
  deleteClientOpen,
  setDeleteClientOpen,
}) {
  const D = window.AK_DATA;
  const apiKeys = D.API_KEYS[client.id] || [];
  const pathRules = D.PATH_RULES[client.id] || [];
  const revealedKey = revealKeyId
    ? apiKeys.find((k) => k.id === revealKeyId)
    : null;

  useEffect(() => {
    if (revealedKey) {
      setRevealedKeyValue(
        `${revealedKey.prefix}${Math.random().toString(36).slice(2, 14)}`
      );
    } else {
      setRevealedKeyValue("");
    }
  }, [revealedKey?.id]);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <button type="button" className="btn ghost sm" onClick={() => goto("clients")}>
            ← Back
          </button>
          <h1 style={{ marginTop: 8 }}>{client.displayName}</h1>
          <div className="sub">
            <Badge variant={clientStatusVariant(client.status)} dot>
              {client.status}
            </Badge>
            {revoked ? (
              <Badge variant="danger" dot className="live" style={{ marginLeft: 8 }}>
                all sessions revoked
              </Badge>
            ) : null}
          </div>
        </div>
        <div className="actions">
          <button
            type="button"
            className="btn danger"
            onClick={() => setRevokeSessionsOpen(true)}
          >
            Revoke all sessions
          </button>
          <button
            type="button"
            className="btn danger"
            onClick={() => setDeleteClientOpen(true)}
          >
            Delete client
          </button>
        </div>
      </div>

      <div className="grid-2">
        <div className="card">
          <div className="card-head">
            <h3>Overview</h3>
          </div>
          <div className="card-body">
            <dl className="kv-list">
              <dt>Client ID</dt>
              <dd className="mono uuid">{client.id}</dd>
              <dt>Environment</dt>
              <dd>{client.env}</dd>
              <dt>Created</dt>
              <dd>{client.created}</dd>
              <dt>Last seen</dt>
              <dd>{client.lastSeen}</dd>
              <dt>Roles</dt>
              <dd>
                {client.roles.map((r) => (
                  <span key={r} className="chip" style={{ marginRight: 4 }}>
                    {r}
                  </span>
                ))}
              </dd>
            </dl>
          </div>
        </div>

        <div className="card">
          <div className="card-head">
            <h3>Credentials</h3>
            <div className="sub">API keys and path access rules</div>
          </div>
          <div className="card-body">
            <h4 style={{ margin: "0 0 8px", fontSize: 12, color: "var(--text-3)" }}>
              API keys
            </h4>
            {apiKeys.length ? (
              <Table>
                <thead>
                  <tr>
                    <Th>Prefix</Th>
                    <Th>Status</Th>
                    <Th>Created</Th>
                    <Th>Last used</Th>
                    <Th></Th>
                  </tr>
                </thead>
                <tbody>
                  {apiKeys.map((k) => (
                    <tr key={k.id} className="no-hover">
                      <Td>
                        <code>{k.prefix}</code>
                      </Td>
                      <Td>
                        <Badge variant={clientStatusVariant(k.status)} dot>
                          {k.status}
                        </Badge>
                      </Td>
                      <Td>{k.createdAt}</Td>
                      <Td>{k.lastUsed}</Td>
                      <Td className="actions">
                        {k.status === "active" ? (
                          <button
                            type="button"
                            className="btn sm"
                            onClick={(e) => {
                              e.stopPropagation();
                              setSavedAck(false);
                              setRevealKeyId(k.id);
                            }}
                          >
                            Reveal
                          </button>
                        ) : null}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </Table>
            ) : (
              <p className="muted">No API keys for this client.</p>
            )}

            <hr className="sep" />

            <h4 style={{ margin: "0 0 8px", fontSize: 12, color: "var(--text-3)" }}>
              Path rules
            </h4>
            {pathRules.length ? (
              <Table>
                <thead>
                  <tr>
                    <Th>Pattern</Th>
                    <Th>Type</Th>
                    <Th>Granted by</Th>
                    <Th>Granted at</Th>
                  </tr>
                </thead>
                <tbody>
                  {pathRules.map((r, i) => (
                    <tr key={i} className="no-hover">
                      <Td>
                        <code>{r.pattern}</code>
                      </Td>
                      <Td>{r.type}</Td>
                      <Td>{r.grantedBy}</Td>
                      <Td>{r.grantedAt}</Td>
                    </tr>
                  ))}
                </tbody>
              </Table>
            ) : (
              <p className="muted">No path rules configured.</p>
            )}
          </div>
        </div>
      </div>

      <Drawer
        open={!!revealedKey}
        onClose={() => {
          if (!savedAck) return;
          setRevealKeyId(null);
          setSavedAck(false);
        }}
        title="API key — one-time reveal"
        footer={
          <button
            type="button"
            className="btn primary"
            disabled={!savedAck}
            onClick={() => {
              setRevealKeyId(null);
              setSavedAck(false);
            }}
          >
            Continue
          </button>
        }
      >
        <p className="muted">
          Copy this key now. It will not be shown again after you close this panel.
        </p>
        <code className="code" style={{ display: "block", padding: 12, fontSize: 13 }}>
          {revealedKeyValue}
        </code>
        <label className="check-row">
          <input
            type="checkbox"
            checked={savedAck}
            onChange={(e) => setSavedAck(e.target.checked)}
          />
          <span>I have saved this key</span>
        </label>
      </Drawer>

      <TypedConfirm
        open={revokeSessionsOpen}
        onClose={() => setRevokeSessionsOpen(false)}
        title="Revoke all sessions"
        message={`This will revoke every active session for ${client.displayName}. This action cannot be undone.`}
        expected={client.displayName}
        confirmLabel="Revoke all sessions"
        onConfirm={onRevokeSessions}
      />

      <TypedConfirm
        open={deleteClientOpen}
        onClose={() => setDeleteClientOpen(false)}
        title="Delete client"
        message={`Permanently delete ${client.displayName} and revoke all credentials. This action cannot be undone.`}
        expected={client.displayName}
        confirmLabel="Delete client"
        onConfirm={onDelete}
      />
    </div>
  );
}

window.ClientsPage = ClientsPage;
