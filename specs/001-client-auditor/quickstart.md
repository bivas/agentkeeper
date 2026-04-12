# Quickstart: Client Auditor

## Prerequisites

- Go 1.24+ (latest stable)
- Make
- Docker (for system tests with Testcontainers)

## Build

```bash
make build
```

## Run Locally

```bash
# Create config file
cat > config.yaml <<EOF
audit:
  outputDir: ./audit-data
  maxFileSize: 1073741824   # 1 GB
  rotateDayBoundary: true
  fsyncPerEvent: true
  drainTimeout: 30s

server:
  address: ":8090"

log:
  level: info
EOF

# Run the service
./bin/client-auditor --config config.yaml
```

## Use the Go Library

```go
package main

import (
    "context"
    "log"

    "github.com/bivas/agentkeeper/pkg/audit"
    "go.uber.org/zap"
)

func main() {
    logger, _ := zap.NewProduction()

    auditor, err := audit.NewFileAuditor(audit.Config{
        OutputDir:         "./audit-data",
        MaxFileSize:       1 << 30, // 1 GB
        RotateDayBoundary: true,
        FsyncPerEvent:     true,
        DrainTimeout:      30 * time.Second,
    }, logger)
    if err != nil {
        log.Fatal(err)
    }
    defer auditor.Close(context.Background())

    eventID, err := auditor.Write(context.Background(), audit.Event{
        SchemaVersion: "1.0",
        Action:        "secret.read",
        Actor:         audit.Actor{ID: "agent-001", Type: "agent"},
        Target:        audit.Target{ID: "secret-42", Type: "secret"},
        Result:        audit.Result{Status: "success"},
        Source:        audit.Source{Service: "my-service"},
    })
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("Event written: %s", eventID)
}
```

## Use the HTTP API

```bash
# Single event
curl -X POST http://localhost:8090/v1/events \
  -H "Content-Type: application/json" \
  -d '{
    "schemaVersion": "1.0",
    "action": "secret.read",
    "actor": {"id": "agent-001", "type": "agent"},
    "target": {"id": "secret-42", "type": "secret"},
    "result": {"status": "success"},
    "source": {"service": "secret-broker"}
  }'

# Batch events
curl -X POST http://localhost:8090/v1/events/batch \
  -H "Content-Type: application/json" \
  -d '{
    "events": [
      {"schemaVersion":"1.0","action":"secret.read","actor":{"id":"a1","type":"agent"},"target":{"id":"s1","type":"secret"},"result":{"status":"success"},"source":{"service":"svc1"}},
      {"schemaVersion":"1.0","action":"secret.write","actor":{"id":"a2","type":"operator"},"target":{"id":"s2","type":"secret"},"result":{"status":"denied","reason":"insufficient permissions"},"source":{"service":"svc2"}}
    ]
  }'

# Health check
curl http://localhost:8090/healthz
```

## Run Tests

```bash
# All tests
make test

# Unit tests only
make test-unit

# System tests only (requires Docker)
make test-system

# Lint
make lint

# Format
make fmt

# Vulnerability check
make vulncheck

# Full pipeline
make all
```

## Kubernetes Deployment

```bash
# Apply base manifests
kubectl apply -k deploy/kustomize/base/

# Verify
kubectl get pods -l app=client-auditor
kubectl logs -l app=client-auditor
```
