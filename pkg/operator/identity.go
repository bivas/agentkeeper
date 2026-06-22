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
