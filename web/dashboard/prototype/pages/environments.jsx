/* global React, Badge */
const { useMemo } = React;

function EnvironmentsPage({ goto }) {
  const D = window.AK_DATA;
  const envs = useMemo(() => D.ENVIRONMENTS, [D.ENVIRONMENTS]);

  const providerName = (id) => D.PROVIDERS.find((p) => p.id === id)?.name || id;

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Environments</h1>
          <div className="sub">Deployment tiers with linked secret providers</div>
        </div>
      </div>

      <div className="grid-3">
        {envs.map((env) => (
          <div key={env.id} className="card">
            <div className="card-head">
              <h3>{env.name}</h3>
              <Badge variant={env.color} dot>
                {env.id}
              </Badge>
            </div>
            <div className="card-body col">
              <p style={{ margin: 0, fontSize: 13, color: "var(--text-2)" }}>{env.description}</p>
              <dl className="kv-list">
                <dt>Created</dt>
                <dd>{env.createdAt}</dd>
                <dt>Providers</dt>
                <dd>
                  <div className="col" style={{ gap: 4 }}>
                    {env.providers.map((pid) => (
                      <button
                        key={pid}
                        type="button"
                        className="btn ghost sm"
                        style={{ justifyContent: "flex-start" }}
                        onClick={() => goto("provider")}
                      >
                        {providerName(pid)}
                      </button>
                    ))}
                  </div>
                </dd>
              </dl>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

window.EnvironmentsPage = EnvironmentsPage;
