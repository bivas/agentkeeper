package audit

import "time"

// RetentionConfig is the retention policy for the audit storage directory.
type RetentionConfig struct {
	Enabled      bool          `mapstructure:"enabled"`
	MaxAge       time.Duration `mapstructure:"max_age"`
	MaxTotalSize int64         `mapstructure:"max_total_size"`
	Interval     time.Duration `mapstructure:"interval"`
}

// DefaultRetentionConfig returns the production-safe defaults (90d / 10 GiB / 24h, enabled).
func DefaultRetentionConfig() RetentionConfig {
	return RetentionConfig{
		Enabled:      true,
		MaxAge:       2160 * time.Hour,
		MaxTotalSize: 10 << 30,
		Interval:     24 * time.Hour,
	}
}

// Validate substitutes documented defaults for non-positive MaxAge, MaxTotalSize, or Interval.
func (c *RetentionConfig) Validate() {
	def := DefaultRetentionConfig()
	if c.MaxAge <= 0 {
		c.MaxAge = def.MaxAge
	}
	if c.MaxTotalSize <= 0 {
		c.MaxTotalSize = def.MaxTotalSize
	}
	if c.Interval <= 0 {
		c.Interval = def.Interval
	}
}

// CurrentFileProvider reports the base name of the audit file currently open
// for writing. Retention MUST NOT delete this file (FR-005).
type CurrentFileProvider interface {
	CurrentFile() string
}

// TODO(T004): add compile-time assertion after FileWriter.CurrentFile() lands:
// var _ CurrentFileProvider = (*FileWriter)(nil)
