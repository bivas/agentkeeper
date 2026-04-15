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

// IdentityMetadata carries caller identity fields through context for audit enrichment.
type IdentityMetadata struct {
	AuthMethod string
	KeyPrefix  string
	KeyID      string
	SessionID  string
}

type identityMetadataKeyType struct{}

var identityMetadataKey = identityMetadataKeyType{}

// WithIdentityMetadata returns a new context with identity metadata stored.
func WithIdentityMetadata(ctx context.Context, m IdentityMetadata) context.Context {
	return context.WithValue(ctx, identityMetadataKey, m)
}

// IdentityMetadataFromContext retrieves the identity metadata from ctx.
func IdentityMetadataFromContext(ctx context.Context) (IdentityMetadata, bool) {
	m, ok := ctx.Value(identityMetadataKey).(IdentityMetadata)
	return m, ok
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
