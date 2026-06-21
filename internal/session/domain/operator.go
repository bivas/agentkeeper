package domain

import "context"

// OperatorIdentity carries the acting operator for audit attribution.
// It is stored on context.Context and never persisted.
type OperatorIdentity struct {
	ID   string
	Type string
}

type operatorContextKey struct{}

var operatorKey = operatorContextKey{}

// DefaultOperatorIdentity is returned when no operator is set on the context.
var DefaultOperatorIdentity = OperatorIdentity{ID: "system", Type: "system"}

// WithOperator returns a new context carrying the given operator identity.
func WithOperator(ctx context.Context, op OperatorIdentity) context.Context {
	return context.WithValue(ctx, operatorKey, op)
}

// OperatorFromContext retrieves the operator identity from ctx.
// When none is set, it returns DefaultOperatorIdentity.
func OperatorFromContext(ctx context.Context) OperatorIdentity {
	op, ok := ctx.Value(operatorKey).(OperatorIdentity)
	if !ok {
		return DefaultOperatorIdentity
	}
	return op
}
