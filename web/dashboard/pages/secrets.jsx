/* global React, Badge, Table, Th, Td */
const { useMemo } = React;

function maskValue() {
  return "••••••••••••";
}

function AllowCheckbox({ allowed }) {
  return (
    <span className={`checkbox ${allowed ? "on" : ""}`} aria-label={allowed ? "allowed" : "denied"}>
      {allowed ? "✓" : ""}
    </span>
  );
}

function SecretsPage({ goto }) {
  const D = window.AK_DATA;

  const roleColumns = useMemo(() => {
    const names = new Set();
    D.SECRETS.forEach((s) => {
      Object.keys(s.allow || {}).forEach((k) => names.add(k));
    });
    return Array.from(names).sort();
  }, [D.SECRETS]);

  const providerName = (id) => D.PROVIDERS.find((p) => p.id === id)?.name || id;

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Secrets</h1>
          <div className="sub">Secret paths with masked values and per-role access matrix</div>
        </div>
      </div>

      <div className="card-stack">
      <div className="card">
        <div className="card-head">
          <h3>Secret inventory</h3>
          <span className="sub">{D.SECRETS.length} paths</span>
        </div>
        <div className="card-body tight">
          <Table>
            <thead>
              <tr>
                <Th>Path</Th>
                <Th>Value</Th>
                <Th>Provider</Th>
                <Th>Version</Th>
                <Th>Updated</Th>
                <Th>Rotated</Th>
              </tr>
            </thead>
            <tbody>
              {D.SECRETS.map((s) => (
                <tr key={s.path} className="no-hover">
                  <Td>
                    <code>{s.path}</code>
                  </Td>
                  <Td>
                    <code className="code">{maskValue()}</code>
                  </Td>
                  <Td>{providerName(s.provider)}</Td>
                  <Td className="num">v{s.version}</Td>
                  <Td>{s.updatedAt}</Td>
                  <Td>{s.rotated}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <h3>Per-role allow matrix</h3>
          <span className="sub">Read-only access grants by role</span>
        </div>
        <div className="card-body tight">
          <div className="matrix" style={{ "--cols": roleColumns.length }}>
            <div className="matrix-row head">
              <div className="matrix-cell">Secret path</div>
              {roleColumns.map((role) => (
                <div key={role} className="matrix-cell">
                  {role}
                </div>
              ))}
            </div>
            {D.SECRETS.map((s) => (
              <div key={s.path} className="matrix-row">
                <div className="matrix-cell">{s.path}</div>
                {roleColumns.map((role) => (
                  <div key={role} className="matrix-cell">
                    <AllowCheckbox allowed={!!s.allow?.[role]} />
                  </div>
                ))}
              </div>
            ))}
          </div>
        </div>
      </div>
      </div>
    </div>
  );
}

window.SecretsPage = SecretsPage;
