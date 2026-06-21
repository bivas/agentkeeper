//go:build system

package system

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// T024: obtain marker via initial query, ingest more, poll after_id exactly-once ascending.
func TestUS2_EventsLiveTail_ForwardPolling(t *testing.T) {
	_ = dockerAvailable(t)

	srv := startQueryTestServer(t)
	base := validEventJSON_system()

	var initialIDs []string
	for i := 0; i < 2; i++ {
		ev := copyMap(base)
		ev["action"] = fmt.Sprintf("initial-%d", i)
		initialIDs = append(initialIDs, postEvent(t, srv, ev))
	}

	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	params := url.Values{
		"start":     {start},
		"end":       {end},
		"page_size": {"1"},
	}
	resp, err := http.Get(srv.URL + "/v1/events?" + params.Encode())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var firstPage map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&firstPage))
	_ = resp.Body.Close()

	marker, ok := firstPage["next_cursor"].(string)
	require.True(t, ok)
	require.NotEmpty(t, marker)

	emptyParams := url.Values{
		"start":     {start},
		"end":       {end},
		"after_id":  {marker},
		"page_size": {"10"},
	}
	resp, err = http.Get(srv.URL + "/v1/events?" + emptyParams.Encode())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var emptyPage map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&emptyPage))
	_ = resp.Body.Close()

	emptyItems, ok := emptyPage["items"].([]any)
	require.True(t, ok)
	assert.Empty(t, emptyItems)
	assert.Equal(t, marker, emptyPage["next_cursor"])

	var newIDs []string
	for i := 0; i < 2; i++ {
		ev := copyMap(base)
		ev["action"] = fmt.Sprintf("new-%d", i)
		newIDs = append(newIDs, postEvent(t, srv, ev))
	}

	resp, err = http.Get(srv.URL + "/v1/events?" + emptyParams.Encode())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var poll1 map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&poll1))
	_ = resp.Body.Close()

	poll1IDs := itemIDs(t, poll1)
	require.Len(t, poll1IDs, 2)
	assert.Equal(t, newIDs, poll1IDs)
	assertAscendingTimestamps(t, poll1)

	marker2, ok := poll1["next_cursor"].(string)
	require.True(t, ok)
	require.NotEmpty(t, marker2)
	assert.NotEqual(t, marker, marker2)

	poll2Params := url.Values{
		"start":     {start},
		"end":       {end},
		"after_id":  {marker2},
		"page_size": {"10"},
	}
	resp, err = http.Get(srv.URL + "/v1/events?" + poll2Params.Encode())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var poll2 map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&poll2))
	_ = resp.Body.Close()

	poll2IDs := itemIDs(t, poll2)
	assert.Empty(t, poll2IDs)
	assert.Equal(t, marker2, poll2["next_cursor"])

	allCollected := append(poll1IDs, poll2IDs...)
	assert.Equal(t, len(newIDs), len(allCollected))
	assert.ElementsMatch(t, newIDs, allCollected)
	assert.Equal(t, len(allCollected), len(unique(allCollected)))
}

func itemIDs(t *testing.T, page map[string]any) []string {
	t.Helper()
	items, ok := page["items"].([]any)
	require.True(t, ok)
	var ids []string
	for _, raw := range items {
		item := raw.(map[string]any)
		id, ok := item["id"].(string)
		require.True(t, ok)
		ids = append(ids, id)
	}
	return ids
}

func assertAscendingTimestamps(t *testing.T, page map[string]any) {
	t.Helper()
	items, ok := page["items"].([]any)
	require.True(t, ok)
	var prev time.Time
	for i, raw := range items {
		item := raw.(map[string]any)
		tsStr, ok := item["timestamp"].(string)
		require.True(t, ok)
		ts, err := time.Parse(time.RFC3339Nano, tsStr)
		if err != nil {
			ts, err = time.Parse(time.RFC3339, tsStr)
		}
		require.NoError(t, err)
		if i > 0 {
			assert.False(t, ts.Before(prev), "forward results must be oldest-first")
		}
		prev = ts
	}
}
