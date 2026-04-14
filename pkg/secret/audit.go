package secret

import "context"

// AuditEmitter sends audit events with best-effort delivery.
// Failures are logged and metriced but do not block the caller.
type AuditEmitter interface {
	Emit(ctx context.Context, event AuditEvent)
}

// AuditEvent represents a single auditable action on a secret.
type AuditEvent struct {
	Action     string
	ActorID    string
	ActorType  string
	TargetID   string
	TargetType string
	Result     string
	Metadata   map[string]string
}
