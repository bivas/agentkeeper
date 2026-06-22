# Contract: Retention Configuration & SDK Seam

**Feature**: 018-audit-retention | **Status**: design contract for `/speckit-tasks`

This feature exposes two internal contracts: (1) the **configuration** surface operators set,
and (2) the **Go SDK seam** the application layer wires. There is **no HTTP/MCP/CLI surface** —
retention is a background goroutine.

---

## 1. Configuration contract (FR-001)

### YAML (client-auditor `config.yaml` / ConfigMap)

```yaml
retention:
  enabled: true          # master switch; default true (FR-012)
  max_age: 2160h         # 90 days; files older (by date partition) are age-eligible (FR-003)
  max_total_size: 10737418240   # 10 GiB byte ceiling (10737418240 = 10 × 1024³ bytes; NOT decimal GB)
  interval: 24h          # sweep cadence (FR-006)
```

### Defaults (viper `setDefaults`)

| Key                      | Default value         | Notes                                  |
|--------------------------|-----------------------|----------------------------------------|
| `retention.enabled`      | `true`                | Guardrail on by default (FR-012)       |
| `retention.max_age`      | `"2160h"` (90 days)   | Parsed as `time.Duration`              |
| `retention.max_total_size` | `10737418240` (10 GiB = `10 << 30`) | Raw byte count (`int64`); compared directly against on-disk file sizes. Uses **binary GiB** (1024³), not decimal GB (1000³). |
| `retention.interval`     | `"24h"`               | Parsed as `time.Duration`              |

### Environment overrides

Follows the existing `AGENTKEEPER_` prefix + `.`→`_` replacer:
`AGENTKEEPER_RETENTION_ENABLED`, `AGENTKEEPER_RETENTION_MAX_AGE`,
`AGENTKEEPER_RETENTION_MAX_TOTAL_SIZE`, `AGENTKEEPER_RETENTION_INTERVAL`.

### Normalization rules

- Any of `max_age`, `max_total_size`, `interval` ≤ 0 ⇒ the field falls back to its default
  (spec Edge Case "disabled or unset ⇒ defaults apply"). The policy is never silently no-op'd
  while `enabled: true`.
- `enabled: false` ⇒ the sweeper is not started; no sweep runs and no deletions occur (FR-012).

---

## 2. Go SDK seam contract

Added to `pkg/audit`:

```go
// RetentionConfig is the retention policy for the audit storage directory.
type RetentionConfig struct {
    Enabled      bool          `mapstructure:"enabled"`
    MaxAge       time.Duration `mapstructure:"max_age"`
    MaxTotalSize int64         `mapstructure:"max_total_size"`
    Interval     time.Duration `mapstructure:"interval"`
}

// DefaultRetentionConfig returns the production-safe defaults (90d / 10GiB / 24h, enabled).
func DefaultRetentionConfig() RetentionConfig

// CurrentFileProvider reports the base name of the audit file currently open
// for writing. Retention MUST NOT delete this file (FR-005).
type CurrentFileProvider interface {
    CurrentFile() string
}

// Cleaner runs scheduled retention sweeps over an audit storage directory.
type Cleaner struct { /* unexported fields */ }

// NewCleaner builds a Cleaner. dir is the audit output directory; protected
// supplies the open-file name to skip; logger is required.
func NewCleaner(dir string, cfg RetentionConfig, protected CurrentFileProvider, logger *zap.Logger) (*Cleaner, error)

// Start launches the background sweep loop (no-op error if already started).
// Honors ctx cancellation.
func (c *Cleaner) Start(ctx context.Context)

// Stop signals the loop to exit; safe to call once, idempotent.
func (c *Cleaner) Stop()

// sweep performs one retention pass. Exposed (unexported) for unit testing via
// a thin test seam; production callers go through Start.
```

### `FileWriter` addition (implements the seam)

```go
// CurrentFile returns the base name of the file currently open for writing,
// or "" if none. Safe for concurrent use.
func (fw *FileWriter) CurrentFile() string
```

`var _ CurrentFileProvider = (*FileWriter)(nil)` is asserted at compile time.

### Behavioral guarantees (test-checkable)

| ID | Guarantee                                                                                 | Maps to |
|----|-------------------------------------------------------------------------------------------|---------|
| C1 | `CurrentFile()` is never returned as a deletion candidate by any sweep                     | FR-005  |
| C2 | A file whose `datePartition < now()-MaxAge` and is not protected is deleted with reason `age` | FR-003 |
| C3 | When total > `MaxTotalSize`, files are deleted oldest-first (date, seq) until total ≤ cap   | FR-004  |
| C4 | Both passes run in one sweep; size pass operates on what age pass left                      | FR-002  |
| C5 | Non-matching filenames are never parsed or deleted                                          | FR-010  |
| C6 | An `os.Remove` failure logs ERROR, increments error counter, and the sweep continues       | FR-009  |
| C7 | A new tick during an in-progress sweep does not start a concurrent sweep                    | FR-011  |
| C8 | `Stop()` (or ctx cancel) terminates the loop without a pending sweep racing teardown        | FR-006  |
