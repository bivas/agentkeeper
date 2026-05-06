# Contract — `pkg/audit` HTTP Sink + `MultiAuditor` Composition

**Feature**: `010-kind-up-dev` · **FRs**: FR-060, FR-061, FR-062,
FR-063, FR-064, FR-200, FR-201, FR-202
**Source of truth**: this file
**Audience**: implementers (`pkg/audit`, `cmd/{client-admin,
session-manager, secret-broker}`), Code Reviewer, Codex Code Reviewer,
Quality Reviewer, CISO

This contract pins (a) the `pkg/audit` HTTP sink's HTTP shape and
retry policy, (b) the `MultiAuditor` composition's fan-out semantics,
(c) the per-service `auditor.base_url` config block, and (d) the
observability surface every reviewer audits against. `pkg/audit/multi`
and `pkg/audit/http_sink` both live in the existing `pkg/audit`
package — no new public Go interface is introduced (Constitution
Principle II + IV).

---

## 1. HTTP request shape

### Endpoint

```
POST {auditor.base_url}/v1/events
```

### Headers

| Header | Value | Notes |
|--------|-------|-------|
| `Content-Type` | `application/json` | |
| `Accept` | `application/json` | |
| `User-Agent` | `agentkeeper-audit/<service>/<version>` | `<service>` ∈ {client-admin, session-manager, secret-broker}; `<version>` is the build version string. |
| `X-Agentkeeper-Request-Id` | `<event.id>` | Echoes the event ID for log correlation on the auditor side. |
| `Traceparent` | per W3C trace context | Injected by the OTel HTTP propagator from the active span. |

### Body

The body is the byte-identical JSON serialisation of `audit.Event` (the
existing public type in `pkg/audit/event.go`). Re-using the same
serialisation ensures the file sink and HTTP sink consume the same
input — no transformation step (Decision 3).

```jsonc
{
  "id": "<server-assigned UUID, set by the auditor>",   // CLIENT MUST SEND empty/omitted; auditor populates
  "timestamp": "<RFC3339Nano>",                         // CLIENT MUST SEND empty; auditor populates on accept
  "actor": { "...": "<event-shape-from-audit.Event>" },
  "action": "...",
  "resource": "...",
  "outcome": "success|denied|error",
  "context": { "session_id": "...", "client_id": "..." }
  /* + any other fields defined on audit.Event */
}
```

The HTTP sink MUST send `id` empty and `timestamp` zero — the auditor
is the canonical assigner of those server-side fields (this matches
`FileWriter.Write` behaviour where `event.ID = uuid.New()` and
`event.Timestamp = nowFunc()` are set before write).

### Response

| Status | Meaning | Sink action |
|--------|---------|-------------|
| `2xx` | Auditor accepted (and persisted to its PVC per FR-063). Body MAY contain `{"id": "<accepted-uuid>", "timestamp": "<rfc3339nano>"}` for log correlation but the sink does NOT return these to the caller (the file sink is the source of truth for the caller's `WriteResult`). | Increment `audit_http_emit_total{status="success"}`. Return `nil`. |
| `4xx` (except 408, 429) | Validation rejection — body SHOULD include `{"error": "<reason>"}`. Terminal — do NOT retry. | Increment `audit_http_emit_total{status="rejected"}`. WARN log with `event_id`, `endpoint`, `status`, `body`. Return `ErrAuditorRejected`. |
| `408` (Request Timeout) | Treated as transient. | Retry per backoff schedule. |
| `429` (Too Many Requests) | Treated as transient. Honour `Retry-After` header if present (clamp to ≤ next scheduled backoff so the bounded budget still applies). | Retry per backoff schedule. |
| `5xx` | Transient server error. | Retry per backoff schedule. |
| Network error / timeout | Transient. | Retry per backoff schedule. |

---

## 2. Retry policy

| Setting | Default | Range |
|---------|---------|-------|
| `MaxAttempts` | `4` (= 1 initial + 3 retries) | `[1, 10]` |
| `Backoffs` | `[100ms, 500ms, 2s]` | First N-1 backoffs MUST be present; values MUST monotonically increase. |
| `Jitter` | `±20%` symmetric | applied independently to each backoff at sleep time |
| `HTTPTimeout` per attempt | `5s` | `[1s, 30s]` |
| Total worst-case latency | `≤ MaxAttempts × HTTPTimeout + Σ(backoffs+jitter)` ≈ `4×5s + (100ms+500ms+2s)*1.2` ≈ **23.1 s** worst-case | hard upper bound — the sink MUST respect `ctx` cancellation and abort the loop early |

The sink MUST respect `ctx.Done()` between attempts and MUST NOT
sleep past `ctx` deadline. If `ctx` cancels mid-attempt the sink
returns the context error wrapped in `ErrEmissionFailed`.

---

## 3. Public Go API additions in `pkg/audit`

```go
// pkg/audit/auditor.go (additions; existing exports unchanged)

// HTTPConfig configures an HTTP sink.
type HTTPConfig struct {
    BaseURL      string        `mapstructure:"base_url"`        // e.g. http://client-auditor.agentkeeper.svc.cluster.local:8088
    Timeout      time.Duration `mapstructure:"timeout"`         // per-attempt; default 5s
    MaxAttempts  int           `mapstructure:"max_attempts"`    // default 4
    Backoffs     []time.Duration `mapstructure:"backoffs"`      // default [100ms, 500ms, 2s]; len MUST be MaxAttempts-1
    HTTPClient   *http.Client  `mapstructure:"-"`               // optional override (for tests)
    Service      string        `mapstructure:"-"`               // build-time const from each cmd/<service>/main.go; populates the <service> segment of the §1 User-Agent header (`agentkeeper-audit/<service>/<version>`); defaults to "unknown"
    Version      string        `mapstructure:"-"`               // build-time const from each cmd/<service>/main.go; populates the <version> segment of the §1 User-Agent header; defaults to "0.0.0"
}

// NewHTTPAuditor returns a new HTTP-sink Auditor.
// The returned implementation is safe for concurrent use.
func NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error) { /* ... */ }

// NewMultiAuditor composes N sinks behind the Auditor interface.
// The first sink (index 0) MUST be the durable sink (typically a
// FileWriter); errors from sinks at index ≥ 1 are logged + counted
// but NOT returned to the caller. Errors from index 0 propagate.
func NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error) { /* ... */ }

// Sentinel errors (additions to pkg/audit/errors.go)
var (
    ErrAuditorRejected = errors.New("auditor rejected event (4xx)")  // 4xx response — terminal
    ErrEmissionFailed  = errors.New("audit HTTP emission failed after retries") // bounded retries exhausted
)
```

`audit.Auditor` (the existing public interface) is **unchanged**.

---

## 4. `MultiAuditor` fan-out semantics (Decision 5)

### `Write`

```go
func (m *MultiAuditor) Write(ctx context.Context, e Event) (WriteResult, error) {
    primary, err := m.sinks[0].Write(ctx, e)
    if err != nil {
        return WriteResult{}, err  // primary failure propagates — caller's request fails
    }

    // FR-061 — backfill the FileWriter-assigned ID before fanning
    // out to secondaries. The FileWriter primary mutates a copy of
    // Event (Go pass-by-value) so the caller's `e` reaches us with
    // ID == ""; without this backfill the HTTP secondary cannot
    // emit `X-Agentkeeper-Request-Id` per §1 Headers.
    e.ID = primary.ID

    for i := 1; i < len(m.sinks); i++ {
        if _, err := m.sinks[i].Write(ctx, e); err != nil {
            m.logger.Warn("audit.multi.sink_failure",
                zap.Int("sink_index", i),
                zap.String("event_id", primary.ID),
                zap.Error(err))
            m.failures.Add(ctx, 1, metric.WithAttributes(
                attribute.Int("sink_index", i),
                attribute.String("error_kind", classifyErr(err))))
            // intentionally swallowed — primary already accepted durably
        }
    }
    return primary, nil
}
```

### `WriteBatch`

Per-event delegation (mirrors `FileWriter.WriteBatch` shape) — calls
the per-sink `WriteBatch` on each constituent so sinks can apply their
own batching efficiencies, then returns the primary's batch result.

### `Close`

`Close` MUST call `Close` on every constituent sink in **reverse**
declaration order (LIFO — HTTP first, file last) so that an in-flight
HTTP retry sees the file sink still open (in case the retry path needs
to fall back through the file sink on a future feature). Returns the
**first** non-nil error encountered.

### `Health`

`Health` returns a `HealthStatus` whose `Healthy` and `WriterReady`
fields **mirror the primary sink** verbatim. The primary is the
durability tier — its status is the canonical gating signal for
`/healthz`. Secondary HTTP-sink degradation surfaces ONLY via
metrics (`audit_multi_sink_failures_total`) + structured logs
(`audit.multi.secondary_unhealthy` Warn) and MUST NOT flip the
composite `Healthy` flag. Reporting an unhealthy composite when the
durable file sink is healthy would mis-signal a primary failure to
operators; the primary-gating shape is what `/healthz` consumers
expect.

---

## 5. Per-service config block

### YAML (per-service `configmap.yaml` patch in
`deploy/kustomize/dev/kind/auditor-config-patch.yaml`)

```yaml
auditor:
  base_url: "http://client-auditor.agentkeeper.svc.cluster.local:8088"
  timeout: "5s"
  max_attempts: 4
```

### Go struct (added to each of `cmd/client-admin/config.go`,
`cmd/session-manager/config.go`, `cmd/secret-broker/config.go`)

```go
// AuditorConfig holds optional central-auditor HTTP-sink settings.
// When BaseURL is empty, the service uses file-sink-only audit
// (existing behaviour unchanged — FR-061).
type AuditorConfig struct {
    BaseURL     string        `mapstructure:"base_url"`
    Timeout     time.Duration `mapstructure:"timeout"`       // default 5s
    MaxAttempts int           `mapstructure:"max_attempts"`  // default 4
}
```

### Defaults

```go
v.SetDefault("auditor.base_url", "")
v.SetDefault("auditor.timeout", "5s")
v.SetDefault("auditor.max_attempts", 4)
```

### Env var bindings

`AGENTKEEPER_AUDITOR_BASE_URL`, `AGENTKEEPER_AUDITOR_TIMEOUT`,
`AGENTKEEPER_AUDITOR_MAX_ATTEMPTS` (per the existing
`SetEnvKeyReplacer(".", "_")` convention).

### Constructor wiring (per service `cmd/<service>/main.go`)

```go
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
    file, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
    if err != nil {
        return nil, fmt.Errorf("audit file sink: %w", err)
    }
    if cfg.Auditor.BaseURL == "" {
        return file, nil
    }
    httpAud, err := audit.NewHTTPAuditor(audit.HTTPConfig{
        BaseURL:     cfg.Auditor.BaseURL,
        Timeout:     cfg.Auditor.Timeout,
        MaxAttempts: cfg.Auditor.MaxAttempts,
        Service:     "<service>",          // build-time const, e.g. "client-admin"
        Version:     buildVersion,         // build-time const from each cmd/<service>/main.go
    }, logger)
    if err != nil {
        _ = file.Close(context.Background())
        return nil, fmt.Errorf("audit http sink: %w", err)
    }
    return audit.NewMultiAuditor(logger, file, httpAud)
}
```

The `client-auditor` service does NOT add this block — it IS the
central auditor.

---

## 6. Observability surface (FR-201)

### Metrics

| Metric | Type | Labels | Source |
|--------|------|--------|--------|
| `audit_http_emit_total` | Counter | `status` ∈ {`success`, `retry`, `failure`, `rejected`} | `pkg/audit/http_sink.go` |
| `audit_http_emit_duration_seconds` | Histogram | `status` ∈ {`success`, `failure`, `rejected`} | `pkg/audit/http_sink.go` |
| `audit_http_emit_attempts` | Histogram | (none) | `pkg/audit/http_sink.go` — distribution of attempts per Write |
| `audit_multi_sink_failures_total` | Counter | `sink_index` (int), `error_kind` (string) | `pkg/audit/multi.go` |

All metric names are reserved in the `github.com/bivas/agentkeeper/pkg/audit`
meter (existing `meterName` constant).

### Spans

| Span name | Attributes |
|-----------|------------|
| `audit.HTTPSink.Write` | `auditor.base_url`, `event.id`, `attempts`, `status` |
| `audit.MultiAuditor.Write` | `event.id`, `sinks_count` |
| `audit.MultiAuditor.WriteBatch` | `sinks_count`, `batch_size` |

### Structured logs (zap)

| Key | Level | When | Required fields |
|-----|-------|------|-----------------|
| `audit.http.emit` | `INFO` | Successful POST | `event_id`, `endpoint`, `attempts`, `latency_ms` |
| `audit.http.retry` | `WARN` | Transient failure → retry | `event_id`, `endpoint`, `attempt`, `next_backoff_ms`, `error` |
| `audit.http.failed` | `ERROR` | Bounded retries exhausted | `event_id`, `endpoint`, `attempts`, `error` |
| `audit.http.rejected` | `WARN` | 4xx response (terminal) | `event_id`, `endpoint`, `status`, `body` (truncated to 1 KiB) |
| `audit.multi.sink_failure` | `WARN` | Secondary sink returned an error | `event_id`, `sink_index`, `error` |
| `audit.multi.secondary_unhealthy` | `WARN` | Secondary sink reports `Healthy=false` during a `Health()` call (composite stays primary-gated) | `sink_index`, `primary_healthy` |

---

## 7. Forbidden patterns (Constitution gate)

These patterns MUST NOT appear in implementer code; reviewers reject on sight:

1. **No `http.Client` outside `pkg/audit`** — service business logic
   in `cmd/client-admin/`, `cmd/session-manager/`, `cmd/secret-broker/`
   MUST NOT acquire a direct HTTP client to the central auditor.
   `grep -RE "http.NewRequest.*auditor|http.Get.*auditor|http.Post.*auditor"`
   under `cmd/{client-admin,session-manager,secret-broker}/` MUST
   return zero matches at PR-creation time. (FR-202; Constitution
   Principle III.)
2. **No silent `_ = sink.Write(...)`** — every `Write` return MUST be
   explicitly handled. Errors from the primary sink propagate; errors
   from secondary sinks log + count (the `MultiAuditor` does this in
   one place; service code does not call secondary sinks directly).
   (FR-200; Constitution Principle V.)
3. **No `panic` on auditor failure** — auditor failures MUST surface
   as errors / metrics / logs, never as process termination. (FR-200;
   Constitution Principle V.)
4. **No in-process queue / goroutine for retries** — retries are
   synchronous within the calling goroutine (Decision 4). Background
   workers are out of scope and require a separate design pass.
   (Principle II.)
5. **No 4xx retry** — 4xx responses are terminal (Decision 4 / §1).

---

## 8. Test surface

### Unit (in `pkg/audit/`)

| Test | Asserts |
|------|---------|
| `TestHTTPSink_SuccessOnFirstAttempt` | One POST, `audit_http_emit_total{status="success"}` += 1, returns nil. |
| `TestHTTPSink_RetryOn5xxThenSuccess` | 2 POSTs (500 → 200), `audit_http_emit_total{status="retry"}` += 1, `success` += 1, returns nil. |
| `TestHTTPSink_ExhaustedRetries` | 4 POSTs (all 500), returns `ErrEmissionFailed`, `failure` += 1. |
| `TestHTTPSink_4xxIsTerminal` | 1 POST (400), returns `ErrAuditorRejected`, `rejected` += 1, no retry. |
| `TestHTTPSink_RespectsContextCancel` | Cancellation between attempts aborts the loop within 50 ms. |
| `TestHTTPSink_429HonoursRetryAfter` | Sleep duration is the min of `Retry-After` and the next scheduled backoff. |
| `TestMultiAuditor_PrimaryFailurePropagates` | Primary err → caller sees err; secondary not called. |
| `TestMultiAuditor_SecondaryFailureSwallowed` | Primary OK + secondary err → caller sees nil; counter += 1; warn logged. |
| `TestMultiAuditor_FirstSinkMustBeFile_Init` | Constructor accepts variadic; tests assert callers always place file at index 0. |
| `TestMultiAuditor_CloseLIFO` | Close order is reverse of construction; first error propagated. |

### System (default `make test-system` Testcontainers gate)

`tests/system/us2_audit_http_sink_test.go` (`//go:build system`)
exercises the live HTTP sink end-to-end through the default
`make test-system` gate. Per Constitution Principle I and SC-005, US-2
MUST land in the default Testcontainers gate (not the opt-in
`make test-kind` gate) so a "passing end-to-end system test" exists for
US-2 in the standard CI run. The test fixture composes:

- `postgres:18-alpine` via the existing `internal/testutil/pgcontainer/`
  helper.
- The `client-auditor` binary via a new
  `internal/testutil/auditorcontainer/` helper (mirrors `pgcontainer`'s
  shape; ships in this feature).
- An in-process `secret-broker` (or the broker binary, decided in
  tasks) configured with the auditor's ephemeral host port via the
  per-service `auditor.base_url` config block (this contract §5).

The test walks the FR-061 demo flow against this Testcontainers
topology and asserts:

- The auditor's `audit_http_emit_total{status="success"}` counter
  increments once per emitted event from each of the calling services.
- The auditor's persisted JSONL file (under its PVC mount) contains
  the expected events after the flow completes.
- Restart-safety (SC-003): tear down and re-create the broker
  Testcontainer mid-flow, replay one event, then assert the auditor's
  JSONL file contains both the pre-restart and post-restart events
  (the file sink's durability backstop satisfies FR-063 even when the
  HTTP retry budget is exhausted).

This Testcontainers-resident placement is what the plan's Constitution
Check Principle I PASS rationale rests on (`plan.md` §Constitution
Check, row I) and is what `data-model.md` Cross-Entity Invariant 4
asserts ("a Testcontainers test in the existing system suite — NOT in
`tests/system/kind/`"). The four Kind-host stories (US-1 / US-3 / US-4
/ US-5) live in `tests/system/kind/` under the opt-in
`make test-kind` gate; US-2 is the only story that ships in the
default `make test-system` gate.

The Multi-sink unit tests are the contract gate; the
Testcontainers-resident US-2 system test is the production-realism
gate. Both MUST pass before Ship.
