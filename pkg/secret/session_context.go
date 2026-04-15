package secret

import "context"

// SessionContext carries caller identity fields through context.Context
// for every secret access request in MCP mode.
type SessionContext struct {
	ClientID      string
	SessionID     string
	CorrelationID string
}

type sessionContextKeyType struct{}

var sessionContextKey = sessionContextKeyType{}

// WithSessionContext returns a new context with the given SessionContext stored.
func WithSessionContext(ctx context.Context, sc SessionContext) context.Context {
	return context.WithValue(ctx, sessionContextKey, sc)
}

// SessionContextFromContext retrieves the SessionContext from ctx.
// Returns the zero value and false if no SessionContext is present.
func SessionContextFromContext(ctx context.Context) (SessionContext, bool) {
	sc, ok := ctx.Value(sessionContextKey).(SessionContext)
	return sc, ok
}
