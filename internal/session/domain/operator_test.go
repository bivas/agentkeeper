package domain

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWithOperator_OperatorFromContext_RoundTrip(t *testing.T) {
	op := OperatorIdentity{ID: "alice@example.com", Type: "operator"}
	ctx := WithOperator(context.Background(), op)

	got := OperatorFromContext(ctx)
	assert.Equal(t, op, got)
}

func TestOperatorFromContext_EmptyContext_ReturnsSystemDefault(t *testing.T) {
	got := OperatorFromContext(context.Background())
	assert.Equal(t, OperatorIdentity{ID: "system", Type: "system"}, got)
}
