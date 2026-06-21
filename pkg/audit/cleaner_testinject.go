package audit

import (
	"context"
	"time"
)

// RunRetentionSweep executes one retention sweep. Exported for system tests.
func RunRetentionSweep(c *Cleaner, ctx context.Context) error {
	_, err := c.sweep(ctx)
	return err
}

// SetRetentionNowFunc overrides the clock used by retention sweeps. For system tests.
func SetRetentionNowFunc(c *Cleaner, now func() time.Time) {
	c.now = now
}

// SetRetentionSweepHook replaces sweep execution in the Start loop. For unit tests.
func SetRetentionSweepHook(c *Cleaner, hook func(ctx context.Context) error) {
	c.sweepHook = hook
}
