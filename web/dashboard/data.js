// AgentKeeper mock data layer
// Generates realistic but fictional clients/roles/secrets/audit data.

(function () {
  function uuid(seed) {
    let h = 2166136261;
    for (let i = 0; i < seed.length; i++) {
      h ^= seed.charCodeAt(i);
      h = Math.imul(h, 16777619);
    }
    const hex = (Math.abs(h)).toString(16).padStart(8, "0");
    return `${hex}-${hex.slice(0,4)}-4${hex.slice(1,4)}-a${hex.slice(0,3)}-${hex}${hex.slice(0,4)}`;
  }

  const ENVIRONMENTS = [
    { id: "prod", name: "Production",  description: "Live customer traffic. Strictly limited access.", color: "danger", providers: ["openbao-prod"], createdAt: "2026-03-01" },
    { id: "stg",  name: "Staging",     description: "Pre-prod mirrors. Used for release verification.", color: "warn",   providers: ["openbao-stg"],  createdAt: "2026-03-01" },
    { id: "dev",  name: "Development", description: "Local-friendly sandbox with relaxed policies.",    color: "info",   providers: ["file-local"],   createdAt: "2026-03-01" },
  ];

  const ROLES = [
    { id: uuid("role-admin"),    name: "admin",        description: "Full access — manage clients, roles, providers, secrets.", created: "2026-03-12", builtin: true,  scope: "*"                  },
    { id: uuid("role-read-all"), name: "read-all",     description: "Read every secret across every environment. Audit/SRE.",   created: "2026-03-12", builtin: true,  scope: "*"                  },
    { id: uuid("role-reader"),   name: "reader",       description: "Read-only access to allowed secret paths.",                created: "2026-03-12", builtin: true,  scope: ["prod","stg","dev"] },
    { id: uuid("role-writer"),   name: "writer",       description: "Read + write secrets within allowed paths.",                created: "2026-03-12", builtin: true,  scope: ["stg","dev"]        },
    { id: uuid("role-ci"),       name: "ci-deploy",    description: "Used by CI pipelines to fetch deploy-time credentials.",   created: "2026-04-21", builtin: false, scope: ["prod","stg"]       },
    { id: uuid("role-payments"), name: "payments-svc", description: "Internal payments services; PCI-scoped paths.",            created: "2026-04-28", builtin: false, scope: ["prod"]             },
  ];

  const PROVIDERS = [
    { id: "openbao-prod", type: "openbao", name: "OpenBao — Production",  health: "ok",  address: "https://openbao.prod.internal:8200", kvMount: "kv", kvVersion: "v2", pathPrefix: "agentkeeper",  authMethod: "jwt",     namespace: "admin/prod/secret-broker", secrets: 142, active: true },
    { id: "openbao-stg",  type: "openbao", name: "OpenBao — Staging",     health: "warn",address: "https://openbao.stg.internal:8200",  kvMount: "kv", kvVersion: "v2", pathPrefix: "agentkeeper",  authMethod: "approle", namespace: "admin/stg/secret-broker",  secrets: 48,  active: true },
    { id: "file-local",   type: "file",    name: "Filesystem — Dev",      health: "ok",  address: "/var/lib/agentkeeper/secrets",       kvMount: "—",  kvVersion: "—",  pathPrefix: "",            authMethod: "—",       namespace: "",                         secrets: 11,  active: false },
  ];

  const CLIENTS = [
    { id: uuid("c-payments"),  displayName: "payments-svc",           status: "active",    roles: ["payments-svc","reader"],   sessions: 3, apiKeys: 2, lastSeen: "12s ago",   created: "2026-03-14", env: "prod"  },
    { id: uuid("c-checkout"),  displayName: "checkout-orchestrator",  status: "active",    roles: ["writer","reader"],         sessions: 5, apiKeys: 1, lastSeen: "2m ago",    created: "2026-03-18", env: "prod"  },
    { id: uuid("c-orders"),    displayName: "orders-worker",          status: "active",    roles: ["reader"],                  sessions: 2, apiKeys: 1, lastSeen: "47s ago",   created: "2026-03-20", env: "prod"  },
    { id: uuid("c-claude"),    displayName: "claude-agent-eu",        status: "active",    roles: ["reader"],                  sessions: 1, apiKeys: 1, lastSeen: "5s ago",    created: "2026-04-02", env: "prod"  },
    { id: uuid("c-ci-deploy"), displayName: "github-actions-deploy",  status: "active",    roles: ["ci-deploy","reader"],      sessions: 0, apiKeys: 3, lastSeen: "1h ago",    created: "2026-04-04", env: "prod"  },
    { id: uuid("c-analytics"), displayName: "analytics-etl",          status: "active",    roles: ["reader"],                  sessions: 4, apiKeys: 1, lastSeen: "31s ago",   created: "2026-04-12", env: "prod"  },
    { id: uuid("c-llm-bot"),   displayName: "llm-helpdesk-bot",       status: "suspended", roles: ["reader"],                  sessions: 0, apiKeys: 1, lastSeen: "3d ago",    created: "2026-04-15", env: "prod"  },
    { id: uuid("c-onboarding"),displayName: "onboarding-runner",      status: "active",    roles: ["writer","reader"],         sessions: 1, apiKeys: 1, lastSeen: "8m ago",    created: "2026-04-20", env: "stg"   },
    { id: uuid("c-staging"),   displayName: "staging-sandbox",        status: "active",    roles: ["admin"],                   sessions: 0, apiKeys: 2, lastSeen: "yesterday", created: "2026-04-22", env: "stg"   },
    { id: uuid("c-decom"),     displayName: "legacy-importer",        status: "deleted",   roles: [],                          sessions: 0, apiKeys: 0, lastSeen: "—",          created: "2026-02-01", env: "—"     },
  ];

  const PATH_RULES = {
    [CLIENTS[0].id]: [
      { pattern: "payments/*",      type: "prefix_wildcard", grantedBy: "ops@paperclip.co", grantedAt: "2026-03-14" },
      { pattern: "stripe/webhook-secret", type: "exact",     grantedBy: "ops@paperclip.co", grantedAt: "2026-03-20" },
      { pattern: "datadog/api-key", type: "exact",           grantedBy: "ops@paperclip.co", grantedAt: "2026-04-09" },
    ],
    [CLIENTS[1].id]: [
      { pattern: "checkout/*",      type: "prefix_wildcard", grantedBy: "ops@paperclip.co", grantedAt: "2026-03-18" },
      { pattern: "shared/redis-url",type: "exact",           grantedBy: "ops@paperclip.co", grantedAt: "2026-03-19" },
    ],
    [CLIENTS[3].id]: [
      { pattern: "ai/openai-key",   type: "exact",           grantedBy: "noah@paperclip.co", grantedAt: "2026-04-02" },
      { pattern: "ai/anthropic-key",type: "exact",           grantedBy: "noah@paperclip.co", grantedAt: "2026-04-02" },
      { pattern: "shared/redis-url",type: "exact",           grantedBy: "noah@paperclip.co", grantedAt: "2026-04-02" },
    ],
  };

  const SESSIONS = {
    [CLIENTS[0].id]: [
      { id: uuid("s1"),  tokenHash: "9f4e2…7b3a", apiKeyPrefix: "agk_live_8N2P", createdAt: "12s ago",  expiresAt: "in 4m 48s", lastActivity: "12s ago",  source: "MCP / pod-broker-7d8c4", status: "active"  },
      { id: uuid("s2"),  tokenHash: "1c20a…ee92", apiKeyPrefix: "agk_live_Hf9Q", createdAt: "3m ago",   expiresAt: "in 1m 32s", lastActivity: "47s ago",  source: "MCP / pod-broker-7d8c4", status: "active"  },
      { id: uuid("s3"),  tokenHash: "8be11…02ff", apiKeyPrefix: "agk_live_8N2P", createdAt: "1h ago",   expiresAt: "expired",   lastActivity: "58m ago",  source: "HTTP / curl-cron-runner", status: "expired" },
    ],
    [CLIENTS[1].id]: [
      { id: uuid("s4"),  tokenHash: "44a8c…b1d0", apiKeyPrefix: "agk_live_Kw2R", createdAt: "1m ago",   expiresAt: "in 3m 50s", lastActivity: "8s ago",   source: "HTTP / kube-pod-checkout-6f", status: "active"  },
      { id: uuid("s5"),  tokenHash: "22f01…aa3c", apiKeyPrefix: "agk_live_Kw2R", createdAt: "5m ago",   expiresAt: "expired",   lastActivity: "5m ago",   source: "HTTP / kube-pod-checkout-6f", status: "expired" },
      { id: uuid("s14"), tokenHash: "d9c44…11a8", apiKeyPrefix: "agk_live_Kw2R", createdAt: "9m ago",   expiresAt: "expired",   lastActivity: "9m ago",   source: "HTTP / kube-pod-checkout-6f", status: "expired" },
      { id: uuid("s15"), tokenHash: "a2b31…f7e2", apiKeyPrefix: "agk_live_Kw2R", createdAt: "14m ago",  expiresAt: "expired",   lastActivity: "13m ago",  source: "HTTP / kube-pod-checkout-6f", status: "revoked" },
      { id: uuid("s16"), tokenHash: "3e7cc…9d41", apiKeyPrefix: "agk_live_Kw2R", createdAt: "21m ago",  expiresAt: "expired",   lastActivity: "21m ago",  source: "HTTP / kube-pod-checkout-6f", status: "expired" },
    ],
    [CLIENTS[2].id]: [
      { id: uuid("s6"),  tokenHash: "f3a12…8c4d", apiKeyPrefix: "agk_live_M7sX", createdAt: "47s ago",  expiresAt: "in 4m 13s", lastActivity: "47s ago",  source: "MCP / pod-worker-3b2c1", status: "active"  },
      { id: uuid("s7"),  tokenHash: "9b341…7a22", apiKeyPrefix: "agk_live_M7sX", createdAt: "2m ago",   expiresAt: "in 2m 58s", lastActivity: "1m ago",   source: "MCP / pod-worker-3b2c1", status: "active"  },
    ],
    [CLIENTS[3].id]: [
      { id: uuid("s8"),  tokenHash: "cc213…f01b", apiKeyPrefix: "agk_live_P3nY", createdAt: "5s ago",   expiresAt: "in 4m 55s", lastActivity: "5s ago",   source: "MCP / claude-desktop", status: "active"  },
    ],
    [CLIENTS[5].id]: [
      { id: uuid("s9"),  tokenHash: "7e91a…d3c8", apiKeyPrefix: "agk_live_Q9vZ", createdAt: "31s ago",  expiresAt: "in 4m 29s", lastActivity: "31s ago",  source: "HTTP / analytics-runner", status: "active"  },
      { id: uuid("s10"), tokenHash: "2a44b…e1f9", apiKeyPrefix: "agk_live_Q9vZ", createdAt: "3m ago",   expiresAt: "in 1m 48s", lastActivity: "2m ago",   source: "HTTP / analytics-runner", status: "active"  },
      { id: uuid("s11"), tokenHash: "bb091…4d7a", apiKeyPrefix: "agk_live_Q9vZ", createdAt: "8m ago",   expiresAt: "expired",   lastActivity: "8m ago",   source: "HTTP / analytics-runner", status: "expired" },
      { id: uuid("s12"), tokenHash: "1f339…aa2c", apiKeyPrefix: "agk_live_Q9vZ", createdAt: "22m ago",  expiresAt: "expired",   lastActivity: "18m ago",  source: "HTTP / analytics-runner", status: "expired" },
    ],
    [CLIENTS[7].id]: [
      { id: uuid("s13"), tokenHash: "5c882…b33e", apiKeyPrefix: "agk_live_T6mK", createdAt: "8m ago",   expiresAt: "in 0m 42s", lastActivity: "8m ago",   source: "MCP / onboarding-svc",  status: "active"  },
    ],
  };

  const API_KEYS = {
    [CLIENTS[0].id]: [
      { id: uuid("k1"), prefix: "agk_live_8N2P",  createdAt: "2026-03-14", lastUsed: "12s ago",  createdBy: "ops@paperclip.co",  status: "active"  },
      { id: uuid("k2"), prefix: "agk_live_Hf9Q",  createdAt: "2026-04-02", lastUsed: "1h ago",   createdBy: "noah@paperclip.co", status: "active"  },
    ],
    [CLIENTS[4].id]: [
      { id: uuid("k3"), prefix: "agk_live_W3aZ",  createdAt: "2026-04-04", lastUsed: "1h ago",   createdBy: "ops@paperclip.co",  status: "active"  },
      { id: uuid("k4"), prefix: "agk_live_4Mqp",  createdAt: "2026-04-10", lastUsed: "23h ago",  createdBy: "ops@paperclip.co",  status: "active"  },
      { id: uuid("k5"), prefix: "agk_live_RZ8x",  createdAt: "2026-03-01", lastUsed: "2 weeks ago", createdBy: "ops@paperclip.co", status: "revoked" },
    ],
  };

  const SECRETS = [
    { path: "payments/stripe-publishable",   provider: "openbao-prod", updatedAt: "3d ago",     rotated: "12d ago", version: 4, allow: { reader:false, writer:true,  admin:true, "ci-deploy": false, "payments-svc": true } },
    { path: "payments/stripe-secret",        provider: "openbao-prod", updatedAt: "1d ago",     rotated: "1d ago",  version: 11, allow: { reader:false, writer:false, admin:true, "ci-deploy": false, "payments-svc": true } },
    { path: "payments/db-password",          provider: "openbao-prod", updatedAt: "9h ago",     rotated: "9h ago",  version: 22, allow: { reader:false, writer:false, admin:true, "ci-deploy": false, "payments-svc": true } },
    { path: "checkout/jwt-signing-key",      provider: "openbao-prod", updatedAt: "2 weeks ago",rotated: "2 weeks ago", version: 3, allow: { reader:false, writer:true,  admin:true, "ci-deploy": false, "payments-svc": false } },
    { path: "checkout/sendgrid-api",         provider: "openbao-prod", updatedAt: "5d ago",     rotated: "60d ago", version: 1, allow: { reader:true, writer:true,  admin:true, "ci-deploy": false, "payments-svc": false } },
    { path: "shared/redis-url",              provider: "openbao-prod", updatedAt: "21d ago",    rotated: "21d ago", version: 2, allow: { reader:true,  writer:true,  admin:true, "ci-deploy": true,  "payments-svc": true  } },
    { path: "shared/postgres-readonly",      provider: "openbao-prod", updatedAt: "1h ago",     rotated: "30d ago", version: 6, allow: { reader:true,  writer:true,  admin:true, "ci-deploy": false, "payments-svc": false } },
    { path: "ai/openai-key",                 provider: "openbao-prod", updatedAt: "11h ago",    rotated: "11h ago", version: 7, allow: { reader:true,  writer:true,  admin:true, "ci-deploy": false, "payments-svc": false } },
    { path: "ai/anthropic-key",              provider: "openbao-prod", updatedAt: "11h ago",    rotated: "11h ago", version: 7, allow: { reader:true,  writer:true,  admin:true, "ci-deploy": false, "payments-svc": false } },
    { path: "datadog/api-key",               provider: "openbao-prod", updatedAt: "2 months ago", rotated: "2 months ago", version: 1, allow: { reader:false, writer:false, admin:true, "ci-deploy": true,  "payments-svc": true } },
    { path: "ops/ssh-deploy-key",            provider: "openbao-prod", updatedAt: "37d ago",    rotated: "37d ago", version: 2, allow: { reader:false, writer:false, admin:true, "ci-deploy": true,  "payments-svc": false } },
    { path: "ops/github-pat",                provider: "openbao-prod", updatedAt: "7d ago",     rotated: "92d ago", version: 1, allow: { reader:false, writer:false, admin:true, "ci-deploy": true,  "payments-svc": false } },
    { path: "stripe/webhook-secret",         provider: "openbao-prod", updatedAt: "120d ago",   rotated: "120d ago", version: 1, allow: { reader:false, writer:false, admin:true, "ci-deploy": false, "payments-svc": true } },
    { path: "analytics/bigquery-sa",         provider: "openbao-stg",  updatedAt: "3h ago",     rotated: "3h ago",  version: 4, allow: { reader:true,  writer:true,  admin:true, "ci-deploy": true,  "payments-svc": false } },
  ];

  const AUDIT = [
    { t: "10:42:03", actor: { name: "claude-agent-eu", type: "agent",  role: "reader" }, action: "secret.read",       target: "ai/anthropic-key",      result: "success", source: "secret-broker",  cid: "req-3f81a" },
    { t: "10:42:01", actor: { name: "claude-agent-eu", type: "agent",  role: "reader" }, action: "session.validate",  target: "session/9f4e2…7b3a",    result: "success", source: "session-manager", cid: "req-3f81a" },
    { t: "10:41:58", actor: { name: "payments-svc",    type: "client", role: "payments-svc" }, action: "secret.read", target: "payments/stripe-secret", result: "success", source: "secret-broker",  cid: "req-7b1a3" },
    { t: "10:41:42", actor: { name: "checkout-orch.",  type: "client", role: "writer" }, action: "secret.read",       target: "checkout/sendgrid-api", result: "success", source: "secret-broker",  cid: "req-7b1aa" },
    { t: "10:41:14", actor: { name: "ops@paperclip.co",type: "operator", role: "admin" }, action: "operator.client.create", target: "client/onboarding-runner", result: "success", source: "client-admin", cid: "req-12c8e" },
    { t: "10:40:55", actor: { name: "llm-helpdesk-bot",type: "agent",  role: "reader" }, action: "authz.evaluate",    target: "ops/github-pat",        result: "denied",  source: "secret-broker",  cid: "req-19af0", reason: "no matching path rule" },
    { t: "10:40:32", actor: { name: "orders-worker",   type: "client", role: "reader" }, action: "secret.read",       target: "shared/postgres-readonly", result: "success", source: "secret-broker", cid: "req-2280c" },
    { t: "10:40:19", actor: { name: "payments-svc",    type: "client", role: "payments-svc" }, action: "session.create", target: "session/1c20a…ee92",  result: "success", source: "session-manager", cid: "req-2280b" },
    { t: "10:39:50", actor: { name: "ops@paperclip.co",type: "operator", role: "admin" }, action: "operator.pathrule.grant", target: "payments-svc → stripe/webhook-secret", result: "success", source: "client-admin", cid: "req-2280a" },
    { t: "10:39:31", actor: { name: "checkout-orch.",  type: "client", role: "writer" }, action: "secret.read",       target: "checkout/jwt-signing-key", result: "success", source: "secret-broker", cid: "req-22808" },
    { t: "10:39:11", actor: { name: "ci-deploy",       type: "client", role: "ci-deploy" }, action: "secret.read",    target: "ops/ssh-deploy-key",    result: "success", source: "secret-broker",  cid: "req-22802" },
    { t: "10:38:44", actor: { name: "analytics-etl",   type: "client", role: "reader" }, action: "secret.read",       target: "analytics/bigquery-sa", result: "success", source: "secret-broker",  cid: "req-22800" },
    { t: "10:38:19", actor: { name: "ops@paperclip.co",type: "operator", role: "admin" }, action: "operator.apikey.create", target: "client/github-actions-deploy", result: "success", source: "session-manager", cid: "req-227aa" },
    { t: "10:37:58", actor: { name: "unknown",         type: "agent",  role: "—" }, action: "session.validate",       target: "session/—",             result: "error",   source: "session-manager", cid: "req-227a8", reason: "token not found" },
    { t: "10:37:12", actor: { name: "orders-worker",   type: "client", role: "reader" }, action: "secret.read",       target: "shared/redis-url",      result: "success", source: "secret-broker",  cid: "req-227a4" },
    { t: "10:36:50", actor: { name: "claude-agent-eu", type: "agent",  role: "reader" }, action: "secret.read",       target: "ai/openai-key",         result: "success", source: "secret-broker",  cid: "req-227a0" },
  ];

  function trailFor(client) {
    return [
      { t: "10:42:01", action: "secret.read", target: "shared/redis-url", result: "success" },
      { t: "10:41:42", action: "secret.read", target: client.roles.includes("payments-svc") ? "payments/stripe-secret" : "shared/postgres-readonly", result: "success" },
      { t: "10:41:14", action: "session.validate", target: "session", result: "success" },
      { t: "10:40:55", action: "session.create", target: "session", result: "success" },
      { t: "09:58:11", action: "authz.evaluate", target: "ops/github-pat", result: "denied" },
      { t: "09:42:00", action: "secret.read", target: "datadog/api-key", result: "success" },
      { t: "09:14:11", action: "apikey.rotate", target: "agk_live_8N2P", result: "success" },
    ];
  }

  window.AK_DATA = { ROLES, CLIENTS, PROVIDERS, ENVIRONMENTS, PATH_RULES, SESSIONS, API_KEYS, SECRETS, AUDIT, trailFor };
})();
