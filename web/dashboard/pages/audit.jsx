/* global React, Badge, Drawer */
const { useState, useEffect, useMemo, useRef } = React;

const LIVE_TAIL_INTERVAL_MS = 2000;
const LIVE_TAIL_AUTO_OFF_MS = 10 * 60 * 1000;

const SYNTHETIC_ACTIONS = [
  "secret.read",
  "session.validate",
  "session.create",
  "authz.evaluate",
  "operator.apikey.create",
];

function resultVariant(result) {
  if (result === "success") return "ok";
  if (result === "denied" || result === "error") return "danger";
  return "info";
}

function makeSyntheticRow(seed) {
  const actions = SYNTHETIC_ACTIONS;
  const action = actions[seed % actions.length];
  const now = new Date();
  return {
    id: `syn-${Date.now()}-${seed}`,
    t: now.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" }),
    actor: { name: "analytics-etl", type: "client", role: "reader" },
    action,
    target: action.includes("session") ? "session/syn…" : "shared/redis-url",
    result: seed % 7 === 0 ? "denied" : "success",
    source: action.includes("operator") ? "client-admin" : "secret-broker",
    cid: `req-${Math.random().toString(16).slice(2, 7)}`,
    reason: seed % 7 === 0 ? "no matching path rule" : undefined,
    _synthetic: true,
  };
}

function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

function exportCSV(rows) {
  const headers = ["time", "actor", "action", "target", "result", "source", "cid", "reason"];
  const lines = [
    headers.join(","),
    ...rows.map((r) =>
      headers
        .map((h) => {
          let val = "";
          if (h === "actor") val = r.actor?.name || "";
          else if (h === "reason") val = r.reason || "";
          else val = r[h] || r.t || "";
          return `"${String(val).replace(/"/g, '""')}"`;
        })
        .join(",")
    ),
  ];
  downloadBlob(new Blob([lines.join("\n")], { type: "text/csv" }), "audit-export.csv");
}

function exportJSONL(rows) {
  const lines = rows.map((r) => JSON.stringify(r));
  downloadBlob(new Blob([lines.join("\n")], { type: "application/jsonl" }), "audit-export.jsonl");
}

function AuditPage({ goto, route }) {
  const D = window.AK_DATA;
  const [baseRows, setBaseRows] = useState(() =>
    D.AUDIT.map((e, i) => ({ ...e, id: e.id || `audit-${i}` }))
  );
  const [syntheticRows, setSyntheticRows] = useState([]);
  const [liveTail, setLiveTail] = useState(false);
  const [groupByCid, setGroupByCid] = useState(false);
  const [selectedRow, setSelectedRow] = useState(null);
  const [savedViews, setSavedViews] = useState([]);
  const [viewName, setViewName] = useState("");
  const [scopeFilter, setScopeFilter] = useState(null);
  const tailGen = useRef(0);
  const autoOffTimer = useRef(null);

  useEffect(() => {
    if (route.correlationId) {
      setScopeFilter({ type: "cid", value: route.correlationId });
    } else if (route.targetId) {
      setScopeFilter({ type: "target", value: route.targetId });
    } else if (route.clientId) {
      const client = D.CLIENTS.find((c) => c.id === route.clientId);
      setScopeFilter({ type: "client", value: client?.displayName || route.clientId });
    }
  }, [route.correlationId, route.targetId, route.clientId, D.CLIENTS]);

  useEffect(() => {
    if (!liveTail) {
      if (autoOffTimer.current) {
        clearTimeout(autoOffTimer.current);
        autoOffTimer.current = null;
      }
      return undefined;
    }

    const interval = setInterval(() => {
      tailGen.current += 1;
      setSyntheticRows((prev) => [makeSyntheticRow(tailGen.current), ...prev]);
    }, LIVE_TAIL_INTERVAL_MS);

    autoOffTimer.current = setTimeout(() => {
      setLiveTail(false);
    }, LIVE_TAIL_AUTO_OFF_MS);

    return () => {
      clearInterval(interval);
      if (autoOffTimer.current) {
        clearTimeout(autoOffTimer.current);
        autoOffTimer.current = null;
      }
    };
  }, [liveTail]);

  const allRows = useMemo(
    () => [...syntheticRows, ...baseRows],
    [syntheticRows, baseRows]
  );

  const filteredRows = useMemo(() => {
    if (!scopeFilter) return allRows;
    return allRows.filter((r) => {
      if (scopeFilter.type === "cid") return r.cid === scopeFilter.value;
      if (scopeFilter.type === "target")
        return (r.target || "").includes(scopeFilter.value);
      if (scopeFilter.type === "client") {
        const name = scopeFilter.value;
        return (
          r.actor?.name === name ||
          (r.target || "").includes(name) ||
          (r.target || "").includes(name.replace(/-/g, ""))
        );
      }
      return true;
    });
  }, [allRows, scopeFilter]);

  const grouped = useMemo(() => {
    if (!groupByCid) return null;
    const map = new Map();
    filteredRows.forEach((r) => {
      const key = r.cid || "—";
      if (!map.has(key)) map.set(key, []);
      map.get(key).push(r);
    });
    return Array.from(map.entries());
  }, [filteredRows, groupByCid]);

  const applySavedView = (view) => {
    setGroupByCid(view.groupByCid);
    setScopeFilter(view.scopeFilter);
  };

  const saveCurrentView = () => {
    if (!viewName.trim()) return;
    setSavedViews((prev) => [
      ...prev,
      {
        id: `view-${Date.now()}`,
        name: viewName.trim(),
        groupByCid,
        scopeFilter,
      },
    ]);
    setViewName("");
  };

  const clearScope = () => {
    setScopeFilter(null);
    goto("audit");
  };

  const renderRow = (r) => (
    <div key={r.id} className="event-row" onClick={() => setSelectedRow(r)}>
      <span className="time">{r.t}</span>
      <span className="actor">{r.actor?.name}</span>
      <span className="action">{r.action}</span>
      <span className="target">{r.target}</span>
      <span>
        <Badge variant={resultVariant(r.result)} dot>
          {r.result}
        </Badge>
      </span>
    </div>
  );

  return (
    <div className="content-wide">
      <div className="page-head">
        <div>
          <h1>Audit log</h1>
          <div className="sub">
            {filteredRows.length} events
            {scopeFilter ? (
              <>
                {" "}
                · filtered{" "}
                <button type="button" className="btn ghost sm" onClick={clearScope}>
                  clear filter
                </button>
              </>
            ) : null}
          </div>
        </div>
        <div className="actions row">
          <label className="row faint" style={{ fontSize: 12 }}>
            <input
              type="checkbox"
              checked={groupByCid}
              onChange={(e) => setGroupByCid(e.target.checked)}
            />
            Group by correlation ID
          </label>
          <label className="row faint" style={{ fontSize: 12 }}>
            <input
              type="checkbox"
              checked={liveTail}
              onChange={(e) => setLiveTail(e.target.checked)}
            />
            Live tail
            {liveTail ? (
              <Badge variant="ok" dot className="live">
                ~2s · auto-off 10m
              </Badge>
            ) : null}
          </label>
          <button type="button" className="btn sm" onClick={() => exportCSV(filteredRows)}>
            Export CSV
          </button>
          <button type="button" className="btn sm" onClick={() => exportJSONL(filteredRows)}>
            Export JSONL
          </button>
        </div>
      </div>

      <div className="card" style={{ marginBottom: 16 }}>
        <div className="card-head">
          <h3>Saved views</h3>
        </div>
        <div className="card-body row">
          <input
            className="input"
            placeholder="View name…"
            value={viewName}
            onChange={(e) => setViewName(e.target.value)}
            style={{ maxWidth: 200 }}
          />
          <button type="button" className="btn sm primary" onClick={saveCurrentView}>
            Save current view
          </button>
          {savedViews.map((v) => (
            <button
              key={v.id}
              type="button"
              className="btn sm"
              onClick={() => applySavedView(v)}
            >
              {v.name}
            </button>
          ))}
        </div>
      </div>

      <div className="card">
        <div className="card-body tight">
          {groupByCid && grouped
            ? grouped.map(([cid, rows]) => (
                <div key={cid}>
                  <div
                    className="sess-item-row"
                    style={{
                      background: "var(--surface-2)",
                      cursor: "default",
                      fontWeight: 600,
                    }}
                  >
                    Correlation {cid} ({rows.length})
                  </div>
                  {rows.map(renderRow)}
                </div>
              ))
            : filteredRows.map(renderRow)}
          {!filteredRows.length ? (
            <p className="muted" style={{ padding: 16 }}>
              No audit events match the current filter.
            </p>
          ) : null}
        </div>
      </div>

      <Drawer
        open={!!selectedRow}
        onClose={() => setSelectedRow(null)}
        title="Audit event"
      >
        {selectedRow ? (
          <dl className="kv-list">
            <dt>Time</dt>
            <dd>{selectedRow.t}</dd>
            <dt>Actor</dt>
            <dd>
              {selectedRow.actor?.name} ({selectedRow.actor?.type}) · {selectedRow.actor?.role}
            </dd>
            <dt>Action</dt>
            <dd className="mono">{selectedRow.action}</dd>
            <dt>Target</dt>
            <dd className="mono">{selectedRow.target}</dd>
            <dt>Result</dt>
            <dd>
              <Badge variant={resultVariant(selectedRow.result)} dot>
                {selectedRow.result}
              </Badge>
            </dd>
            <dt>Source</dt>
            <dd>{selectedRow.source}</dd>
            <dt>Correlation ID</dt>
            <dd className="mono">{selectedRow.cid}</dd>
            {selectedRow.reason ? (
              <>
                <dt>Reason</dt>
                <dd>{selectedRow.reason}</dd>
              </>
            ) : null}
          </dl>
        ) : null}
      </Drawer>
    </div>
  );
}

window.AuditPage = AuditPage;
