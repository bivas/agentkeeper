//go:build system

package system

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
)

func TestUS2_BFFAuditLiveTail_ForwardCursor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	env := setupBFFAuditQueryEnv(t, auditorC.BaseURL())

	base := validEventJSON_system()
	const action = "bff-livetail-action"
	for i := 0; i < 2; i++ {
		ev := copyMap(base)
		ev["action"] = action
		ev["correlationId"] = fmt.Sprintf("bff-livetail-init-%d", i)
		postAuditorEvent(t, env.auditorBaseURL, ev)
	}

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	initialParams := url.Values{
		"start":     {start},
		"end":       {end},
		"action":    {action},
		"page_size": {"1"},
	}
	resp := env.getAuditEvents(t, initialParams)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var firstPage map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&firstPage))

	marker, ok := firstPage["next_cursor"].(string)
	require.True(t, ok)
	require.NotEmpty(t, marker)

	liveTailParams := url.Values{
		"start":     {start},
		"end":       {end},
		"action":    {action},
		"after_id":  {marker},
		"page_size": {"10"},
	}

	resp = env.getAuditEvents(t, liveTailParams)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var idlePage map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&idlePage))

	idleItems, ok := idlePage["items"].([]any)
	require.True(t, ok)
	assert.Empty(t, idleItems, "idle poll with after_id must return empty items, not an error")
	assert.Equal(t, marker, idlePage["next_cursor"], "idle poll must echo after_id in next_cursor")

	newEv := copyMap(base)
	newEv["action"] = action
	newEv["correlationId"] = "bff-livetail-new"
	newID := postAuditorEvent(t, env.auditorBaseURL, newEv)

	resp = env.getAuditEvents(t, liveTailParams)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var pollPage map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&pollPage))

	gotIDs := itemIDs(t, pollPage)
	require.Len(t, gotIDs, 1)
	assert.Equal(t, newID, gotIDs[0], "after_id poll must return only strictly newer events")
	assertAscendingTimestamps(t, pollPage)
}
