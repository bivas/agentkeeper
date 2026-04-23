AUDITOR_BINARY  := client-auditor
AUDITOR_CMD     := ./cmd/client-auditor

ADMIN_BINARY    := client-admin
ADMIN_CMD       := ./cmd/client-admin

SESSION_BINARY  := session-manager
SESSION_CMD     := ./cmd/session-manager

BROKER_BINARY   := secret-broker
BROKER_CMD      := ./cmd/secret-broker

BUILD_DIR := ./bin

GO := go
GOFLAGS := -v
LDFLAGS := -s -w

.PHONY: all build build-auditor build-admin build-session build-broker \
        docker-build docker-build-auditor docker-build-admin docker-build-session docker-build-broker \
        test test-unit test-system test-unit-session test-system-session \
        lint fmt vulncheck clean tools kustomize-check kustomize-regenerate \
        spec-pg-version-check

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

build: build-auditor build-admin build-session build-broker

build-auditor:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(AUDITOR_BINARY) $(AUDITOR_CMD)

build-admin:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(ADMIN_BINARY) $(ADMIN_CMD)

build-session:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(SESSION_BINARY) $(SESSION_CMD)

build-broker:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(BROKER_BINARY) $(BROKER_CMD)

docker-build: docker-build-auditor docker-build-admin docker-build-session docker-build-broker

docker-build-auditor:
	docker build -t $(AUDITOR_BINARY):latest --target client-auditor -f Dockerfile .

docker-build-admin:
	docker build -t $(ADMIN_BINARY):latest --target client-admin -f Dockerfile .

docker-build-session:
	docker build -t $(SESSION_BINARY):latest --target session-manager -f Dockerfile .

docker-build-broker:
	docker build -t $(BROKER_BINARY):latest --target secret-broker -f Dockerfile .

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
lint: spec-pg-version-check $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/golangci-lint || { echo ">> ERROR: $(TOOL_BIN)/golangci-lint missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/golangci-lint run ./...

# FR-043 tripwire (PRD 009 / Bundle B): fail the repo-level CI gate loudly
# when any `postgres:16` reference is re-introduced under specs/. Contract:
# specs/009-dependency-audit-remediation/contracts/spec-pg-version-check.md.
# Dispatches on `rg`'s raw exit code (0=match / 1=no-match / >1=rg error)
# so an internal `rg` failure propagates non-zero instead of collapsing
# into the clean branch — the naïve `if rg -l …; then FAIL; fi` pattern
# is prohibited (contract §9). `rg`'s stderr is NOT redirected so the
# internal-error path surfaces the underlying diagnostic verbatim.
spec-pg-version-check:
	@if ! command -v rg >/dev/null 2>&1; then \
	  echo ">> ERROR: rg (ripgrep) is required for spec-pg-version-check; install ripgrep (https://github.com/BurntSushi/ripgrep)." >&2; \
	  exit 1; \
	fi
	@rg -l 'postgres:16' specs/; rc=$$?; \
	case $$rc in \
	  0) echo ">> FAIL: postgres:16 references reintroduced under specs/ (see files above). PG18 is the canonical repo pin; update the references or add a narrowly-scoped allow-list entry to spec-pg-version-check in the same PR." >&2; exit 1 ;; \
	  1) exit 0 ;; \
	  *) echo ">> ERROR: rg exited $$rc while scanning specs/; see rg stderr above." >&2; exit $$rc ;; \
	esac

fmt: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/goimports || { echo ">> ERROR: $(TOOL_BIN)/goimports missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	gofmt -s -w .
	$(TOOL_BIN)/goimports -w .

vulncheck: $(TOOL_SENTINEL)
	@test -x $(TOOL_BIN)/govulncheck || { echo ">> ERROR: $(TOOL_BIN)/govulncheck missing after 'make tools' — check $(TOOL_BIN) permissions and re-run 'make tools'"; exit 1; }
	$(TOOL_BIN)/govulncheck ./...

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html .cache
