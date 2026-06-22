package audit

import "context"

// SetRetentionSweepHook replaces sweep execution in the Start loop. For unit tests only.
func SetRetentionSweepHook(c *Cleaner, hook func(ctx context.Context) error) {
	c.sweepHook = hook
}
