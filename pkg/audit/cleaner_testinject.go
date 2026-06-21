package audit

import (
	"context"
	"time"
)

// RunRetentionSweep executes one retention sweep. Exported for system tests.
func RunRetentionSweep(c *Cleaner, ctx context.Context) error {
	return c.sweep(ctx)
}

// SetRetentionNowFunc overrides the clock used by retention sweeps. For system tests.
func SetRetentionNowFunc(c *Cleaner, now func() time.Time) {
	c.now = now
}
