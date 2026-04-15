package domain

import "context"

type transportKeyType struct{}

// TransportKey is the context key for the transport layer identifier ("http" or "mcp").
var TransportKey = transportKeyType{}

// TransportFromContext extracts the transport identifier from the context.
func TransportFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(TransportKey).(string); ok {
		return v
	}
	return ""
}

// BrokerAuditEvent represents a broker-specific audit event for an access attempt.
type BrokerAuditEvent struct {
	EventType     string
	CorrelationID string
	ClientID      string
	ActorType     string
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
