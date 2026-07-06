AUDITOR_BINARY  := client-auditor
AUDITOR_CMD     := ./cmd/client-auditor

ADMIN_BINARY    := client-admin
ADMIN_CMD       := ./cmd/client-admin

SESSION_BINARY  := session-manager
SESSION_CMD     := ./cmd/session-manager

BROKER_BINARY   := secret-broker
BROKER_CMD      := ./cmd/secret-broker

SEEDER_BINARY   := secret-seeder
SEEDER_CMD      := ./cmd/secret-seeder

DASHBOARDAPI_BINARY := dashboard-api
DASHBOARDAPI_CMD    := ./cmd/dashboard-api

BUILD_DIR := ./bin

GO := go
GOFLAGS := -v
LDFLAGS := -s -w

.PHONY: all build build-auditor build-admin build-session build-broker build-seeder build-dashboard-api \
        lint-dashboard-api test-dashboard-api \
        docker-build docker-build-auditor docker-build-admin docker-build-session docker-build-broker docker-build-seeder docker-build-dashboard-api \
        test test-unit test-system test-unit-session test-system-session test-kind \
        ui-deps ui-lint ui-test \
        lint fmt vulncheck clean tools kustomize-check kustomize-regenerate \
        kind-create kind-build kind-load kind-load-infra kind-deploy-platform \
        kind-deploy-stack kind-up-kustomize kind-wait kind-up kind-down \
        kind-status kind-port-forward kind-example \
        kind-port-forward-bg kind-port-forward-stop \
        e2e-up e2e-smoke e2e-down \
        mcp-demo

# --- Pinned dev tools (R4 / T126 — workspace-local self-bootstrap) -------
# Pinned so every reviewer / CI runtime resolves the identical binary.
# Bump these pins in a dedicated commit; the sentinel forces a reinstall.
GOIMPORTS_VERSION     := v0.37.0
GOLANGCI_LINT_VERSION := v2.11.4
GOVULNCHECK_VERSION   := v1.2.0
KUSTOMIZE_VERSION     := v5.7.1

# Workspace-local tool bin — tools install into $(CURDIR)/.cache/tools/bin
# rather than the user's global $GOBIN / $GOPATH/bin so the local gate is
# fully self-contained and reproducible regardless of shell environment.
TOOL_BIN       := $(CURDIR)/.cache/tools/bin
TOOL_SENTINEL  := $(TOOL_BIN)/.tools-ok
TOOL_VERSIONS  := goimports=$(GOIMPORTS_VERSION) \
                  golangci-lint=$(GOLANGCI_LINT_VERSION) \
                  govulncheck=$(GOVULNCHECK_VERSION) \
                  kustomize=$(KUSTOMIZE_VERSION)

# Keep PATH export for interactive convenience (e.g. `make shell` or manual
# tool invocation from a sub-shell), but recipes MUST use explicit
# $(TOOL_BIN)/<tool> paths rather than relying on this propagation.
export PATH := $(TOOL_BIN):$(PATH)

all: fmt lint test build

# tools installs pinned dev tooling (goimports, golangci-lint, govulncheck)
# into the workspace-local $(TOOL_BIN). The sentinel at $(TOOL_SENTINEL)
# records the pinned versions; if any pin changes the file contents differ
# and the target reruns. Depends only on the sentinel, not a phony rule,
# so repeat `make tools` calls are fast no-ops.
tools: $(TOOL_SENTINEL)

$(TOOL_SENTINEL): Makefile
	@mkdir -p $(TOOL_BIN)
	@echo ">> installing pinned dev tools into $(TOOL_BIN)"
	GOBIN=$(TOOL_BIN) $(GO) install golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VERSION)
	GOBIN=$(TOOL_BIN) $(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	GOBIN=$(TOOL_BIN) $(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	GOBIN=$(TOOL_BIN) $(GO) install sigs.k8s.io/kustomize/kustomize/v5@$(KUSTOMIZE_VERSION)
	@echo "$(TOOL_VERSIONS)" > $@

build: build-auditor build-admin build-session build-broker build-seeder build-dashboard-api

build-auditor:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(AUDITOR_BINARY) $(AUDITOR_CMD)

build-admin:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(ADMIN_BINARY) $(ADMIN_CMD)

build-session:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(SESSION_BINARY) $(SESSION_CMD)

build-broker:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BROKER_BINARY) $(BROKER_CMD)

build-seeder:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(SEEDER_BINARY) $(SEEDER_CMD)

build-dashboard-api:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(DASHBOARDAPI_BINARY) $(DASHBOARDAPI_CMD)

# lint-dashboard-api / test-dashboard-api are scoped convenience targets for
# iterating on the Go dashboard-api service (internal/dashboard/...) without
# paying for a full `make lint` / `make test-unit` run. They are subsets of
# those aggregate targets, not additional gates — neither is a prerequisite
# of `build`, `lint`, or `test-unit`. Naming mirrors `build-dashboard-api`
# (not `dashboard-*`) to avoid confusion with `ui-lint` / `ui-test`, which
# target the web/dashboard frontend, not this Go package.
lint-dashboard-api: $(TOOL_SENTINEL)
	$(TOOL_BIN)/golangci-lint run ./internal/dashboard/...

test-dashboard-api:
	$(GO) test $(GOFLAGS) -race -count=1 ./internal/dashboard/...

docker-build: docker-build-auditor docker-build-admin docker-build-session docker-build-broker docker-build-seeder docker-build-dashboard-api

docker-build-auditor:
	docker build -t $(AUDITOR_BINARY):latest --target client-auditor -f Dockerfile .

docker-build-admin:
	docker build -t $(ADMIN_BINARY):latest --target client-admin -f Dockerfile .

docker-build-session:
	docker build -t $(SESSION_BINARY):latest --target session-manager -f Dockerfile .

docker-build-broker:
	docker build -t $(BROKER_BINARY):latest --target secret-broker -f Dockerfile .

docker-build-seeder:
	docker build -t $(SEEDER_BINARY):latest --target secret-seeder -f Dockerfile .

docker-build-dashboard-api:
	docker build -t $(DASHBOARDAPI_BINARY):latest --target dashboard-api -f Dockerfile .

test: test-unit test-system

# T128: test-unit now includes ./cmd/... so cmd/secret-broker/config_test.go
# (TestLoadConfig_Defaults, TestLoadConfig_EnvOverride,
# TestLoadConfig_MissingFilePropagatesError, TestLoadConfig_InvalidYAMLFails)
# runs as part of the advertised unit gate.
test-unit:
	$(GO) test $(GOFLAGS) -race -count=1 -coverprofile=coverage.out ./pkg/... ./internal/... ./cmd/...

test-unit-session:
	$(GO) test $(GOFLAGS) -race -count=1 -coverprofile=coverage.out ./internal/session/...

# T156 [NEW-C1]: kustomize-check gates the OpenBao overlay against a pinned
# golden manifest so any drift (missed file-provider mount cleanup, base
# changes that leak into the overlay, etc.) fails the gate. Wired as a
# prerequisite of test-system so the broker-boundary system suite never
# runs against a stale overlay assumption.
kustomize-check: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/kustomize || { echo ">> ERROR: $(TOOL_BIN)/kustomize missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	@echo ">> verifying OpenBao overlay against golden manifest"
	@$(TOOL_BIN)/kustomize build deploy/kustomize/secret-broker/overlays/openbao | \
	    diff -u deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml - || { \
	        echo ">> ERROR: OpenBao overlay drift detected — rerun 'make kustomize-regenerate' if intentional"; \
	        exit 1; \
	    }

# kustomize-regenerate rewrites the golden manifest. Call this ONLY when
# the overlay change is intentional; commit the regenerated golden alongside
# the source change so the kustomize-check gate stays green.
kustomize-regenerate: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/kustomize || { echo ">> ERROR: $(TOOL_BIN)/kustomize missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/kustomize build deploy/kustomize/secret-broker/overlays/openbao > deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml
	@echo ">> regenerated deploy/kustomize/secret-broker/overlays/openbao/overlay-rendered.golden.yaml"

# Runtime envelope: the full Testcontainers system suite is intentionally
# large. At aa6dc21 (Cycle 1 PRD Conformance Gate PASS path (b), Codex
# CXR-Env1) reviewers observed a completed run at ~550s with 885 PASS /
# 1 SKIP / 0 FAIL, while shorter heartbeat sandboxes could be terminated
# externally before completion. If that happens, `make test-unit` is the
# documented partial-coverage fallback for pkg/audit and related package
# behavior; it is not a substitute for a full `make test-system` run in
# a runtime with enough wall-clock budget.
# Timeout raised from the implicit 10m default by Phase
# 19b-bis (AGE-379 / AGE-381 / C1) because suite-time growth
# across Phase 19a + 19c + 19i + 19j + 19k under -race
# pushes tests/system across the 10m per-package default;
# see plan.md §Phase 19 File-Level Edits and §Phase 19
# Execution Ordering step 4b (R13.1 forward-firing
# contingency).
test-system: kustomize-check
	$(GO) test $(GOFLAGS) -race -count=1 -tags=system -timeout=20m ./tests/system/... ./internal/...

# Timeout raised from the implicit 10m default by Phase
# 19b-bis (AGE-379 / AGE-381 / C1) because suite-time growth
# across Phase 19a + 19c + 19i + 19j + 19k under -race
# pushes tests/system across the 10m per-package default;
# see plan.md §Phase 19 File-Level Edits and §Phase 19
# Execution Ordering step 4b (R13.1 forward-firing
# contingency).
test-system-session:
	$(GO) test $(GOFLAGS) -race -count=1 -tags=system -timeout=20m ./tests/system/... -run Session

# T127: fmt / lint / vulncheck recipes invoke pinned tools via explicit
# $(TOOL_BIN)/<tool> paths (no PATH propagation) and declare
# $(TOOL_SENTINEL) as a prerequisite so a fresh checkout auto-bootstraps.
lint: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/golangci-lint || { echo ">> ERROR: $(TOOL_BIN)/golangci-lint missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/golangci-lint run ./...

fmt: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/goimports || { echo ">> ERROR: $(TOOL_BIN)/goimports missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	gofmt -s -w .
	$(TOOL_BIN)/goimports -w .

vulncheck: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/govulncheck || { echo ">> ERROR: $(TOOL_BIN)/govulncheck missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/govulncheck ./...

# --- UI (web/dashboard) lint + unit-test gates ----------------------------
# The admin-console mockup ships its own Node toolchain (ESLint flat config +
# Vitest/jsdom). These gates are deliberately SEPARATE from the Go `lint` and
# `test-unit` targets — the validation flow in docs/testing.md composes
# `ui-lint` into the parallel static stage and `ui-test` into the unit stage.
# Scope is the committed mockup sources only (app.jsx, data.js); the page /
# component modules referenced by the HTML are not yet committed.
UI_DIR := web/dashboard

# ui-deps bootstraps node_modules from the committed package-lock.json.
# Idempotent: a no-op once $(UI_DIR)/node_modules exists.
ui-deps:
	@command -v npm >/dev/null 2>&1 || { echo ">> ERROR: npm not found — install Node.js >= 20 (see docs/testing.md §UI gates)"; exit 1; }
	@if [ -d $(UI_DIR)/node_modules ]; then \
		echo ">> ui-deps: $(UI_DIR)/node_modules present, skipping"; \
	else \
		echo ">> ui-deps: installing UI dev dependencies in $(UI_DIR)"; \
		cd $(UI_DIR) && { [ -f package-lock.json ] && npm ci || npm install; }; \
	fi

ui-lint: ui-deps
	cd $(UI_DIR) && npm run lint

ui-test: ui-deps
	cd $(UI_DIR) && npm test

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html .cache/kind/ .cache

# --- Kind contributor surface (010-kind-up-dev) ---------------------------
# Twelve kind-* targets implementing the FR-002 contributor API. Tested
# by tests/system/kind/us{1,3,4,5}_*_test.go (//go:build kind, gated by
# `make test-kind`). Detailed contract — inputs / exit codes / progress
# lines — lives in specs/010-kind-up-dev/contracts/make-target-contract.md.
KIND_CLUSTER_NAME    ?= agentkeeper
KIND_CLUSTER_CONFIG  ?= kind/cluster.yaml
KB_NAMESPACE         ?= agentkeeper
PROVIDER             ?= file
KIND_TIMEOUT         ?= 5m
KIND_PORT_BROKER     ?= 8080
KIND_PORT_ADMIN      ?= 8081
KIND_PORT_SESSION    ?= 8082
KIND_PORT_AUDITOR    ?= 8088

KIND_ENV := \
    KIND_CLUSTER_NAME=$(KIND_CLUSTER_NAME) \
    KIND_CLUSTER_CONFIG=$(KIND_CLUSTER_CONFIG) \
    KB_NAMESPACE=$(KB_NAMESPACE) \
    PROVIDER=$(PROVIDER) \
    KIND_TIMEOUT=$(KIND_TIMEOUT) \
    KIND_PORT_BROKER=$(KIND_PORT_BROKER) \
    KIND_PORT_ADMIN=$(KIND_PORT_ADMIN) \
    KIND_PORT_SESSION=$(KIND_PORT_SESSION) \
    KIND_PORT_AUDITOR=$(KIND_PORT_AUDITOR)

# Idempotent — `kind get clusters` check skips creation if the cluster
# of that name already exists. Uses bash for the conditional rather
# than a sub-make to keep error semantics straightforward.
kind-create:
	@bash kind/scripts/preflight.sh
	@if kind get clusters 2>/dev/null | grep -qx "$(KIND_CLUSTER_NAME)"; then \
		echo "kind-create: cluster '$(KIND_CLUSTER_NAME)' already exists, skipping"; \
	else \
		echo "kind-create: creating cluster '$(KIND_CLUSTER_NAME)' from $(KIND_CLUSTER_CONFIG)"; \
		kind create cluster --name "$(KIND_CLUSTER_NAME)" --config "$(KIND_CLUSTER_CONFIG)"; \
		echo "kind-create: cluster '$(KIND_CLUSTER_NAME)' Ready"; \
	fi
	@$(KIND_ENV) bash -c 'source kind/scripts/lib.sh && ensure_namespace'

kind-build:
	@echo "kind-build: building client-auditor:latest"
	@$(MAKE) docker-build-auditor
	@echo "kind-build: building client-admin:latest"
	@$(MAKE) docker-build-admin
	@echo "kind-build: building session-manager:latest"
	@$(MAKE) docker-build-session
	@echo "kind-build: building secret-broker:latest"
	@$(MAKE) docker-build-broker
	@echo "kind-build: building secret-seeder:latest"
	@$(MAKE) docker-build-seeder
	@echo "kind-build: building dashboard-api:latest"
	@$(MAKE) docker-build-dashboard-api

kind-load:
	@echo "kind-load: loading client-auditor:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image client-auditor:latest --name $(KIND_CLUSTER_NAME)
	@echo "kind-load: loading client-admin:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image client-admin:latest --name $(KIND_CLUSTER_NAME)
	@echo "kind-load: loading session-manager:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image session-manager:latest --name $(KIND_CLUSTER_NAME)
	@echo "kind-load: loading secret-broker:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image secret-broker:latest --name $(KIND_CLUSTER_NAME)
	@echo "kind-load: loading secret-seeder:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image secret-seeder:latest --name $(KIND_CLUSTER_NAME)
	@echo "kind-load: loading dashboard-api:latest into $(KIND_CLUSTER_NAME)"
	kind load docker-image dashboard-api:latest --name $(KIND_CLUSTER_NAME)

kind-load-infra:
	@$(KIND_ENV) bash -c 'source kind/scripts/lib.sh && assert_provider'
	@echo "kind-load-infra: skipped (PROVIDER=$(PROVIDER))"

kind-deploy-platform:
	@$(KIND_ENV) bash -c 'source kind/scripts/lib.sh && assert_provider'
	@echo "kind-deploy-platform: skipped (PROVIDER=$(PROVIDER))"

kind-deploy-stack:
	@$(KIND_ENV) bash kind/scripts/deploy-stack.sh

kind-up-kustomize: kind-deploy-stack

kind-wait:
	@$(KIND_ENV) bash kind/scripts/wait.sh

# KIND_MAKE_VARS forwards the contributor-overridable variables to
# sub-make invocations so env / `make VAR=...` overrides propagate
# through the kind-up orchestration. Distinct from KIND_ENV (which is
# space-joined VAR=value pairs for shell prefixing) because $(MAKE)
# parses VAR=value tokens as variable overrides whereas a shell
# command-prefix treats them as environment exports.
KIND_MAKE_VARS := \
    KIND_CLUSTER_NAME=$(KIND_CLUSTER_NAME) \
    KIND_CLUSTER_CONFIG=$(KIND_CLUSTER_CONFIG) \
    KB_NAMESPACE=$(KB_NAMESPACE) \
    PROVIDER=$(PROVIDER) \
    KIND_TIMEOUT=$(KIND_TIMEOUT) \
    KIND_PORT_BROKER=$(KIND_PORT_BROKER) \
    KIND_PORT_ADMIN=$(KIND_PORT_ADMIN) \
    KIND_PORT_SESSION=$(KIND_PORT_SESSION) \
    KIND_PORT_AUDITOR=$(KIND_PORT_AUDITOR)

# kind-up — orchestrates the seven sub-targets per FR-006. Header
# lines (▶/✓/✗) document the per-step transition; system tests
# regex-assert the per-target progress lines emitted by each step.
kind-up:
	@$(KIND_ENV) bash -c 'source kind/scripts/lib.sh && assert_provider'
	@echo "kind-up: ▶ kind-create"
	@$(MAKE) $(KIND_MAKE_VARS) kind-create && echo "kind-up: ✓ kind-create" || (echo "kind-up: ✗ kind-create" >&2; exit 1)
	@echo "kind-up: ▶ kind-build"
	@$(MAKE) $(KIND_MAKE_VARS) kind-build && echo "kind-up: ✓ kind-build" || (echo "kind-up: ✗ kind-build" >&2; exit 1)
	@echo "kind-up: ▶ kind-load"
	@$(MAKE) $(KIND_MAKE_VARS) kind-load && echo "kind-up: ✓ kind-load" || (echo "kind-up: ✗ kind-load" >&2; exit 1)
	@echo "kind-up: ▶ kind-load-infra"
	@$(MAKE) $(KIND_MAKE_VARS) kind-load-infra && echo "kind-up: ✓ kind-load-infra" || (echo "kind-up: ✗ kind-load-infra" >&2; exit 1)
	@echo "kind-up: ▶ kind-deploy-platform"
	@$(MAKE) $(KIND_MAKE_VARS) kind-deploy-platform && echo "kind-up: ✓ kind-deploy-platform" || (echo "kind-up: ✗ kind-deploy-platform" >&2; exit 1)
	@echo "kind-up: ▶ kind-deploy-stack"
	@$(MAKE) $(KIND_MAKE_VARS) kind-deploy-stack && echo "kind-up: ✓ kind-deploy-stack" || (echo "kind-up: ✗ kind-deploy-stack" >&2; exit 1)
	@echo "kind-up: ▶ kind-wait"
	@$(MAKE) $(KIND_MAKE_VARS) kind-wait && echo "kind-up: ✓ kind-wait" || (echo "kind-up: ✗ kind-wait" >&2; exit 1)

# kind-down — idempotent. `kind delete cluster` is non-zero when the
# cluster is absent; we filter that case to "no-op success" per FR-008.
kind-down:
	@if kind get clusters 2>/dev/null | grep -qx "$(KIND_CLUSTER_NAME)"; then \
		echo "kind-down: deleting cluster '$(KIND_CLUSTER_NAME)'"; \
		kind delete cluster --name "$(KIND_CLUSTER_NAME)"; \
	else \
		echo "kind-down: cluster '$(KIND_CLUSTER_NAME)' absent, no-op"; \
	fi

kind-status:
	@$(KIND_ENV) bash kind/scripts/status.sh

kind-port-forward:
	@$(KIND_ENV) bash kind/scripts/port-forward.sh

# kind-port-forward-bg — background variant: forks four port-forward children,
# records PIDs in .cache/kind/port-forward/pids, polls /healthz, returns
# control once all four are ready (US-4, make-targets-delta.md).
kind-port-forward-bg:
	@$(KIND_ENV) bash kind/scripts/port-forward-bg.sh

# kind-port-forward-stop — companion stop for kind-port-forward-bg.
# Idempotent: exits 0 and prints a no-op message when no PIDs file exists.
kind-port-forward-stop:
	@$(KIND_ENV) bash kind/scripts/port-forward-stop.sh

# kind-example — drives the full register → role+rule → credentials →
# session → read-secret → audit-verify demo flow (US-1, FR-025).
# MUST NOT depend on any other kind-* target — caller composes the
# port-forward separately (make kind-port-forward or kind-port-forward-bg).
kind-example:
	@$(KIND_ENV) bash kind/scripts/example.sh

# test-kind — opt-in gate for tests/system/kind/*_test.go (//go:build kind).
# NOT wired into `make test` or `make test-system`; contributor calls it
# explicitly when iterating on the kind toolchain. Timeout = 40m to
# cover the US-1 smoke (~12 min wall-clock) AND the US-3 recovery +
# 4-class diagnostic suite (~12 min wall-clock) running sequentially
# in the same test binary, with headroom for cold-cache image builds.
# Phase 5 (T080-T081) raised the budget from 20m → 40m when US-3
# joined the package; bump again only when adding another full
# bring-up scenario (US-4 / US-5 reuse the same cluster footprint).
test-kind: $(TOOL_SENTINEL)
	$(GO) test $(GOFLAGS) -count=1 -tags=kind -timeout=40m ./tests/system/kind/...

# --- End-to-end aggregation surface (030-e2e-aggregation-overlay) -----------
# e2e-* targets bring up the full platform (dashboard + four services +
# Postgres) with a provider switch (file default, openbao opt-in). Contract:
# specs/030-e2e-aggregation-overlay/contracts/make-e2e-target-contract.md.
# NOT wired into `make all` — opt-in like `test-kind`.
E2E_PORT_DASHBOARD   ?= 8090
CERT_MANAGER_VERSION ?= v1.13.5

E2E_ENV := \
    KIND_CLUSTER_NAME=$(KIND_CLUSTER_NAME) \
    KIND_CLUSTER_CONFIG=$(KIND_CLUSTER_CONFIG) \
    KB_NAMESPACE=$(KB_NAMESPACE) \
    PROVIDER=$(PROVIDER) \
    KIND_TIMEOUT=$(KIND_TIMEOUT) \
    KIND_PORT_BROKER=$(KIND_PORT_BROKER) \
    KIND_PORT_ADMIN=$(KIND_PORT_ADMIN) \
    KIND_PORT_SESSION=$(KIND_PORT_SESSION) \
    KIND_PORT_AUDITOR=$(KIND_PORT_AUDITOR) \
    E2E_PORT_DASHBOARD=$(E2E_PORT_DASHBOARD) \
    CERT_MANAGER_VERSION=$(CERT_MANAGER_VERSION)

# e2e-down — alias to kind-down (same cluster name). Idempotent; exit 0 when
# the cluster is absent. Used for provider-switch hygiene and general teardown.
e2e-down: kind-down

# e2e-up — full platform bring-up (dashboard + four services + Postgres).
# Exit 0 success; 64 unknown PROVIDER; non-zero on apply/readiness failure.
e2e-up:
	@$(E2E_ENV) bash kind/scripts/e2e/up.sh

# e2e-smoke — live BFF-path round trip + correlated audit pair (US2).
# Exit 0 success; 1 step/assertion failure; 2 preflight; 124 timeout.
e2e-smoke:
	@$(E2E_ENV) bash kind/scripts/e2e/smoke.sh

# --- MCP secrets demo surface (033-mcp-secrets-demo) --------------------------
# mcp-demo — one-command MCP secret access + audit + revocation demo.
# Brings up the file-provider full platform under the demo overlay, seeds the
# 3 demo secrets, onboards the 2 demo agents, runs the allowed/denied MCP reads,
# asserts the audit trail via the Dashboard BFF, revokes the payments-agent key,
# and proves the retried read is blocked. NOT wired into `make all` (needs a live
# cluster, like test-kind / e2e-*).
MCP_DEMO_REVALIDATION_INTERVAL ?= 5s
MCP_DEMO_REVOKE_WAIT_S         ?= 15
MCP_DEMO_TIMEOUT_S             ?= 900

MCP_DEMO_ENV := \
    KIND_CLUSTER_NAME=$(KIND_CLUSTER_NAME) \
    KIND_CLUSTER_CONFIG=$(KIND_CLUSTER_CONFIG) \
    KB_NAMESPACE=$(KB_NAMESPACE) \
    PROVIDER=$(PROVIDER) \
    KIND_TIMEOUT=$(KIND_TIMEOUT) \
    E2E_PORT_DASHBOARD=$(E2E_PORT_DASHBOARD) \
    KIND_PORT_SESSION=$(KIND_PORT_SESSION) \
    KIND_PORT_AUDITOR=$(KIND_PORT_AUDITOR) \
    MCP_DEMO_REVALIDATION_INTERVAL=$(MCP_DEMO_REVALIDATION_INTERVAL) \
    MCP_DEMO_REVOKE_WAIT_S=$(MCP_DEMO_REVOKE_WAIT_S) \
    MCP_DEMO_TIMEOUT_S=$(MCP_DEMO_TIMEOUT_S) \
    MCP_DEMO_SKIP_BRINGUP=$(MCP_DEMO_SKIP_BRINGUP)

mcp-demo:
	@$(MCP_DEMO_ENV) bash kind/scripts/mcp-demo.sh
