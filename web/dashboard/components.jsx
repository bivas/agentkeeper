/* global React */
const { useState, useEffect, useRef } = React;

const FOCUSABLE =
  'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

function useOverlayFocus(containerRef, open) {
  const prevFocusRef = useRef(null);

  useEffect(() => {
    if (!open) return undefined;
    prevFocusRef.current = document.activeElement;
    const root = containerRef.current;
    if (!root) return undefined;

    const raf = requestAnimationFrame(() => {
      const nodes = root.querySelectorAll(FOCUSABLE);
      const first = nodes[0];
      if (first) first.focus();
      else root.focus();
    });

    const onKeyDown = (e) => {
      if (e.key !== "Tab") return;
      const nodes = Array.from(root.querySelectorAll(FOCUSABLE));
      if (!nodes.length) return;
      const first = nodes[0];
      const last = nodes[nodes.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };

    root.addEventListener("keydown", onKeyDown);
    return () => {
      cancelAnimationFrame(raf);
      root.removeEventListener("keydown", onKeyDown);
      const prev = prevFocusRef.current;
      if (prev && typeof prev.focus === "function") prev.focus();
    };
  }, [open, containerRef]);
}

function svgIcon(children, viewBox = "0 0 16 16") {
  return (
    <svg viewBox={viewBox} width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {children}
    </svg>
  );
}

const I = {
  dashboard: svgIcon(<><rect x="2" y="2" width="5" height="5" rx="1" /><rect x="9" y="2" width="5" height="5" rx="1" /><rect x="2" y="9" width="5" height="5" rx="1" /><rect x="9" y="9" width="5" height="5" rx="1" /></>),
  users: svgIcon(<><circle cx="6" cy="5.5" r="2" /><path d="M2 13c0-2.2 1.8-4 4-4s4 1.8 4 4" /><circle cx="11.5" cy="5" r="1.5" /><path d="M10 13c.2-1.6 1.4-3 3-3" /></>),
  bolt: svgIcon(<path d="M9 2 4 9h3l-1 5 5-7H8l1-5z" fill="currentColor" stroke="none" />),
  globe: svgIcon(<><circle cx="8" cy="8" r="5.5" /><path d="M2.5 8h11M8 2.5c1.8 2 2.8 4.5 2.8 5.5S9.8 11.5 8 13.5M8 2.5C6.2 4.5 5.2 7 5.2 8s1 3.5 2.8 5.5" /></>),
  shield: svgIcon(<path d="M8 2 3 4v4c0 3 2.2 5.2 5 6 2.8-.8 5-3 5-6V4L8 2z" />),
  key: svgIcon(<><circle cx="5.5" cy="10.5" r="2.5" /><path d="M8 8l6-6M11 2l3 3M10 3l1.5 1.5" /></>),
  database: svgIcon(<><ellipse cx="8" cy="4.5" rx="5" ry="2" /><path d="M3 4.5v7c0 1.1 2.2 2 5 2s5-.9 5-2v-7M3 8c0 1.1 2.2 2 5 2s5-.9 5-2" /></>),
  scroll: svgIcon(<><path d="M4 3h6a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V3z" /><path d="M6 3v10a2 2 0 0 0 2 2h4" /></>),
  caret: svgIcon(<path d="m6 4 4 4-4 4" />),
  cog: svgIcon(<><circle cx="8" cy="8" r="2" /><path d="M8 1.5v1.2M8 13.3V15M1.5 8h1.2M13.3 8H15M3.4 3.4l.9.9M11.7 11.7l.9.9M3.4 12.6l.9-.9M11.7 4.3l.9-.9" /></>),
  search: svgIcon(<><circle cx="7" cy="7" r="4" /><path d="m10.5 10.5 3 3" /></>),
  bell: svgIcon(<><path d="M4 6.5a4 4 0 0 1 8 0c0 4 1.5 5 2 5H2c.5 0 2-1 2-5z" /><path d="M6.5 13a1.5 1.5 0 0 0 3 0" /></>),
  external: svgIcon(<><path d="M6 3h7v7M13 3 6 10M9 3H3v10h10V9" /></>),
};

function Badge({ children, variant, dot, className = "" }) {
  const cls = ["badge", variant, className].filter(Boolean).join(" ");
  return (
    <span className={cls}>
      {dot ? <span className="dot" /> : null}
      {children}
    </span>
  );
}

function SystemHealth() {
  const providers = (window.AK_DATA && window.AK_DATA.PROVIDERS) || [];
  const active = providers.filter((p) => p.active);

  if (!active.length) {
    return <Badge variant="warn" dot>no providers</Badge>;
  }

  const degraded = active.filter((p) => p.health !== "ok").length;
  const summary = degraded
    ? `${degraded} provider${degraded === 1 ? "" : "s"} degraded`
    : `${active.length} provider${active.length === 1 ? "" : "s"} healthy`;

  return (
    <div className="row" style={{ gap: 6 }} title={active.map((p) => `${p.name}: ${p.health}`).join("\n")}>
      <Badge variant={degraded ? "warn" : "ok"} dot className={degraded ? "live" : ""}>
        {summary}
      </Badge>
    </div>
  );
}

function Table({ children, className = "" }) {
  return <table className={["t", className].filter(Boolean).join(" ")}>{children}</table>;
}

function Th({ children, className = "", ...rest }) {
  return (
    <th className={className} {...rest}>
      {children}
    </th>
  );
}

function Td({ children, className = "", ...rest }) {
  return (
    <td className={className} {...rest}>
      {children}
    </td>
  );
}

function Modal({ open, onClose, title, subtitle, children, footer }) {
  const dialogRef = useRef(null);
  useOverlayFocus(dialogRef, open);

  useEffect(() => {
    if (!open) return undefined;
    const onKey = (e) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div
      className="modal-back"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="modal-title"
        tabIndex={-1}
        // NOTE: static id "modal-title" is safe for this prototype because
        // only one Modal is ever open at a time (no stacked/nested modal
        // use-case). If nested modals are added, switch to a unique id
        // per instance (e.g. via useId() or a prop).
      >
        <div className="modal-head">
          <div>
            <h2 id="modal-title">{title}</h2>
            {subtitle ? <div className="sub">{subtitle}</div> : null}
          </div>
        </div>
        <div className="modal-body">{children}</div>
        {footer ? <div className="modal-foot">{footer}</div> : null}
      </div>
    </div>
  );
}

function ConfirmDialog({
  open,
  onClose,
  onConfirm,
  title,
  message,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  danger = false,
}) {
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={title}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>
            {cancelLabel}
          </button>
          <button
            type="button"
            className={`btn ${danger ? "danger" : "primary"}`}
            onClick={() => {
              onConfirm();
              onClose();
            }}
          >
            {confirmLabel}
          </button>
        </>
      }
    >
      <div>{message}</div>
    </Modal>
  );
}

function TypedConfirm({
  open,
  onClose,
  onConfirm,
  title,
  message,
  expected,
  confirmLabel = "Confirm",
  placeholder,
}) {
  const [input, setInput] = useState("");
  const match = input === expected;

  useEffect(() => {
    if (!open) setInput("");
  }, [open]);

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={title}
      footer={
        <>
          <button type="button" className="btn" onClick={onClose}>
            Cancel
          </button>
          <button
            type="button"
            className="btn danger"
            disabled={!match}
            onClick={() => {
              onConfirm();
              onClose();
            }}
          >
            {confirmLabel}
          </button>
        </>
      }
    >
      <div>{message}</div>
      <div className="field">
        <label>
          Type <code>{expected}</code> to confirm
        </label>
        <input
          className="input"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder={placeholder || expected}
          autoFocus
        />
      </div>
    </Modal>
  );
}

function Drawer({ open, onClose, title, children, footer }) {
  const panelRef = useRef(null);
  useOverlayFocus(panelRef, open);

  useEffect(() => {
    if (!open) return undefined;
    const onKey = (e) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!open) return null;

  return (
    <div className="drawer-back">
      <div className="drawer-scrim" onClick={onClose} aria-hidden="true" />
      <aside
        ref={panelRef}
        className="drawer"
        role="dialog"
        aria-modal="true"
        aria-labelledby="drawer-title"
        tabIndex={-1}
        // NOTE: static id "drawer-title" is safe because only one Drawer is
        // open at a time in this prototype. Use unique ids if stacked drawers
        // are ever introduced.
      >
        <div className="drawer-head">
          <h2 id="drawer-title">{title}</h2>
          <div style={{ flex: 1 }} />
          <button type="button" className="icon-btn" aria-label="Close drawer" onClick={onClose}>
            ×
          </button>
        </div>
        <div className="drawer-body">{children}</div>
        {footer ? <div className="drawer-foot">{footer}</div> : null}
      </aside>
    </div>
  );
}

window.I = I;
window.SystemHealth = SystemHealth;
window.Badge = Badge;
window.Table = Table;
window.Th = Th;
window.Td = Td;
window.Modal = Modal;
window.ConfirmDialog = ConfirmDialog;
window.TypedConfirm = TypedConfirm;
window.Drawer = Drawer;
