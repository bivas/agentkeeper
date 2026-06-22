//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func queryEvents(t *testing.T, srv *httptest.Server, params url.Values) map[string]any {
	t.Helper()
	resp, err := http.Get(srv.URL + "/v1/events?" + params.Encode())
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var page map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&page))
	return page
}

// T029: ingest events across every filter dimension; assert filter combos + correlation grouping.
func TestUS3_EventsQuery_AllFilters(t *testing.T) {
	_ = dockerAvailable(t)

	srv := startQueryTestServer(t)
	start := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	end := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)

	type eventSpec struct {
		idKey string
		body  map[string]any
	}

	specs := []eventSpec{
		{
			idKey: "alpha",
			body: map[string]any{
				"schemaVersion": "1.0",
				"action":        "secret.read",
				"actor":         map[string]any{"id": "actor-1", "type": "agent", "name": "AgentOne"},
				"target":        map[string]any{"id": "target-1", "type": "secret", "name": "VaultOne"},
				"result":        map[string]any{"status": "success"},
				"source":        map[string]any{"service": "broker-a", "instance": "pod-1"},
				"correlationId": "corr-group-a",
			},
		},
		{
			idKey: "beta",
			body: map[string]any{
				"schemaVersion": "1.0",
				"action":        "session.create",
				"actor":         map[string]any{"id": "actor-2", "type": "client", "name": "ClientTwo"},
				"target":        map[string]any{"id": "target-2", "type": "client", "name": "ClientTwo"},
				"result":        map[string]any{"status": "denied"},
				"source":        map[string]any{"service": "broker-b", "instance": "pod-2"},
				"correlationId": "corr-group-a",
			},
		},
		{
			idKey: "gamma",
			body: map[string]any{
				"schemaVersion": "1.0",
				"action":        "secret.write",
				"actor":         map[string]any{"id": "actor-3", "type": "agent", "name": "AgentThree"},
				"target":        map[string]any{"id": "target-3", "type": "secret", "name": "VaultThree"},
				"result":        map[string]any{"status": "success"},
				"source":        map[string]any{"service": "broker-a", "instance": "pod-3"},
				"correlationId": "corr-group-b",
			},
		},
	}

	ids := make(map[string]string, len(specs))
	for _, spec := range specs {
		ids[spec.idKey] = postEvent(t, srv, spec.body)
	}

	baseParams := url.Values{
		"start": {start},
		"end":   {end},
	}

	filterCases := []struct {
		name   string
		params url.Values
		want   []string
	}{
		{
			name: "actor_type",
			params: url.Values{
				"actor_type": {"agent"},
			},
			want: []string{ids["alpha"], ids["gamma"]},
		},
		{
			name: "actor_id",
			params: url.Values{
				"actor_id": {"actor-2"},
			},
			want: []string{ids["beta"]},
		},
		{
			name: "actor_name",
			params: url.Values{
				"actor_name": {"AgentThree"},
			},
			want: []string{ids["gamma"]},
		},
		{
			name: "action",
			params: url.Values{
				"action": {"session.create"},
			},
			want: []string{ids["beta"]},
		},
		{
			name: "target_type",
			params: url.Values{
				"target_type": {"client"},
			},
			want: []string{ids["beta"]},
		},
		{
			name: "target_id",
			params: url.Values{
				"target_id": {"target-3"},
			},
			want: []string{ids["gamma"]},
		},
		{
			name: "target_name",
			params: url.Values{
				"target_name": {"VaultOne"},
			},
			want: []string{ids["alpha"]},
		},
		{
			name: "result_status",
			params: url.Values{
				"result_status": {"denied"},
			},
			want: []string{ids["beta"]},
		},
		{
			name: "source_service",
			params: url.Values{
				"source_service": {"broker-b"},
			},
			want: []string{ids["beta"]},
		},
		{
			name: "multi_filter_AND",
			params: url.Values{
				"actor_type":     {"agent"},
				"action":         {"secret.read"},
				"result_status":  {"success"},
				"source_service": {"broker-a"},
			},
			want: []string{ids["alpha"]},
		},
	}

	for _, tc := range filterCases {
		t.Run(tc.name, func(t *testing.T) {
			params := cloneValues(baseParams)
			for k, v := range tc.params {
				params[k] = v
			}
			page := queryEvents(t, srv, params)
			assert.ElementsMatch(t, tc.want, itemIDs(t, page))
		})
	}

	t.Run("correlation_id_grouping", func(t *testing.T) {
		params := cloneValues(baseParams)
		params.Set("correlation_id", "corr-group-a")
		page := queryEvents(t, srv, params)
		assert.ElementsMatch(t, []string{ids["alpha"], ids["beta"]}, itemIDs(t, page))
	})

	t.Run("correlation_id_excludes_other_groups", func(t *testing.T) {
		params := cloneValues(baseParams)
		params.Set("correlation_id", "corr-group-b")
		page := queryEvents(t, srv, params)
		assert.Equal(t, []string{ids["gamma"]}, itemIDs(t, page))
	})
}

func cloneValues(in url.Values) url.Values {
	out := make(url.Values, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}
