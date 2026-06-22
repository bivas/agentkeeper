package operator

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

func TestWithIdentity_FromContext_RoundTrip(t *testing.T) {
	id := Identity{Name: "alice", Email: "alice@example.com"}
	ctx := WithIdentity(context.Background(), id)

	got, ok := FromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, id, got)
}

func TestFromContext_EmptyContext(t *testing.T) {
	_, ok := FromContext(context.Background())
	assert.False(t, ok)
}

func TestIdentity_Attribution_NameAndEmail(t *testing.T) {
	actorType, actorID, actorName := Identity{Name: "alice", Email: "alice@example.com"}.Attribution()
	assert.Equal(t, audit.ActorTypeOperator, actorType)
	assert.Equal(t, "alice", actorID)
	assert.Equal(t, "alice", actorName)
}

func TestIdentity_Attribution_NameOnly(t *testing.T) {
	actorType, actorID, actorName := Identity{Name: "alice"}.Attribution()
	assert.Equal(t, audit.ActorTypeOperator, actorType)
	assert.Equal(t, "alice", actorID)
	assert.Equal(t, "alice", actorName)
}

func TestIdentity_Attribution_EmailOnly(t *testing.T) {
	actorType, actorID, actorName := Identity{Email: "alice@example.com"}.Attribution()
	assert.Equal(t, audit.ActorTypeOperator, actorType)
	assert.Equal(t, "alice@example.com", actorID)
	assert.Empty(t, actorName)
}

func TestIdentity_Attribution_BothBlank(t *testing.T) {
	actorType, actorID, actorName := Identity{}.Attribution()
	assert.Equal(t, audit.ActorTypeSystem, actorType)
	assert.Equal(t, audit.ActorTypeSystem, actorID)
	assert.Empty(t, actorName)
}

func TestIdentity_Attribution_WhitespaceOnly(t *testing.T) {
	actorType, actorID, actorName := Identity{Name: "  ", Email: "\t"}.Attribution()
	assert.Equal(t, audit.ActorTypeSystem, actorType)
	assert.Equal(t, audit.ActorTypeSystem, actorID)
	assert.Empty(t, actorName)
}
