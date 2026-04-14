AUDITOR_BINARY  := client-auditor
AUDITOR_CMD     := ./cmd/client-auditor

ADMIN_BINARY    := client-admin
ADMIN_CMD       := ./cmd/client-admin

BUILD_DIR := ./bin

GO := go
GOFLAGS := -v
LDFLAGS := -s -w

.PHONY: all build build-auditor build-admin \
        docker-build \
        test test-unit test-system lint fmt vulncheck clean

all: fmt lint test build

build: build-auditor build-admin

build-auditor:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(AUDITOR_BINARY) $(AUDITOR_CMD)

build-admin:
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BUILD_DIR)/$(ADMIN_BINARY) $(ADMIN_CMD)

docker-build:
	docker build -t agentkeeper:latest -f Dockerfile .

test: test-unit test-system

test-unit:
	$(GO) test $(GOFLAGS) -race -count=1 -coverprofile=coverage.out ./pkg/... ./internal/...

test-system:
	$(GO) test $(GOFLAGS) -race -count=1 -tags=system ./tests/system/...

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

vulncheck:
	govulncheck ./...

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html
