// Package audit defines the Auditor contract and configuration for audit logging.
package audit

import (
	"context"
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
