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
        lint fmt vulncheck clean tools

# --- Pinned dev tools (R3 / R2-H6a) --------------------------------------
# Pinned so every reviewer / CI runtime resolves the identical binary.
# Bump these pins in a dedicated commit; the sentinel forces a reinstall.
GOIMPORTS_VERSION     := v0.37.0
GOLANGCI_LINT_VERSION := v2.11.4
GOVULNCHECK_VERSION   := v1.2.0

TOOL_CACHE     := .cache
TOOL_SENTINEL  := $(TOOL_CACHE)/.tools-installed
TOOL_VERSIONS  := goimports=$(GOIMPORTS_VERSION) \
                  golangci-lint=$(GOLANGCI_LINT_VERSION) \
                  govulncheck=$(GOVULNCHECK_VERSION)

# GOBIN resolution — `go env GOBIN` is empty by default, in which case tools
# install to $GOPATH/bin. Prepend that directory to PATH inside recipes so
# pinned tools are always resolved to the versions installed by `make tools`,
# even on systems where the user hasn't added $GOPATH/bin to their shell PATH.
TOOL_BIN := $(shell $(GO) env GOBIN)
ifeq ($(TOOL_BIN),)
TOOL_BIN := $(shell $(GO) env GOPATH)/bin
endif
export PATH := $(TOOL_BIN):$(PATH)

all: fmt lint test build

# tools installs pinned dev tooling (goimports, golangci-lint, govulncheck)
# into $GOBIN / $GOPATH/bin. The sentinel at $(TOOL_SENTINEL) captures the
# pinned versions; if any pin changes the file contents differ and the
# target reruns. Depends only on the sentinel, not a phony rule, so repeat
# `make tools` calls are fast no-ops.
tools: $(TOOL_SENTINEL)

$(TOOL_SENTINEL): Makefile
	@mkdir -p $(TOOL_CACHE)
	@echo ">> installing pinned dev tools"
	$(GO) install golang.org/x/tools/cmd/goimports@$(GOIMPORTS_VERSION)
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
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

test-unit:
	$(GO) test $(GOFLAGS) -race -count=1 -coverprofile=coverage.out ./pkg/... ./internal/...

test-unit-session:
	$(GO) test $(GOFLAGS) -race -count=1 -coverprofile=coverage.out ./internal/session/...

test-system:
	$(GO) test $(GOFLAGS) -race -count=1 -tags=system ./tests/system/... ./internal/...

test-system-session:
	$(GO) test $(GOFLAGS) -race -count=1 -tags=system ./tests/system/... -run Session

lint: $(TOOL_SENTINEL)
	golangci-lint run ./...

fmt: $(TOOL_SENTINEL)
	gofmt -s -w .
	goimports -w .

vulncheck: $(TOOL_SENTINEL)
	govulncheck ./...

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html $(TOOL_CACHE)
