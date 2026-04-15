package secret

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionContext_RoundTrip(t *testing.T) {
	sc := SessionContext{
		ClientID:      "client-123",
		SessionID:     "session-456",
		CorrelationID: "corr-789",
	}

	ctx := WithSessionContext(context.Background(), sc)
	got, ok := SessionContextFromContext(ctx)

	require.True(t, ok)
	assert.Equal(t, sc.ClientID, got.ClientID)
	assert.Equal(t, sc.SessionID, got.SessionID)
	assert.Equal(t, sc.CorrelationID, got.CorrelationID)
}

func TestSessionContext_EmptyContext(t *testing.T) {
	got, ok := SessionContextFromContext(context.Background())

	assert.False(t, ok)
	assert.Equal(t, SessionContext{}, got)
}

func TestSessionContext_OverwritesPrevious(t *testing.T) {
	first := SessionContext{ClientID: "first", SessionID: "s1", CorrelationID: "c1"}
	second := SessionContext{ClientID: "second", SessionID: "s2", CorrelationID: "c2"}

	ctx := WithSessionContext(context.Background(), first)
	ctx = WithSessionContext(ctx, second)

	got, ok := SessionContextFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, "second", got.ClientID)
	assert.Equal(t, "s2", got.SessionID)
	assert.Equal(t, "c2", got.CorrelationID)
}
