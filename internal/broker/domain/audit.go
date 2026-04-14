package domain

import "context"

// BrokerAuditEvent represents a broker-specific audit event for an access attempt.
type BrokerAuditEvent struct {
	EventType     string
	CorrelationID string
	ClientID      string
	SecretPath    string
	ProviderType  string
	Result        string
	Reason        string
	Metadata      map[string]string
}

// AuditEmitter emits audit events on a best-effort basis.
// Failures are logged and counted internally — Emit never returns an error.
type AuditEmitter interface {
	Emit(ctx context.Context, event BrokerAuditEvent)
}
