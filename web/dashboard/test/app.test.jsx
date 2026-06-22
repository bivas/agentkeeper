import { describe, it, expect, beforeAll } from "vitest";
import React from "react";
import * as ReactDOMClient from "react-dom/client";
import { act } from "@testing-library/react";

// app.jsx is a classic <script>-loaded module: it reads React / ReactDOM and a
// handful of component globals (icons, the tweaks panel, the page components)
// off the global scope, then self-mounts <App/> into #root. The committed repo
// is missing those sibling modules, so we stand up minimal stubs to exercise
// the parts that DO live in app.jsx: App routing, Sidebar, Topbar, pageLabel,
// and applyTweaks. See docs/testing.md §UI gates for the documented gap.
function installRuntimeStubs() {
  globalThis.React = React;
  globalThis.ReactDOM = ReactDOMClient;

  // Any icon access yields a harmless text marker.
  globalThis.I = new Proxy({}, { get: () => "·" });

  // Hook stub: seed React state from the supplied tweak defaults.
  globalThis.useTweaks = (defaults) => {
    const [t, setT] = React.useState(defaults);
    return [t, (k, v) => setT((s) => ({ ...s, [k]: v }))];
  };

  const Passthrough = ({ children }) =>
    React.createElement(React.Fragment, null, children ?? null);
  globalThis.TweaksPanel = Passthrough;
  globalThis.TweakSection = Passthrough;
  globalThis.TweakRadio = () => null;
  globalThis.TweakColor = () => null;
  globalThis.TweakToggle = () => null;
  globalThis.SystemHealth = () =>
    React.createElement("div", { "data-testid": "system-health" }, "health");

  const makePage = (name) => () =>
    React.createElement("div", { "data-testid": `page-${name}` }, `${name}-page`);
  globalThis.OverviewPage = makePage("overview");
  globalThis.ClientsPage = makePage("clients");
  globalThis.SessionsPage = makePage("sessions");
  globalThis.EnvironmentsPage = makePage("environments");
  globalThis.RolesPage = makePage("roles");
  globalThis.SecretsPage = makePage("secrets");
  globalThis.ProviderPage = makePage("provider");
  globalThis.AuditPage = makePage("audit");
}

beforeAll(async () => {
  installRuntimeStubs();
  await import("../data.js"); // Sidebar/Topbar read window.AK_DATA.

  const root = document.createElement("div");
  root.id = "root";
  document.body.appendChild(root);

  await act(async () => {
    await import("../app.jsx"); // self-mounts <App/> into #root
  });
});

describe("app.jsx — application shell", () => {
  it("boots and renders the AgentKeeper chrome without throwing", () => {
    const text = document.getElementById("root").textContent;
    expect(text).toContain("AgentKeeper");
    expect(text).toContain("secrets broker");
    expect(text).toContain("paperclip-co");
  });

  it("defaults to the overview route (pageLabel + routing)", () => {
    const root = document.getElementById("root");
    expect(root.textContent).toContain("Overview");
    expect(root.querySelector('[data-testid="page-overview"]')).not.toBeNull();
  });

  it("applies the tweak defaults to <html> (applyTweaks side effect)", () => {
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(document.documentElement.dataset.density).toBe("comfy");
    expect(document.documentElement.style.getPropertyValue("--accent")).not.toBe("");
  });
});
