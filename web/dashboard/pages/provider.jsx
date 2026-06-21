/* global React, Badge */
const { useMemo } = React;

function healthVariant(health) {
  if (health === "ok") return "ok";
  if (health === "warn") return "warn";
  return "danger";
}

function ProviderPage({ goto }) {
  const D = window.AK_DATA;
  const providers = useMemo(() => D.PROVIDERS, [D.PROVIDERS]);

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Providers</h1>
          <div className="sub">Secret backend configuration and health</div>
        </div>
      </div>

      <div className="col" style={{ gap: 16 }}>
        {providers.map((p) => (
          <div key={p.id} className="card">
            <div className="card-head">
              <h3>{p.name}</h3>
              <Badge variant={healthVariant(p.health)} dot>
                {p.health === "ok" ? "healthy" : "degraded"}
              </Badge>
              {!p.active ? (
                <Badge variant="info">inactive</Badge>
              ) : null}
              <div className="actions">
                <span className="sub">{p.secrets} secrets</span>
              </div>
            </div>
            <div className="card-body">
              <dl className="kv-list">
                <dt>ID</dt>
                <dd><code>{p.id}</code></dd>
                <dt>Type</dt>
                <dd>{p.type}</dd>
                <dt>Address</dt>
                <dd><code>{p.address}</code></dd>
                <dt>KV mount</dt>
                <dd>{p.kvMount}</dd>
                <dt>KV version</dt>
                <dd>{p.kvVersion}</dd>
                <dt>Path prefix</dt>
                <dd>{p.pathPrefix || "—"}</dd>
                <dt>Auth method</dt>
                <dd>{p.authMethod}</dd>
                <dt>Namespace</dt>
                <dd>{p.namespace || "—"}</dd>
                <dt>Status</dt>
                <dd>
                  <Badge variant={p.active ? "ok" : "info"} dot>
                    {p.active ? "active" : "inactive"}
                  </Badge>
                </dd>
              </dl>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

window.ProviderPage = ProviderPage;
