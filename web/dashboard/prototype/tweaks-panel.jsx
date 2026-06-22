/* global React */
const { useState, useCallback } = React;

function useTweaks(defaults) {
  const [tweaks, setTweaksState] = useState(defaults);
  const setTweak = useCallback((key, value) => {
    setTweaksState((prev) => ({ ...prev, [key]: value }));
  }, []);
  return [tweaks, setTweak];
}

function TweaksPanel({ title, children }) {
  const [open, setOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        className="icon-btn"
        title={title}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        style={{
          position: "fixed",
          bottom: 16,
          right: 16,
          zIndex: 35,
          background: "var(--surface)",
          border: "1px solid var(--border)",
          boxShadow: "0 4px 16px rgba(0,0,0,0.12)",
        }}
      >
        ⚙
      </button>
      {open ? (
        <div
          className="card"
          style={{
            position: "fixed",
            bottom: 60,
            right: 16,
            width: 260,
            zIndex: 35,
            boxShadow: "0 12px 40px rgba(0,0,0,0.16)",
          }}
        >
          <div className="card-head">
            <h3>{title}</h3>
            <div className="actions">
              <button type="button" className="btn sm ghost" onClick={() => setOpen(false)}>
                Close
              </button>
            </div>
          </div>
          <div className="card-body col">{children}</div>
        </div>
      ) : null}
    </>
  );
}

function TweakSection({ label, children }) {
  return (
    <div className="col" style={{ gap: 8 }}>
      <div style={{ fontSize: 11, fontWeight: 600, letterSpacing: "0.06em", textTransform: "uppercase", color: "var(--text-3)" }}>
        {label}
      </div>
      {children}
    </div>
  );
}

function TweakRadio({ label, value, onChange, options }) {
  return (
    <div className="field">
      <label>{label}</label>
      <div className="row" style={{ flexWrap: "wrap", gap: 6 }}>
        {options.map((opt) => (
          <button
            key={opt}
            type="button"
            className={`btn sm ${value === opt ? "primary" : ""}`}
            onClick={() => onChange(opt)}
          >
            {opt}
          </button>
        ))}
      </div>
    </div>
  );
}

function TweakColor({ label, value, onChange, options }) {
  return (
    <div className="field">
      <label>{label}</label>
      <div className="row" style={{ gap: 8 }}>
        {options.map((opt) => (
          <button
            key={opt}
            type="button"
            title={opt}
            aria-label={opt}
            onClick={() => onChange(opt)}
            style={{
              width: 24,
              height: 24,
              borderRadius: "50%",
              background: opt,
              border: value === opt ? "2px solid var(--text)" : "2px solid var(--border)",
              cursor: "pointer",
              padding: 0,
            }}
          />
        ))}
      </div>
    </div>
  );
}

function TweakToggle({ label, value, onChange }) {
  return (
    <div className="row" style={{ justifyContent: "space-between" }}>
      <span style={{ fontSize: 12.5, color: "var(--text-2)" }}>{label}</span>
      <div
        className={`toggle ${value ? "on" : ""}`}
        role="switch"
        aria-checked={value}
        onClick={() => onChange(!value)}
      >
        <div className="thumb" />
      </div>
    </div>
  );
}

window.useTweaks = useTweaks;
window.TweaksPanel = TweaksPanel;
window.TweakSection = TweakSection;
window.TweakRadio = TweakRadio;
window.TweakColor = TweakColor;
window.TweakToggle = TweakToggle;
