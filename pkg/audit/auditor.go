// Package audit defines the Auditor contract and configuration for audit logging.
package audit

import (
	"context"
	"net/http"
	"time"

	"go.uber.org/zap"
)

// WriteResult contains the server-assigned fields for an accepted event.
type WriteResult struct {
	ID        string
	Timestamp time.Time
}

// Auditor is the primary interface for writing audit events. All implementations
// must be safe for concurrent use.
type Auditor interface {
	Write(ctx context.Context, event Event) (WriteResult, error)
	WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error)
	Close(ctx context.Context) error
	Health() HealthStatus
}

// Config holds the runtime configuration for a file-based Auditor.
type Config struct {
	OutputDir          string        `mapstructure:"output_dir"`
	MaxFileSize        int64         `mapstructure:"max_file_size"`
	RotateDayBoundary  bool          `mapstructure:"rotate_day_boundary"`
	FsyncPerEvent      bool          `mapstructure:"fsync_per_event"`
	BatchFsyncInterval time.Duration `mapstructure:"batch_fsync_interval"`
	DrainTimeout       time.Duration `mapstructure:"drain_timeout"`
}

// DefaultConfig returns a Config with production-safe defaults.
func DefaultConfig() Config {
	return Config{
		OutputDir:          "/var/lib/agentkeeper/audit",
		MaxFileSize:        1 << 30, // 1 GB
		RotateDayBoundary:  true,
		FsyncPerEvent:      true,
		BatchFsyncInterval: 0,
		DrainTimeout:       30 * time.Second,
	}
}

// NewFileAuditor creates a file-based Auditor that persists events as
// append-only JSON Lines. The caller must call Close during shutdown.
func NewFileAuditor(cfg Config, logger *zap.Logger) (Auditor, error) {
	return newFileWriter(cfg, logger)
}

// HTTPConfig configures an HTTP-sink Auditor that emits audit events to the
// central client-auditor service. Field semantics + defaults are pinned by
// specs/010-kind-up-dev/contracts/audit-http-sink.md §3 + §5.
type HTTPConfig struct {
	// BaseURL is the auditor base URL — e.g.
	// http://client-auditor.agentkeeper.svc.cluster.local:8088 . When empty
	// callers SHOULD NOT construct an HTTPSink; the file-only path remains
	// the supported zero-value behaviour (FR-061).
	BaseURL string `mapstructure:"base_url"`

	// Timeout caps each individual HTTP attempt. Default 5s; valid range
	// [1s, 30s]. The total worst-case latency is bounded by
	// MaxAttempts × Timeout + Σ(backoffs+jitter).
	Timeout time.Duration `mapstructure:"timeout"`

	// MaxAttempts is 1 initial POST + (MaxAttempts-1) retries. Default 4;
	// valid range [1, 10]. len(Backoffs) MUST equal MaxAttempts-1.
	MaxAttempts int `mapstructure:"max_attempts"`

	// Backoffs is the per-retry sleep schedule (before jitter). Default
	// [100ms, 500ms, 2s]; values MUST monotonically increase. ±20%
	// symmetric jitter is applied at sleep time, never at config load.
	Backoffs []time.Duration `mapstructure:"backoffs"`

	// Service identifies the calling service in the User-Agent header
	// ("agentkeeper-audit/<service>/<version>"). Optional — defaults to
	// "unknown" when empty so logs/metrics still attribute a label.
	Service string `mapstructure:"service"`

	// Version is the build version surfaced in the User-Agent header.
	// Optional — defaults to "0.0.0" when empty.
	Version string `mapstructure:"version"`

	// HTTPClient is an optional override for tests (e.g. an httptest.Server
	// transport). Production callers leave this nil; the constructor builds
	// a *http.Client with Timeout populated from Timeout.
	HTTPClient *http.Client `mapstructure:"-"`
}

// NewHTTPAuditor returns a new HTTP-sink Auditor that POSTs each Event to
// {BaseURL}/v1/events with the bounded retry policy in §2 of
// audit-http-sink.md. The returned implementation is safe for concurrent use.
//
// The HTTP sink is best-effort delivery; callers requiring durability MUST
// pair it with a file-sink primary via NewMultiAuditor (Cross-Entity
// Invariant 3 in specs/010-kind-up-dev/data-model.md).
func NewHTTPAuditor(cfg HTTPConfig, logger *zap.Logger) (Auditor, error) {
	return newHTTPSink(cfg, logger)
}

// NewMultiAuditor composes N sinks behind a single Auditor interface with
// "primary + best-effort secondaries" fan-out semantics:
//
//   - sinks[0] is the primary (file) sink — its error propagates to the
//     caller, the caller's request fails when it fails. This sink is the
//     durability tier and MUST be a file-backed Auditor (Cross-Entity
//     Invariant 3); the constructor refuses to build with a non-FileWriter
//     primary so the restart-safety contract (SC-003 / Q2=A) cannot be
//     subverted by an accidental [http, file] ordering.
//   - sinks[i>=1] are best-effort secondaries — failures are logged
//     ("audit.multi.sink_failure" Warn) and counted via
//     audit_multi_sink_failures_total{sink_index, error_kind} but
//     intentionally swallowed so a flaky central auditor never propagates a
//     failure to a request that has already been durably accepted by the
//     file sink.
//
// At least one sink is required.
func NewMultiAuditor(logger *zap.Logger, sinks ...Auditor) (Auditor, error) {
	return newMultiAuditor(logger, sinks...)
}
