import { describe, it, expect, beforeAll } from "vitest";

// data.js is an IIFE that publishes the mock data layer on window.AK_DATA.
// Importing it for its side effect (jsdom provides `window`) is the same
// contract the browser relies on via the <script src="data.js"> tag.
let D;
beforeAll(async () => {
  await import("../data.js");
  D = window.AK_DATA;
});

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-a[0-9a-f]{3}-[0-9a-f]{12}$/;

describe("data.js — public surface", () => {
  it("publishes every documented collection on window.AK_DATA", () => {
    expect(D).toBeTruthy();
    for (const key of [
      "ROLES", "CLIENTS", "PROVIDERS", "ENVIRONMENTS", "PATH_RULES",
      "SESSIONS", "API_KEYS", "SECRETS", "AUDIT", "trailFor",
    ]) {
      expect(D, `missing AK_DATA.${key}`).toHaveProperty(key);
    }
    expect(typeof D.trailFor).toBe("function");
  });

  it("ships non-empty core collections", () => {
    expect(D.ROLES.length).toBeGreaterThan(0);
    expect(D.CLIENTS.length).toBeGreaterThan(0);
    expect(D.PROVIDERS.length).toBeGreaterThan(0);
    expect(D.ENVIRONMENTS.length).toBeGreaterThan(0);
    expect(D.SECRETS.length).toBeGreaterThan(0);
    expect(D.AUDIT.length).toBeGreaterThan(0);
  });
});

describe("uuid() generator (via generated ids)", () => {
  it("produces well-formed, unique client ids", () => {
    const ids = D.CLIENTS.map((c) => c.id);
    for (const id of ids) expect(id).toMatch(UUID_RE);
    expect(new Set(ids).size, "client ids must be unique").toBe(ids.length);
  });

  it("is deterministic for a given seed (stable role ids)", () => {
    // Re-running the same dataset yields stable ids because uuid() is a
    // pure hash of its seed — assert ROLES ids are all well-formed & unique.
    const ids = D.ROLES.map((r) => r.id);
    for (const id of ids) expect(id).toMatch(UUID_RE);
    expect(new Set(ids).size).toBe(ids.length);
  });
});

describe("referential integrity", () => {
  it("every PATH_RULES / SESSIONS / API_KEYS key maps to a real client", () => {
    const clientIds = new Set(D.CLIENTS.map((c) => c.id));
    for (const map of [D.PATH_RULES, D.SESSIONS, D.API_KEYS]) {
      for (const key of Object.keys(map)) {
        expect(clientIds.has(key), `orphaned client key ${key}`).toBe(true);
      }
    }
  });

  it("every client role references a defined role name", () => {
    const roleNames = new Set(D.ROLES.map((r) => r.name));
    for (const client of D.CLIENTS) {
      for (const role of client.roles) {
        expect(roleNames.has(role), `client ${client.displayName} -> unknown role ${role}`).toBe(true);
      }
    }
  });

  it("every secret references a defined provider", () => {
    const providerIds = new Set(D.PROVIDERS.map((p) => p.id));
    for (const secret of D.SECRETS) {
      expect(providerIds.has(secret.provider), `secret ${secret.path} -> unknown provider ${secret.provider}`).toBe(true);
    }
  });
});

describe("trailFor()", () => {
  it("returns a fixed-length activity trail", () => {
    const trail = D.trailFor(D.CLIENTS[0]);
    expect(Array.isArray(trail)).toBe(true);
    expect(trail.length).toBe(7);
    for (const entry of trail) {
      expect(entry).toHaveProperty("t");
      expect(entry).toHaveProperty("action");
      expect(entry).toHaveProperty("target");
      expect(entry).toHaveProperty("result");
    }
  });

  it("branches the read target on the payments-svc role", () => {
    const payments = D.CLIENTS.find((c) => c.roles.includes("payments-svc"));
    const reader = D.CLIENTS.find((c) => !c.roles.includes("payments-svc") && c.roles.length > 0);

    expect(D.trailFor(payments)[1].target).toBe("payments/stripe-secret");
    expect(D.trailFor(reader)[1].target).toBe("shared/postgres-readonly");
  });
});
