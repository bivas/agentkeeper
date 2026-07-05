package sessions

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func aggregateSessions(clientID string, sessions []DownstreamSession) (ClientSessionGroup, error) {
	if len(sessions) == 0 {
		return ClientSessionGroup{}, fmt.Errorf("no sessions")
	}
	acc := newGroupAccumulator(sessions[0])
	acc.clientID = clientID
	for _, s := range sessions {
		if err := acc.add(s); err != nil {
			return ClientSessionGroup{}, err
		}
	}
	return acc.finalize()
}

func ts(hour int) string {
	return time.Date(2026, 6, 15, hour, 0, 0, 0, time.UTC).Format(time.RFC3339)
}

func TestGroupAccumulator_AggregatesMinMax(t *testing.T) {
	sessions := []DownstreamSession{
		{ClientID: "client-a", CreatedAt: ts(3), ExpiresAt: ts(5), LastActivityAt: ts(4), RotatedAt: strPtr(ts(2))},
		{ClientID: "client-a", CreatedAt: ts(1), ExpiresAt: ts(6), LastActivityAt: ts(2), RotatedAt: strPtr(ts(1))},
		{ClientID: "client-a", CreatedAt: ts(2), ExpiresAt: ts(4), LastActivityAt: ts(5), RotatedAt: strPtr(ts(4))},
	}

	group, err := aggregateSessions("client-a", sessions)
	require.NoError(t, err)

	assert.Equal(t, 3, group.SessionCount)
	assert.Equal(t, ts(1), group.EarliestCreatedAt)
	assert.Equal(t, ts(6), group.LatestExpiresAt)
	assert.Equal(t, ts(5), group.LatestActivityAt)
	assert.Equal(t, ts(4), group.LatestRotationAt, "latestRotationAt = max(rotatedAt)")
	assert.NotEqual(t, group.LatestActivityAt, group.LatestRotationAt)
}

func TestGroupAccumulator_SingleSession(t *testing.T) {
	sessions := []DownstreamSession{
		{ClientID: "solo", CreatedAt: ts(2), ExpiresAt: ts(4), LastActivityAt: ts(3), RotatedAt: strPtr(ts(2))},
	}

	group, err := aggregateSessions("solo", sessions)
	require.NoError(t, err)

	assert.Equal(t, 1, group.SessionCount)
	assert.Equal(t, ts(2), group.EarliestCreatedAt)
	assert.Equal(t, ts(4), group.LatestExpiresAt)
	assert.Equal(t, ts(3), group.LatestActivityAt)
	assert.Equal(t, ts(2), group.LatestRotationAt)
}

func TestGroupAccumulator_NeverRotatedGroup(t *testing.T) {
	sessions := []DownstreamSession{
		{ClientID: "client-a", CreatedAt: ts(1), ExpiresAt: ts(3), LastActivityAt: ts(2)},
		{ClientID: "client-a", CreatedAt: ts(2), ExpiresAt: ts(4), LastActivityAt: ts(3)},
	}

	group, err := aggregateSessions("client-a", sessions)
	require.NoError(t, err)

	assert.Equal(t, ts(3), group.LatestActivityAt)
	assert.Empty(t, group.LatestRotationAt, "never-rotated group must not fall back to activity proxy")
}

func TestGroupAccumulator_MixedRotatedAndNeverRotated(t *testing.T) {
	sessions := []DownstreamSession{
		{ClientID: "client-a", CreatedAt: ts(1), ExpiresAt: ts(3), LastActivityAt: ts(5)},
		{ClientID: "client-a", CreatedAt: ts(2), ExpiresAt: ts(4), LastActivityAt: ts(4), RotatedAt: strPtr(ts(2))},
		{ClientID: "client-a", CreatedAt: ts(3), ExpiresAt: ts(5), LastActivityAt: ts(3), RotatedAt: strPtr(ts(3))},
	}

	group, err := aggregateSessions("client-a", sessions)
	require.NoError(t, err)

	assert.Equal(t, ts(5), group.LatestActivityAt)
	assert.Equal(t, ts(3), group.LatestRotationAt, "mixed group takes max over populated rotatedAt only")
}

func TestGroupProcessor_EmitsOnClientBoundary(t *testing.T) {
	proc := newGroupProcessor("", zap.NewNop())

	var emitted []ClientSessionGroup
	feed := func(items ...DownstreamSession) {
		for _, s := range items {
			if g, ok := proc.feed(s); ok {
				emitted = append(emitted, g)
			}
		}
	}

	feed(
		DownstreamSession{ClientID: "client-a", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
		DownstreamSession{ClientID: "client-a", CreatedAt: ts(2), ExpiresAt: ts(3), LastActivityAt: ts(2)},
		DownstreamSession{ClientID: "client-b", CreatedAt: ts(1), ExpiresAt: ts(4), LastActivityAt: ts(3)},
	)

	require.Len(t, emitted, 1)
	assert.Equal(t, "client-a", emitted[0].ClientID)
	assert.Equal(t, 2, emitted[0].SessionCount)

	if g, ok := proc.finalize(); ok {
		emitted = append(emitted, g)
	}
	require.Len(t, emitted, 2)
	assert.Equal(t, "client-b", emitted[1].ClientID)
	assert.Equal(t, 1, emitted[1].SessionCount)
}

func TestGroupProcessor_EmitsOnStreamEnd(t *testing.T) {
	proc := newGroupProcessor("", zap.NewNop())

	var emitted []ClientSessionGroup
	for _, s := range []DownstreamSession{
		{ClientID: "only", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
	} {
		if g, ok := proc.feed(s); ok {
			emitted = append(emitted, g)
		}
	}

	require.Empty(t, emitted)
	g, ok := proc.finalize()
	require.True(t, ok)
	assert.Equal(t, "only", g.ClientID)
}

func TestGroupProcessor_SkipsThroughLastEmittedClient(t *testing.T) {
	proc := newGroupProcessor("client-a", zap.NewNop())

	var emitted []ClientSessionGroup
	for _, s := range []DownstreamSession{
		{ClientID: "client-a", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
		{ClientID: "client-b", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
	} {
		if g, ok := proc.feed(s); ok {
			emitted = append(emitted, g)
		}
	}

	require.Empty(t, emitted)
	g, ok := proc.finalize()
	require.True(t, ok)
	assert.Equal(t, "client-b", g.ClientID)
}
