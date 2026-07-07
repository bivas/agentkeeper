/* global React */
// Shared components and icons for AgentKeeper console.

const { useState, useEffect, useRef, useMemo } = React;
/* ============ ICONS ============ */
// Simple line icons, 16px viewBox 24. Kept primitive — no fancy art.
const Ico = ({ d, size = 16, stroke = 1.6 }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none"
       stroke="currentColor" strokeWidth={stroke} strokeLinecap="round" strokeLinejoin="round">
    {typeof d === "string" ? <path d={d} /> : d}
  </svg>
);
const I = {
  dashboard: <Ico d={<><rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/></>}/>,
  users: <Ico d={<><circle cx="9" cy="8" r="3.5"/><path d="M2 20c0-3.6 3.1-6 7-6s7 2.4 7 6"/><circle cx="17.5" cy="6.5" r="2.5"/><path d="M16 13.2c2.7.2 5 1.7 5 4.8"/></>}/>,
  shield: <Ico d="M12 3l8 3v6c0 5-3.5 8.5-8 9-4.5-.5-8-4-8-9V6l8-3z"/>,
  key:    <Ico d={<><circle cx="8" cy="14" r="4"/><path d="M11 14l9-9M16 5l3 3M14 7l3 3"/></>}/>,
  server: <Ico d={<><rect x="3" y="4" width="18" height="7" rx="1.5"/><rect x="3" y="13" width="18" height="7" rx="1.5"/><circle cx="7" cy="7.5" r="0.6" fill="currentColor"/><circle cx="7" cy="16.5" r="0.6" fill="currentColor"/></>}/>,
  scroll: <Ico d={<><path d="M4 5a2 2 0 0 1 2-2h12v15"/><path d="M4 5v13a2 2 0 0 0 2 2h10"/><path d="M8 7h7M8 11h7M8 15h5"/></>}/>,
  cog:    <Ico d={<><circle cx="12" cy="12" r="3.2"/><path d="M19 12l2.2-.5-.7-2.5-2.2.4-.7-1.2 1.2-1.9-2-1.5-1.6 1.6-1.3-.5L13.4 3h-2.8l-.7 2.5-1.3.5L7 4.4l-2 1.5L6.2 7.8 5.5 9l-2.2-.4-.7 2.5L4.8 12l-.2 1.5L2.4 14l.7 2.5 2.4-.4 1 1.2-1.3 1.8 2 1.5 1.7-1.6 1.3.5L10.6 22h2.8l.7-2.5 1.3-.5 1.6 1.6 2-1.5-1.2-1.8.7-1.2 2.2.4.7-2.5L19 13.5z"/></>}/>,
  search: <Ico d={<><circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4-4"/></>}/>,
  bell:   <Ico d="M5 17h14l-2-3v-4a5 5 0 0 0-10 0v4l-2 3zM10 20a2 2 0 0 0 4 0"/>,
  plus:   <Ico d="M12 5v14M5 12h14"/>,
  filter: <Ico d="M3 5h18l-7 9v5l-4-2v-3L3 5z"/>,
  refresh:<Ico d={<><path d="M3 12a9 9 0 0 1 16-5"/><path d="M20 4v4h-4"/><path d="M21 12a9 9 0 0 1-16 5"/><path d="M4 20v-4h4"/></>}/>,
  arrow:  <Ico d="M9 6l6 6-6 6"/>,
  caret:  <Ico d="M6 9l6 6 6-6"/>,
  caret_r:<Ico d="M9 6l6 6-6 6"/>,
  close:  <Ico d="M6 6l12 12M6 18L18 6"/>,
  copy:   <Ico d={<><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M4 16V6a2 2 0 0 1 2-2h10"/></>}/>,
  trash:  <Ico d={<><path d="M4 7h16M9 7V4h6v3M6 7l1 13a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-13"/></>}/>,
  edit:   <Ico d={<><path d="M4 20h4l10-10-4-4L4 16v4z"/><path d="M14 6l4 4"/></>}/>,
  external:<Ico d={<><path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M19 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1h5"/></>}/>,
  eye:    <Ico d={<><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/></>}/>,
  eye_off:<Ico d={<><path d="M4 4l16 16"/><path d="M9.5 5.4A10.5 10.5 0 0 1 12 5c6.5 0 10 7 10 7a17 17 0 0 1-3 3.9"/><path d="M6.3 7.1A17 17 0 0 0 2 12s3.5 7 10 7c1.6 0 3-.3 4.2-.8"/></>}/>,
  check:  <Ico d="M5 12l5 5L20 7"/>,
  dot:    <Ico d="M12 12.01"/>,
  link:   <Ico d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/>,
  folder: <Ico d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7z"/>,
  file:   <Ico d="M6 3h9l4 4v14a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zm9 0v4h4"/>,
  download:<Ico d="M12 4v12m-5-5l5 5 5-5M4 20h16"/>,
  upload: <Ico d="M12 20V8m-5 5l5-5 5 5M4 4h16"/>,
  more:   <Ico d="M5 12.01M12 12.01M19 12.01"/>,
  flame:  <Ico d="M12 3c1 4 5 5 5 10a5 5 0 0 1-10 0c0-2 .5-3 2-4 0 1.5.5 2.5 2 3 0-3-2-5 1-9z"/>,
  bolt:   <Ico d="M13 3L4 14h7l-1 7 9-11h-7l1-7z"/>,
  database: <Ico d={<><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v6c0 1.7 3.6 3 8 3s8-1.3 8-3V5M4 11v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6"/></>}/>,
  globe:  <Ico d={<><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c3 3.5 3 14 0 18M12 3c-3 3.5-3 14 0 18"/></>}/>,
};

/* ============ Helpers ============ */
function Avatar({ name, size = 24 }) {
  const init = name.split(/[\s-_.]+/).slice(0,2).map(s=>s[0]).join("").toUpperCase().slice(0,2);
  const hue = Math.abs([...name].reduce((a,c)=>a+c.charCodeAt(0),0)) % 360;
  const bg = `oklch(0.65 0.08 ${hue})`;
  return <span className="avatar" style={{ width: size, height: size, background: bg, fontSize: size*0.42 }}>{init}</span>;
}

function StatusBadge({ status }) {
  const map = {
    active:    ["ok",     "Active"],
    suspended: ["warn",   "Suspended"],
    deleted:   ["danger", "Deleted"],
    expired:   ["",       "Expired"],
    revoked:   ["danger", "Revoked"],
    ok:        ["ok",     "Healthy"],
    warn:      ["warn",   "Degraded"],
    error:     ["danger", "Error"],
    denied:    ["danger", "Denied"],
    success:   ["ok",     "Success"],
  };
  const [cls, label] = map[status] || ["", status];
  return <span className={`badge ${cls}`}><span className="dot"/>{label}</span>;
}

function Spark({ data, color }) {
  if (!data?.length) return null;
  const w = 100, h = 30;
  const max = Math.max(...data), min = Math.min(...data);
  const range = max - min || 1;
  const step = w / (data.length - 1);
  const pts = data.map((v,i)=>[i*step, h - ((v-min)/range)*h]);
  const line = pts.map((p,i)=>(i?"L":"M")+p[0].toFixed(1)+","+p[1].toFixed(1)).join(" ");
  const area = line + ` L${w},${h} L0,${h} Z`;
  return (
    <svg className="spark" viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" style={{ width: "100%", height: 30, color: color || "var(--accent)" }}>
      <path className="area" d={area} />
      <path className="line" d={line} />
    </svg>
  );
}

function Pill({ children, tone }) {
  return <span className={`badge ${tone||""}`}>{children}</span>;
}

function Tabs({ value, onChange, items }) {
  return (
    <div className="tabs">
      {items.map(it => (
        <button key={it.id} className={value===it.id?"active":""} onClick={()=>onChange(it.id)}>
          {it.label}{it.count!=null ? <span className="count">{it.count}</span> : null}
        </button>
      ))}
    </div>
  );
}

function Toggle({ on, onChange }) {
  return (
    <div className={`toggle ${on?"on":""}`} onClick={()=>onChange(!on)}>
      <div className="thumb"/>
    </div>
  );
}

function Modal({ title, sub, children, onClose, footer, width }) {
  useEffect(() => {
    const f = e => { if(e.key === "Escape") onClose?.(); };
    document.addEventListener("keydown", f);
    return () => document.removeEventListener("keydown", f);
  }, [onClose]);
  return (
    <div className="modal-back" onMouseDown={e => { if(e.target === e.currentTarget) onClose?.(); }}>
      <div className="modal" style={width?{width}:null}>
        <div className="modal-head">
          <div>
            <h2>{title}</h2>
            {sub ? <div className="sub">{sub}</div> : null}
          </div>
          <div style={{ marginLeft: "auto" }}>
            <button className="icon-btn" onClick={onClose}>{I.close}</button>
          </div>
        </div>
        <div className="modal-body">{children}</div>
        {footer ? <div className="modal-foot">{footer}</div> : null}
      </div>
    </div>
  );
}

function Field({ label, hint, children, span }) {
  return (
    <div className="field" style={span?{gridColumn: `span ${span}`}:null}>
      <label>{label}</label>
      {children}
      {hint ? <div className="hint">{hint}</div> : null}
    </div>
  );
}

function CopyButton({ value }) {
  const [done, setDone] = useState(false);
  return (
    <button className="icon-btn" onClick={() => {
      try { navigator.clipboard?.writeText(value); } catch {}
      setDone(true); setTimeout(()=>setDone(false), 1200);
    }} title="Copy">
      {done ? I.check : I.copy}
    </button>
  );
}

// Tiny ECG-style heartbeat line. Animates on every `pulse` tick.
function Heartbeat({ active = true, pulse = 0, color }) {
  return (
    <svg width="26" height="10" viewBox="0 0 26 10" style={{ overflow: "visible", color: color || "currentColor" }}>
      <path
        key={pulse}
        d="M0 5 L6 5 L8 5 L10 1 L13 9 L15 3 L17 5 L20 5 L26 5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.4"
        strokeLinecap="round"
        strokeLinejoin="round"
        style={active
          ? { animation: "ekg 1.2s ease-out", strokeDasharray: 36, strokeDashoffset: 0 }
          : { opacity: 0.4 }}
      />
    </svg>
  );
}

// LiveBadge — drop-in pill that auto-heartbeats on its own timer.
// Pass `active={false}` to render a static, dimmed flat line (paused state).
function LiveBadge({ active = true, tone = "accent", interval = 1200, children, onClick, title, style }) {
  const [pulse, setPulse] = useState(0);
  useEffect(() => {
    if (!active) return;
    const t = setInterval(() => setPulse(p => p + 1), interval);
    return () => clearInterval(t);
  }, [active, interval]);
  return (
    <span
      className={`badge ${tone}`}
      onClick={onClick}
      title={title}
      style={{
        display: "inline-flex", alignItems: "center", gap: 7,
        padding: "3px 8px",
        cursor: onClick ? "pointer" : undefined,
        border: onClick ? 0 : undefined,
        ...style,
      }}
    >
      <Heartbeat active={active} pulse={pulse}/>
      <span>{children}</span>
    </span>
  );
}

// UUID display — short with hover full
function Uuid({ value }) {
  const short = value ? value.slice(0,8) : "";
  return <span className="uuid" title={value}><b>{short}</b><span style={{opacity:0.4}}>…{value.slice(-4)}</span></span>;
}

// SystemHealth — quiet pill that reports broker health. Healthy by default;
// shows a warning with a hover tooltip when any subsystem is degraded.
function SystemHealth() {
  const D = window.AK_DATA || {};
  const issues = useMemo(() => {
    const out = [];
    (D.PROVIDERS || []).forEach(p => {
      if (p.health === "warn")  out.push({ severity: "warn",   subject: p.name, message: "Provider degraded — auth token nearing expiry, retrying renewal." });
      if (p.health === "error") out.push({ severity: "danger", subject: p.name, message: "Provider unreachable. Reads are failing." });
    });
    return out;
  }, [D]);

  const [open, setOpen] = useState(false);
  const wrap = useRef(null);
  useEffect(() => {
    const close = e => { if (!wrap.current?.contains(e.target)) setOpen(false); };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, []);

  const worst = issues.find(i => i.severity === "danger") || issues[0];
  const tone = worst ? worst.severity : "ok";
  const label = worst ? (tone === "danger" ? "System issue" : "Degraded") : "All systems healthy";

  return (
    <div ref={wrap} style={{position: "relative"}}>
      <button
        onClick={()=>setOpen(o=>!o)}
        title={worst ? `Click for details — ${issues.length} active issue${issues.length>1?"s":""}` : "All subsystems reporting healthy"}
        style={{
          appearance: "none",
          border: 0,
          background: tone==="ok" ? "var(--surface-2)" : (tone==="danger" ? "var(--danger-soft)" : "var(--warn-soft)"),
          color: tone==="ok" ? "var(--text-2)" : (tone==="danger" ? "var(--danger)" : "var(--warn)"),
          padding: "4px 10px",
          borderRadius: 999,
          fontSize: 11.5, fontWeight: 500,
          cursor: "pointer",
          display: "inline-flex", alignItems: "center", gap: 6,
          fontFamily: "inherit",
        }}
      >
        <span style={{
          width: 7, height: 7, borderRadius: 50,
          background: tone==="ok" ? "var(--ok)" : (tone==="danger" ? "var(--danger)" : "var(--warn)"),
        }}/>
        {label}
        {issues.length ? <span className="mono" style={{opacity: 0.7, fontSize: 10.5}}>{issues.length}</span> : null}
      </button>

      {open ? (
        <div style={{
          position: "absolute", top: "calc(100% + 6px)", right: 0,
          width: 320, background: "var(--surface)",
          border: "1px solid var(--border)", borderRadius: 8,
          boxShadow: "0 10px 30px -10px rgba(0,0,0,0.25)",
          zIndex: 50, padding: 6,
        }}>
          <div style={{padding: "8px 10px", borderBottom: "1px solid var(--border)", display:"flex", alignItems:"center", gap: 8}}>
            <strong style={{fontSize: 12.5}}>System status</strong>
            <span className="muted" style={{fontSize: 11, marginLeft: "auto"}}>updated just now</span>
          </div>
          {issues.length === 0 ? (
            <div style={{padding: "14px 10px", fontSize: 12.5}}>
              <div className="row">
                <span style={{width: 8, height: 8, borderRadius: 50, background: "var(--ok)"}}/>
                <span>All subsystems reporting healthy.</span>
              </div>
              <ul style={{margin: "10px 0 0", padding: 0, listStyle: "none", display: "flex", flexDirection: "column", gap: 6, fontSize: 12, color: "var(--text-2)"}}>
                <li>· secret-broker — ok</li>
                <li>· session-manager — ok</li>
                <li>· client-admin — ok</li>
                <li>· client-auditor — ok</li>
              </ul>
            </div>
          ) : (
            <div style={{padding: 4}}>
              {issues.map((i, k) => (
                <div key={k} style={{padding: "8px 10px", display: "flex", gap: 8, alignItems: "flex-start"}}>
                  <span style={{
                    width: 8, height: 8, borderRadius: 50, marginTop: 6,
                    background: i.severity === "danger" ? "var(--danger)" : "var(--warn)",
                    flexShrink: 0,
                  }}/>
                  <div style={{flex: 1, fontSize: 12}}>
                    <div style={{fontWeight: 600}}>{i.subject}</div>
                    <div className="muted" style={{marginTop: 2}}>{i.message}</div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      ) : null}
    </div>
  );
}

Object.assign(window, {
  Ico, I, Avatar, StatusBadge, Spark, Pill, Tabs, Toggle, Modal, Field, CopyButton, Heartbeat, LiveBadge, SystemHealth, Uuid,
});
