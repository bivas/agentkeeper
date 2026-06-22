/* global React, ReactDOM, I, OverviewPage, ClientsPage, SessionsPage, EnvironmentsPage,
   RolesPage, SecretsPage, ProviderPage, AuditPage,
   TweaksPanel, useTweaks, TweakSection, TweakRadio, TweakColor, TweakToggle */

const { useState, useEffect } = React;

const TWEAK_DEFAULTS = /*EDITMODE-BEGIN*/{
  "density": "comfy",
  "theme": "light",
  "accent": "#1aa7b3"
}/*EDITMODE-END*/;

const ACCENT_PRESETS = {
  "#1aa7b3": { a: "oklch(0.65 0.11 200)", strong: "oklch(0.55 0.13 200)", soft: "oklch(0.94 0.025 200)" },
  "#5b8def": { a: "oklch(0.66 0.13 250)", strong: "oklch(0.56 0.15 250)", soft: "oklch(0.94 0.03 250)"  },
  "#9b7dff": { a: "oklch(0.66 0.14 290)", strong: "oklch(0.56 0.16 290)", soft: "oklch(0.95 0.03 290)"  },
  "#e8744f": { a: "oklch(0.68 0.15 45)",  strong: "oklch(0.58 0.17 45)",  soft: "oklch(0.96 0.04 45)"   },
};

function applyTweaks(t) {
  const root = document.documentElement;
  root.dataset.theme   = t.theme === "dark" ? "dark" : "light";
  root.dataset.density = t.density;
  const preset = ACCENT_PRESETS[t.accent] || ACCENT_PRESETS["#1aa7b3"];
  root.style.setProperty("--accent", preset.a);
  root.style.setProperty("--accent-strong", preset.strong);
  root.style.setProperty("--accent-soft", preset.soft);
}

function App() {
  const [t, setTweak] = useTweaks(TWEAK_DEFAULTS);
  useEffect(() => applyTweaks(t), [t]);

  // route: { page, clientId?, tab?, correlationId?, targetId? }
  const [route, setRoute] = useState({ page: "overview" });
  const goto = (page, extra = {}) => setRoute({ page, ...extra });

  return (
    <div className="app" data-screen-label={pageLabel(route.page)}>
      <Sidebar route={route} goto={goto}/>
      <div className="main">
        <Topbar route={route} goto={goto} t={t}/>
        <div className="content">
          {route.page === "overview"     && <OverviewPage     goto={goto}/>}
          {route.page === "clients"      && <ClientsPage      goto={goto} route={route}/>}
          {route.page === "sessions"     && <SessionsPage     goto={goto} route={route}/>}
          {route.page === "environments" && <EnvironmentsPage goto={goto}/>}
          {route.page === "roles"        && <RolesPage        goto={goto}/>}
          {route.page === "secrets"      && <SecretsPage      goto={goto}/>}
          {route.page === "provider"     && <ProviderPage     goto={goto}/>}
          {route.page === "audit"        && <AuditPage        goto={goto} route={route}/>}
        </div>
      </div>
      <TweaksPanel title="Tweaks">
        <TweakSection label="Appearance">
          <TweakRadio  label="Theme"   value={t.theme}   onChange={v=>setTweak("theme", v)}   options={["light","dark"]}/>
          <TweakRadio  label="Density" value={t.density} onChange={v=>setTweak("density", v)} options={["comfy","compact"]}/>
          <TweakColor  label="Accent"  value={t.accent}  onChange={v=>setTweak("accent", v)}  options={Object.keys(ACCENT_PRESETS)}/>
        </TweakSection>
      </TweaksPanel>
    </div>
  );
}

function pageLabel(p) {
  const map = {
    overview: "Overview", clients: "Clients", sessions: "Sessions",
    environments: "Environments", roles: "Roles", secrets: "Secrets",
    provider: "Providers", audit: "Audit log",
  };
  return map[p] || p;
}

function Sidebar({ route, goto }) {
  const D = window.AK_DATA;
  const totalActiveSessions = D.CLIENTS.reduce((sum, c) => {
    const sess = D.SESSIONS[c.id] || [];
    return sum + sess.filter(s => s.status === "active").length;
  }, 0);

  const items = [
    { id: "overview",     label: "Overview",     icon: I.dashboard },
    { id: "clients",      label: "Clients",      icon: I.users,    count: D.CLIENTS.filter(c=>c.status==="active").length },
    { id: "sessions",     label: "Sessions",     icon: I.bolt,     count: totalActiveSessions },
    { id: "environments", label: "Environments", icon: I.globe,    count: D.ENVIRONMENTS.length },
    { id: "roles",        label: "Roles",        icon: I.shield,   count: D.ROLES.length },
    { id: "secrets",      label: "Secrets",      icon: I.key,      count: D.SECRETS.length },
  ];
  const admin = [
    { id: "provider", label: "Providers",  icon: I.database,  count: D.PROVIDERS.length },
    { id: "audit",    label: "Audit log",  icon: I.scroll },
  ];

  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <div className="brand-mark">A</div>
        <div className="brand-text">AgentKeeper<small>secrets broker</small></div>
      </div>
      <div className="env-pill">
        <span className="dot"/>
        <span className="name">paperclip-co</span>
        <span className="role">prod</span>
        <span className="caret">{I.caret}</span>
      </div>

      <nav className="nav">
        <div className="nav-section">Workspace</div>
        {items.map(it => (
          <a key={it.id} className={route.page===it.id?"active":""} onClick={()=>goto(it.id)}>
            <span className="ico">{it.icon}</span>
            <span>{it.label}</span>
            {it.count!=null ? <span className="count">{it.count}</span> : null}
          </a>
        ))}
        <div className="nav-section">Administration</div>
        {admin.map(it => (
          <a key={it.id} className={route.page===it.id?"active":""} onClick={()=>goto(it.id)}>
            <span className="ico">{it.icon}</span>
            <span>{it.label}</span>
            {it.count!=null ? <span className="count">{it.count}</span> : null}
          </a>
        ))}
      </nav>

      <div className="sidebar-foot">
        <span className="avatar" style={{background:"linear-gradient(135deg, oklch(0.72 0.08 200), oklch(0.55 0.12 240))"}}>NB</span>
        <div style={{flex: 1, minWidth: 0}}>
          <div className="name">Noa Ben-David</div>
          <div className="email">noa@paperclip.co</div>
        </div>
        <button className="icon-btn">{I.cog}</button>
      </div>
    </aside>
  );
}

function Topbar({ route, goto, t }) {
  const D = window.AK_DATA;
  let crumbs = [pageLabel(route.page)];
  if (route.page === "clients" && route.clientId) {
    const c = D.CLIENTS.find(x => x.id === route.clientId);
    crumbs = ["Clients", c?.displayName || "—"];
  }
  return (
    <header className="topbar">
      <span className="design-ref-label" title="Non-shipping prototype — mock data only">design reference · mock data</span>
      <div className="crumbs">
        {crumbs.map((c, i) => (
          <React.Fragment key={i}>
            {i > 0 ? <span className="sep">/</span> : null}
            <span className={i===crumbs.length-1 ? "here" : ""}>{c}</span>
          </React.Fragment>
        ))}
      </div>
      <div className="spacer"/>
      <SystemHealth/>
      <div className="search">
        {I.search}
        <input placeholder="Search clients, secrets, audit events…"/>
        <span className="kbd">⌘K</span>
      </div>
      <button className="icon-btn" title="Notifications">{I.bell}</button>
      <button className="icon-btn" title="Help">{I.external}</button>
    </header>
  );
}

ReactDOM.createRoot(document.getElementById("root")).render(<App/>);
