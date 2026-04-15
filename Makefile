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
        lint fmt vulncheck clean

all: fmt lint test build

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

lint:
	golangci-lint run ./...

fmt:
	gofmt -s -w .
	goimports -w .

vulncheck:
	govulncheck ./...

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html
