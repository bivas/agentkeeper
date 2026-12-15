# Dashboard Mockup Parity — Gap Analysis

**Question answered:** Does the existing `dashboard-parity` GitHub issue tree fully cover
everything needed to make the real dashboard (`web/dashboard/`) look and behave **exactly**
like the mockup (`examples/mockup/`) with all data wired — and if not, what is missing?

**Method.** The requirement checklist was enumerated from
[`A-target-spec.md`](./A-target-spec.md) (authoritative) + the mockup source, grouped into 10
areas (design system, global shell, and the 7 pages + client-detail tabs, + cross-cutting).
Four parallel read-only Composer-2.5 scanner subagents mapped every requirement to a covering
issue (out of the 149-issue corpus `#45–#193`) or flagged a **GAP**; every flagged gap was then
verified by hand against the actual issue bodies before any issue was created. The mockup's
**§7 "prototype-only shortcuts"** were explicitly excluded from the requirement set.

**Outcome.** **8 genuine gaps** were found and filed as new sub-issues **#194–#201**, each
labelled `enhancement, dashboard-parity, gap, area:*` and natively linked under its most-relevant
parent epic. Corpus after remediation: **157** `dashboard-parity` issues. A second validation
round was not required — the new issues are leaf work-items and introduce no new uncovered
requirements.

**Verdict:** ✅ With #194–#201 added, the issue tree — **if fully implemented** — yields a
dashboard that is functionally complete and matches the mockup, subject only to the intentional
§7 prototype shortcuts and the one already-tracked hard dependency (a metrics/time-series
backend, #72).

---

## 1. Gaps found & issues created

| # | Gap | Area | Title | Parent epic |
|---|---|---|---|---|
| G1 | Sidebar shows live count badges on 5 nav items; only **Roles** is wired (`#156` FR-1 leaves Clients/Environments/Secrets/Providers as `TODO`/placeholders; `#136` calls badges out-of-scope; `#130`/`#145` don't close it) | frontend | [#194](https://github.com/bivas/agentkeeper/issues/194) — Complete sidebar live-count badges | #46 (M0) |
| G2 | Clients list segmented filters need **per-status counts + "N of M"**; `#100` renders them hidden and says *"new backend ask … not currently scoped anywhere"*; `#67` computes active-only | backend | [#195](https://github.com/bivas/agentkeeper/issues/195) — Client status-count endpoint | #48 (M2) |
| G3 | Roles table **Clients** + **Secrets-allowed** counts and RoleModal summaries have no backing API; `#174`/`#176` render `—`/placeholders and FR-8 declares the endpoints **out of scope** | backend | [#196](https://github.com/bivas/agentkeeper/issues/196) — Role→clients & role→secrets count endpoints | #48 (M2) |
| G4 | Sessions tab `tokenHash` + `source` are not exposed end-to-end (C-backend-data §3.7): `tokenHash` can be derived from the already-persisted SHA-256 `token_hash` (serialization/display only), `source` needs a new column; `#63`/`#106`/`#68` defer them; no issue adds the `source` column or the serialization/display | backend | [#197](https://github.com/bivas/agentkeeper/issues/197) — Session source + tokenHash fields | #47 (M1) |
| G5 | Test-connection modal calls `POST /api/providers/{id}/test-connection`; `#184` builds the broker endpoint but **explicitly excludes the dashboard-api relay**; `#187` is inventory-only | backend | [#198](https://github.com/bivas/agentkeeper/issues/198) — Provider test-connection BFF relay | #51 (M5) |
| G6 | Secrets page **create/edit UI** — `EditSecretModal`, "+ New secret" action, value-card **Edit**/**Rotate** wiring — is unscoped; `#130`/`#131`/`#132`/`#81` build read/reveal/ACL only | frontend | [#199](https://github.com/bivas/agentkeeper/issues/199) — Secret create/edit UI | #50 (M4) |
| G7 | **Secret create/write** (new-path write) endpoint doesn't exist; `#129` rotate writes a new *version of an existing path* only; broker has no create/write surface (C-backend-data §2.3/§3.5) | backend | [#200](https://github.com/bivas/agentkeeper/issues/200) — Secret create/write endpoint + BFF | #50 (M4) |
| G8 | No **e2e/system** coverage ties the 5 net-new pages to their real BFF endpoints; per-phase Vitest/Go tests exist but nothing extends `tests/system/kind/` to the new dashboard surface | frontend/testing | [#201](https://github.com/bivas/agentkeeper/issues/201) — E2E/system smoke coverage | #45 (meta) |

All 8 confirmed as native GitHub sub-issues of their parent epics.

---

## 2. Requirement → coverage matrix

Legend: **✓** = covered by existing issue(s) · **✓(new)** = covered by a gap issue filed here ·
**LIMIT** = intentional §7 prototype shortcut / documented limitation (not a requirement).

### Area A — Design system (epic #46)
| Req | Coverage |
|---|---|
| DS1 oklch tokens | ✓ #53 (#158–160) |
| DS2 theme light/dark | ✓ #54 (#87–88) |
| DS3 density comfy/compact | ✓ #54 (#87–88) |
| DS4 accent presets | ✓ #54 (#89) |
| DS5 Inter + JetBrains Mono fonts, 13px | ✓ #55 (#148), #93 |
| DS6 Appearance settings surface | ✓ #58 (#149–150) |
| DS7 shared primitives (Card/Stat/Table/Badge/StatusBadge/Chip/Button/Modal/Drawer/Tabs/Toggle/KvList/Uuid/CopyButton/Spark/LiveBadge) | ✓ #59 (#91–96), #66/#168 |
| DS7′ Avatar / Field / Pill / RevealUuid / ProviderBanner / PermissionMatrix / Tree | ✓ built page-local by consumers (#100 Avatar, #102 RevealUuid, #132 Tree, #137 ProviderBanner, #181 PermissionMatrix, modals build Field). **LIMIT** — centralizing them as shared primitives is a recommended non-blocking refactor, not a parity blocker |

### Area B — Global shell (epics #46/#52)
| Req | Coverage |
|---|---|
| SH1 sidebar structure/brand/nav/footer | ✓ #56 (#155–157) |
| SH2 sidebar live count badges (5) | **✓(new) #194** (only Roles was wired) |
| SH3 environment pill + scope | ✓ #86 (#178–179) |
| SH4 topbar breadcrumbs/search ⌘K/bell/help | ✓ #57 (#153) |
| SH5 SystemHealth pill + popover | ✓ #57 (#154) |
| SH6 nav routing registration (7 destinations) | ✓ #56 (#155), #109/#174/#130/#136/#145 (URL routing) |

### Area C — Overview (epic #49)
| Req | Coverage |
|---|---|
| OV1 page head (Refresh, Add client) | ✓ #109 |
| OV2 4 KPI stat tiles | ✓ #113/#112/#170/#171 |
| OV3 LiveTail (real after_id polling) | ✓ #117/#168/#169 |
| OV4 Providers summary card | ✓ #116/#187 |
| OV5 most-accessed-secrets leaderboard | ✓ #188/#118/#120 |
| OV6 top-clients-by-rate leaderboard | ✓ #190/#119/#120 |
| OV7 sparklines on KPI tiles | ✓ #189/#112/#72 |
| OV-BE1 aggregate-count endpoints | ✓ #67 (#170–171) |
| OV-BE2 metrics/time-series backend | ✓ #72 (#110–115) — long pole |
| OV-BE3 audit aggregation (group-by) | ✓ #73 (#118–120) |

### Area D — Clients + client detail (epics #47/#48)
| Req | Coverage |
|---|---|
| CL1 list head | ✓ #70/#100 |
| CL2 status counts + N-of-M | **✓(new) #195** |
| CL3 clients table | ✓ #70/#100 |
| CL4 AddClientModal | ✓ #70/#101 |
| CL5 ClientCreatedModal (MCP/curl/next-steps) | ✓ #70/#101 |
| CD1 detail header + tabs | ✓ #63/#102 |
| CD2 Overview tab | ✓ #63/#104 |
| CD3 Roles tab | ✓ #63/#103 |
| CD4 Path rules tab | ✓ #63/#105 |
| CD5 Sessions tab (cards/revoke/inspect) | ✓ #63/#106/#166 · tokenHash+source **✓(new) #197** |
| CD6 API keys tab (real create flow) | ✓ #63/#107 |
| CD7 Audit trail tab | ✓ #63/#108 |
| CL-BE1 client-list fan-out (roles/apiKeys/lastSeen) | ✓ #65 (#163–165) |
| CL-BE2 grantedBy / createdBy | ✓ #69 (#172–173) |
| CL-BE3 session source/tokenHash | **✓(new) #197** |
| CL-BE4 client env field | ✓ #84/#191 |
| CL-BE5 per-client audit trail (replace trailFor) | ✓ #63/#108 |

### Area E — Roles (epic #48)
| Req | Coverage |
|---|---|
| RO1 page head | ✓ #64/#174 |
| RO2 table counts (clients / secrets-allowed) | **✓(new) #196** |
| RO3 RoleModal (scope picker + edit summaries) | ✓ #64/#175/#176 (summaries wired by **#196**) |
| RO-BE1 proxy role create/delete | ✓ #60 (#151–152) |
| RO-BE2 role description/builtin/scope | ✓ #62 (#161–162) |

### Area F — Secrets + ACL matrix (epic #50)
| Req | Coverage |
|---|---|
| SE1 page head (New secret / Import) | **✓(new) #199** (Import stays inert) |
| SE2 provider filter row + search | ✓ #80/#130 |
| SE3 collapsible path tree | ✓ #80/#132 |
| SE4a value card (reveal/copy) | ✓ #131 · Edit/Rotate wiring **✓(new) #199** |
| SE4b Role ACL permission matrix | ✓ #81/#181 |
| SE4c clients-with-effective-access | ✓ #81/#182 |
| SE5 EditSecretModal | **✓(new) #199** |
| SE-BE1 secrets listing + metadata | ✓ #74 (#121–126) |
| SE-BE2 reverse ACL index + effective-access | ✓ #76 (#133–135, #180) |
| SE-BE3 secret create/write endpoint | **✓(new) #200** (reveal/rotate = #78/#128/#129) |

### Area G — Providers (epic #51)
| Req | Coverage |
|---|---|
| PR1 page head | ✓ #137 |
| PR2 provider switcher strip | ✓ #137 |
| PR3 FileConfig panel | ✓ #137 |
| PR4 OpenBaoConfig panel (Connection/Auth/TLS/Audit headers) | ✓ #137 |
| PR5 ProviderHealth card (7 dl fields) | ✓ #138 (detailed fields degrade to `—` — **LIMIT** §7.8) |
| PR6 TestConnModal | ✓ #138/#183/#184 · BFF relay **✓(new) #198** |
| PR-BE1 providers inventory + health API | ✓ #77 (#185–187) |
| PR-BE2 test-connection BFF relay | **✓(new) #198** |
| PR-ADD "Add provider" | **LIMIT** — non-functional in mockup (§7.9), read-only config registry; not a requirement |

### Area H — Environments (epic #52)
| Req | Coverage |
|---|---|
| EN1 page head | ✓ #85/#145/#146 |
| EN2 scoping explainer | ✓ #85/#145 |
| EN3 root roles card | ✓ #85/#145/#147 |
| EN4 per-env sub-heading | ✓ #85/#145 |
| EN5 env selector cards | ✓ #85/#145 |
| EN6 EnvDetail (info/providers/scoped-roles) | ✓ #85/#145/#146/#147 |
| EN7 modals (NewEnv/NewRootRole/AttachProvider/ScopeRoles) | ✓ #85/#146/#147 |
| EN-BE1 environment domain (model+storage) | ✓ #83 (#139–141) |
| EN-BE2 environment CRUD + BFF proxy | ✓ #83 (#142–143) |
| EN-BE3 associate clients/roles/providers | ✓ #84 (#191–193) |

### Area I — Audit log (epic #47)
| Req | Coverage |
|---|---|
| AU1 page head (Export JSONL / Stream) | ✓ #61/#97 · "Stream" dead-button dropped by #97, real streaming delivered via #169 — **LIMIT** (deliberate deviation) |
| AU2 filter bar | ✓ #61/#97 |
| AU3 events card + rows | ✓ #61/#97/#98/#66 |
| AU4 EventModal (JSONL payload) | ✓ #61/#99 |

### Area J — Cross-cutting
| Req | Coverage |
|---|---|
| XC1 empty/loading/error states | ✓ distributed per-page (#98/#100/#104/#130/#132/#136/#145 …) |
| XC2 integration/e2e coverage | integration ✓ per-phase (FE Vitest + Go) · holistic e2e **✓(new) #201** |
| XC3 new BFF endpoint wiring | ✓ most (#170/#171/#112/#120/#187/#143/#125) · provider test-conn relay **✓(new) #198** · secret write **✓(new) #200** |
| XC4 routing / nav registration | ✓ #155 + per-page route registration (real URL routing) |
| XC5 modal inventory | ✓ all (Register+Created #101, Role #175, Env/RootRole/Attach/Scope #146/#147, Event #99, TestConn #138) · New-secret/EditSecret **✓(new) #199** |

---

## 3. Documented limitations & intentional deviations (NOT gaps)

These are excluded from the requirement set per **A-target-spec.md §7** (prototype-only
shortcuts) or are honest, tracked constraints — verbatim copying was explicitly not required:

1. **Hardcoded leaderboards & sparkline arrays** (§7.1–7.2) — excluded as data; the real
   aggregation (#73) and metrics backend (#72) endpoints + widgets are covered.
2. **Fake, always-identical revealed secret value** (§7.3) — excluded; real per-secret reveal
   is covered (#128/#131).
3. **EventModal hardcoded id/timestamp** (§7.4) — excluded; #99 uses the real clicked event.
4. **Client-detail Metadata (team/owner/repo/pager) + "Authorized secrets"/"Reads·24h" tiles**
   (§7.5) — synthetic/derived; #104 uses real per-client audit or honest placeholders. No real
   per-client metadata store exists; the fabricated fields are not requirements.
5. **Dead "Create API key" path** (§7.6) — excluded; the real create flow is covered (#107).
6. **Audit "Stream" button** (§7.7/§7.9) — #97 drops the dead button; the real live tail is
   adopted into the Audit page by #169. Deliberate deviation, not a gap.
7. **ProviderHealth detailed fields** (Initialised/Sealed/Token TTL/Reads·24h/Failed reads/Avg
   latency p95) (§7.8) — static constants in the mockup; live values require a provider
   health/metrics subsystem that does not exist. #138 degrades to `—`; an optional
   `GET /api/providers/{id}/health` relay is noted in #198. Documented limitation.
8. **Non-functional buttons "Add provider" / "Import" / "Import CSV" / "Test all"** (§7.9) —
   the mockup defines no behavior/modal for these; only their inert presence is in-scope
   (Clients Import CSV via #100, Secrets Import folded into #199). A full import flow is beyond
   mockup scope.
9. **Shared vs. page-local primitives** — Avatar/Field/Pill/RevealUuid/ProviderBanner/
   PermissionMatrix/Tree are built by their consuming page issues rather than as centralized
   design-system primitives. Parity is achievable; centralizing is a recommended, non-blocking
   refactor.
10. **In-memory routing → real URL routing** (§7.10) — the real app uses React Router (#155 +
    per-page registration), an improvement over the mockup's `useState` route object.
11. **Synthetic 2.6s live tail** — replaced by real `after_id` polling (#117/#169).

### Hard external dependency (tracked, not a gap)
- **No metrics/time-series backend exists today** (C-backend-data §4.1). Every KPI sparkline and
  the req/min leaderboard depend on it. This is the effort's single longest pole and is fully
  tracked by **#72** (metrics/time-series backend) + **#73** (audit aggregation). Until #72
  lands, sparklines/rates degrade gracefully — covered, not a gap.

---

## 4. Final verdict

The pre-existing 149-issue tree was **already ~95% complete** and structurally sound: all 7
pages, the design system, the app shell, and the hard backend concepts (metrics, audit
aggregation, secrets listing + reverse ACL, providers inventory, environment domain) were
covered, with §7 prototype shortcuts correctly treated as non-requirements.

The **8 genuine gaps** were concentrated in three seams the milestone issues had explicitly
punted to "a future backend issue": (a) **count/aggregation plumbing** the FE renders but no
endpoint feeds (sidebar counts #194, client status counts #195, role counts #196); (b) **missing
mutation/write surfaces** (secret create UI #199 + write endpoint #200, provider test-connection
BFF relay #198) and **missing session fields** (#197); and (c) **holistic e2e coverage** (#201).

**With #194–#201 filed and linked, every checklist requirement now maps to a covering issue or a
documented §7 limitation.** Therefore: **if the full issue tree (now 157 issues) is implemented,
the real `web/dashboard/` will be fully functional and match the `examples/mockup/` design and
behavior** — subject only to the intentional prototype shortcuts and the already-tracked
metrics-backend dependency (#72).

---

*Generated by the OPUS gap-analysis orchestrator. Coverage scanning performed by 4 parallel
read-only Composer-2.5 subagents partitioned by area; every flagged gap was hand-verified against
the actual issue bodies before an issue was created. No repository files were modified other than
this report.*
