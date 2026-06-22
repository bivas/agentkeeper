package http_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
)

type mockQuerier struct {
	queryFunc func(ctx context.Context, q audit.Query) (audit.EventPage, error)
}

func (m *mockQuerier) Query(ctx context.Context, q audit.Query) (audit.EventPage, error) {
	return m.queryFunc(ctx, q)
}

func queryURL(params url.Values) string {
	return "/v1/events?" + params.Encode()
}

func parseRFC3339(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	require.NoError(t, err)
	return ts
}

// T014: HandleQuery unit tests with mock Querier.
func TestHandleQuery_HappyPath_BackwardShape(t *testing.T) {
	start := parseRFC3339(t, "2026-06-14T00:00:00Z")
	end := parseRFC3339(t, "2026-06-21T00:00:00Z")

	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, q audit.Query) (audit.EventPage, error) {
			assert.Equal(t, start, q.Start)
			assert.Equal(t, end, q.End)
			assert.Equal(t, 50, q.PageSize)
			assert.Equal(t, "agent", q.ActorType)
			return audit.EventPage{
				Items: []audit.Event{
					{
						ID:            "evt-1",
						Timestamp:     time.Date(2026, 6, 20, 10, 30, 0, 123000000, time.UTC),
						SchemaVersion: "1.0",
						Action:        "secret.read",
						Actor:         audit.Actor{ID: "agent-001", Type: audit.ActorTypeAgent},
						Target:        audit.Target{ID: "secret-42", Type: audit.TargetTypeSecret},
						Result:        audit.Result{Status: audit.ResultStatusDenied},
						Source:        audit.Source{Service: "secret-broker"},
					},
				},
				NextCursor: "cursor-token",
				ElapsedMS:  12,
			}, nil
		},
	}

	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":         {"2026-06-14T00:00:00Z"},
		"end":           {"2026-06-21T00:00:00Z"},
		"actor_type":    {"agent"},
		"result_status": {"denied"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	items, ok := resp["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 1)
	assert.Equal(t, "cursor-token", resp["next_cursor"])
	assert.Equal(t, float64(12), resp["elapsed_ms"])
}

func TestHandleQuery_MissingRange_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	req := httptest.NewRequest(http.MethodGet, "/v1/events?actor_type=agent", nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "time_range_required", resp["error"])
}

func TestHandleQuery_StartEqualsEnd_Returns200(t *testing.T) {
	ts := "2026-06-21T10:00:00Z"
	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, q audit.Query) (audit.EventPage, error) {
			assert.Equal(t, parseRFC3339(t, ts), q.Start)
			assert.Equal(t, parseRFC3339(t, ts), q.End)
			return audit.EventPage{Items: []audit.Event{}}, nil
		},
	}

	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start": {ts},
		"end":   {ts},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHandleQuery_CustomMaxWindow_Returns400(t *testing.T) {
	customWindow := 72 * time.Hour
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, customWindow, zap.NewNop())
	params := url.Values{
		"start": {"2026-06-01T00:00:00Z"},
		"end":   {"2026-06-05T00:00:00Z"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "window_too_large", resp["error"])
	assert.Contains(t, resp["message"], "3 days")
}

func TestHandleQuery_WindowTooLarge_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start": {"2026-06-01T00:00:00Z"},
		"end":   {"2026-06-15T00:00:00Z"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "window_too_large", resp["error"])
}

func TestHandleQuery_InvalidCursor_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":  {"2026-06-14T00:00:00Z"},
		"end":    {"2026-06-21T00:00:00Z"},
		"cursor": {"not-a-valid-cursor"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "invalid_cursor", resp["error"])
}

func TestHandleQuery_InvalidPageSize_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":     {"2026-06-14T00:00:00Z"},
		"end":       {"2026-06-21T00:00:00Z"},
		"page_size": {"abc"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "invalid_page_size", resp["error"])
}

// T023: forward after_id path, conflicting cursor, malformed after_id.
func TestHandleQuery_ForwardAfterID_Ascending(t *testing.T) {
	ts1 := time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC)
	ts2 := time.Date(2026, 6, 20, 11, 0, 0, 0, time.UTC)
	marker := base64.RawURLEncoding.EncodeToString([]byte("2026-06-20T09:00:00Z|evt-marker"))

	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, q audit.Query) (audit.EventPage, error) {
			assert.True(t, q.Forward())
			assert.Equal(t, marker, q.AfterID)
			assert.Empty(t, q.Cursor)
			return audit.EventPage{
				Items: []audit.Event{
					{ID: "evt-old", Timestamp: ts1, SchemaVersion: "1.0", Action: "a.read",
						Actor:  audit.Actor{ID: "a", Type: audit.ActorTypeAgent},
						Target: audit.Target{ID: "t", Type: audit.TargetTypeSecret},
						Result: audit.Result{Status: audit.ResultStatusSuccess},
						Source: audit.Source{Service: "svc"}},
					{ID: "evt-new", Timestamp: ts2, SchemaVersion: "1.0", Action: "a.read",
						Actor:  audit.Actor{ID: "a", Type: audit.ActorTypeAgent},
						Target: audit.Target{ID: "t", Type: audit.TargetTypeSecret},
						Result: audit.Result{Status: audit.ResultStatusSuccess},
						Source: audit.Source{Service: "svc"}},
				},
				NextCursor: "next-forward-marker",
				ElapsedMS:  5,
			}, nil
		},
	}

	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":    {"2026-06-14T00:00:00Z"},
		"end":      {"2026-06-21T00:00:00Z"},
		"after_id": {marker},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	items, ok := resp["items"].([]any)
	require.True(t, ok)
	require.Len(t, items, 2)
	first := items[0].(map[string]any)
	second := items[1].(map[string]any)
	assert.Equal(t, "evt-old", first["id"])
	assert.Equal(t, "evt-new", second["id"])
	assert.Equal(t, "next-forward-marker", resp["next_cursor"])
}

func TestHandleQuery_ConflictingCursorAndAfterID_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":    {"2026-06-14T00:00:00Z"},
		"end":      {"2026-06-21T00:00:00Z"},
		"cursor":   {"some-cursor"},
		"after_id": {"some-after-id"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "conflicting_cursor", resp["error"])
}

func TestHandleQuery_InvalidAfterID_Returns400(t *testing.T) {
	handler := transporthttp.NewHandler(healthyMock(), &mockQuerier{}, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":    {"2026-06-14T00:00:00Z"},
		"end":      {"2026-06-21T00:00:00Z"},
		"after_id": {"not-a-valid-cursor"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "invalid_cursor", resp["error"])
}

// T028: US3 — all 11 query params map to audit.Query fields.
func TestHandleQuery_AllFilterParamsMapped(t *testing.T) {
	start := parseRFC3339(t, "2026-06-14T00:00:00Z")
	end := parseRFC3339(t, "2026-06-21T00:00:00Z")

	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, q audit.Query) (audit.EventPage, error) {
			assert.Equal(t, start, q.Start)
			assert.Equal(t, end, q.End)
			assert.Equal(t, "agent", q.ActorType)
			assert.Equal(t, "actor-1", q.ActorID)
			assert.Equal(t, "AgentOne", q.ActorName)
			assert.Equal(t, "secret.read", q.Action)
			assert.Equal(t, "secret", q.TargetType)
			assert.Equal(t, "target-1", q.TargetID)
			assert.Equal(t, "SecretOne", q.TargetName)
			assert.Equal(t, "success", q.ResultStatus)
			assert.Equal(t, "corr-abc", q.CorrelationID)
			assert.Equal(t, "secret-broker", q.SourceService)
			return audit.EventPage{Items: []audit.Event{}, ElapsedMS: 1}, nil
		},
	}

	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":          {"2026-06-14T00:00:00Z"},
		"end":            {"2026-06-21T00:00:00Z"},
		"actor_type":     {"agent"},
		"actor_id":       {"actor-1"},
		"actor_name":     {"AgentOne"},
		"action":         {"secret.read"},
		"target_type":    {"secret"},
		"target_id":      {"target-1"},
		"target_name":    {"SecretOne"},
		"result_status":  {"success"},
		"correlation_id": {"corr-abc"},
		"source_service": {"secret-broker"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHandleQuery_OverMaxPageSize_Clamped(t *testing.T) {
	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, q audit.Query) (audit.EventPage, error) {
			assert.Equal(t, audit.MaxPageSize, q.PageSize)
			return audit.EventPage{ElapsedMS: 1}, nil
		},
	}
	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start":     {"2026-06-14T00:00:00Z"},
		"end":       {"2026-06-21T00:00:00Z"},
		"page_size": {"600"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHandleQuery_ContextCanceled_Returns499(t *testing.T) {
	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, _ audit.Query) (audit.EventPage, error) {
			return audit.EventPage{}, context.Canceled
		},
	}
	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start": {"2026-06-14T00:00:00Z"},
		"end":   {"2026-06-21T00:00:00Z"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, 499, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "request_canceled", resp["error"])
}

func TestHandleQuery_ContextDeadlineExceeded_Returns504(t *testing.T) {
	mockQ := &mockQuerier{
		queryFunc: func(_ context.Context, _ audit.Query) (audit.EventPage, error) {
			return audit.EventPage{}, context.DeadlineExceeded
		},
	}
	handler := transporthttp.NewHandler(healthyMock(), mockQ, audit.MaxQueryWindow, zap.NewNop())
	params := url.Values{
		"start": {"2026-06-14T00:00:00Z"},
		"end":   {"2026-06-21T00:00:00Z"},
	}
	req := httptest.NewRequest(http.MethodGet, queryURL(params), nil)
	rec := httptest.NewRecorder()

	handler.HandleQuery(rec, req)

	assert.Equal(t, http.StatusGatewayTimeout, rec.Code)
	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, "request_timeout", resp["error"])
}
