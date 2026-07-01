// Package operator carries request-scoped operator identity for audit attribution.
package operator

import (
	"context"
	"strings"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// Identity holds the acting operator's display name and email extracted from request headers.
type Identity struct {
	Name  string
	Email string
}

type ctxKey struct{}

var identityKey ctxKey

// WithIdentity stores id in ctx for the remainder of the request.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityKey, id)
}

// FromContext returns the stored identity and whether one was present.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(identityKey).(Identity)
	return id, ok
}

type correlationCtxKey struct{}

var correlationKey correlationCtxKey

// WithCorrelationID stores a request-scoped correlation ID in ctx so audit
// emitters can stamp downstream events with the same ID the caller (e.g.
// dashboard-api) attached to its own operator-intent event, letting
// consumers join a multi-service action across audit logs.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, correlationKey, id)
}

// CorrelationIDFromContext returns the stored correlation ID, or "" if none
// was propagated for this request.
func CorrelationIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(correlationKey).(string)
	return id
}

// Attribution derives audit actor fields from this identity.
// Blank or whitespace-only name and email yield system attribution.
func (i Identity) Attribution() (actorType, actorID, actorName string) {
	name := strings.TrimSpace(i.Name)
	email := strings.TrimSpace(i.Email)
	if name != "" || email != "" {
		if name != "" {
			return audit.ActorTypeOperator, name, name
		}
		return audit.ActorTypeOperator, email, ""
	}
	return audit.ActorTypeSystem, audit.ActorTypeSystem, ""
}
