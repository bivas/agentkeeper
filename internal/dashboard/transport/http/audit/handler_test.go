package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
	httpaudit "github.com/bivas/agentkeeper/internal/dashboard/transport/http/audit"
)

type fakeAuditBackend struct {
	mu          sync.Mutex
	queryCalls  []string
	exportCalls []string
	queryFn     func(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
	exportFn    func(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
}

func (f *fakeAuditBackend) Query(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error) {
	f.mu.Lock()
	f.queryCalls = append(f.queryCalls, rawQuery)
	f.mu.Unlock()
	if f.queryFn != nil {
		return f.queryFn(ctx, rawQuery)
	}
	return http.StatusOK, jsonHeader(), io.NopCloser(strings.NewReader(`{"items":[],"next_cursor":"","elapsed_ms":0}`)), nil
}

func (f *fakeAuditBackend) Export(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error) {
	f.mu.Lock()
	f.exportCalls = append(f.exportCalls, rawQuery)
	f.mu.Unlock()
	if f.exportFn != nil {
		return f.exportFn(ctx, rawQuery)
	}
	return http.StatusOK, http.Header{}, io.NopCloser(strings.NewReader("")), nil
}

func jsonHeader() http.Header {
	return http.Header{"Content-Type": []string{"application/json"}}
}

func jsonBody(t *testing.T, payload string) io.ReadCloser {
	t.Helper()
	return io.NopCloser(strings.NewReader(payload))
}

func newQueryHandler(t *testing.T, backend dashboardaudit.AuditBackend) (*fakeAuditBackend, http.Handler, *sdkmetric.ManualReader) {
	t.Helper()
	fake, ok := backend.(*fakeAuditBackend)
	if !ok {
		fake = nil
	}
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.NewNop())
	require.NoError(t, err)
	return fake, httpaudit.NewQueryHandler(backend, obs), reader
}

func queryCounter(t *testing.T, reader *sdkmetric.ManualReader, outcome string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "bff_audit_query_total" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.True(t, ok)
			for _, dp := range sum.DataPoints {
				for _, kv := range dp.Attributes.ToSlice() {
					if string(kv.Key) == "outcome" && kv.Value == attribute.StringValue(outcome) {
						return dp.Value
					}
				}
			}
		}
	}
	return 0
}

func TestQueryHandler_ForwardsRawQueryVerbatim(t *testing.T) {
	const rawQuery = "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=secret.read&page_size=50&cursor=abc123"
	backend := &fakeAuditBackend{}
	_, handler, _ := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?"+rawQuery, nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.queryCalls, 1)
	assert.Equal(t, rawQuery, backend.queryCalls[0])
}

func TestQueryHandler_200RelaysBodyUnchanged(t *testing.T) {
	const payload = `{"items":[{"id":"evt-1","action":"secret.read"}],"next_cursor":"token-abc","elapsed_ms":42}`
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	_, handler, reader := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, payload, rr.Body.String())
	assert.Equal(t, int64(1), queryCounter(t, reader, httpaudit.OutcomeOK))
}

func TestQueryHandler_RelaysDownstream400WindowTooLarge(t *testing.T) {
	const payload = `{"error":"window_too_large","message":"time range must not exceed 7 days"}`
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusBadRequest, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	_, handler, reader := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-01-01T00:00:00Z&end=2026-02-01T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Equal(t, payload, rr.Body.String())

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "window_too_large", body["error"])
	assert.Equal(t, int64(1), queryCounter(t, reader, httpaudit.OutcomeClientError))
}

func TestQueryHandler_RelaysDownstream500(t *testing.T) {
	const payload = `{"error":"internal_error","message":"scan failed"}`
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusInternalServerError, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	_, handler, reader := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Equal(t, payload, rr.Body.String())
	assert.Equal(t, int64(1), queryCounter(t, reader, httpaudit.OutcomeUpstreamError))
}

func TestQueryHandler_AuditorUnreachable_502UpstreamUnavailable(t *testing.T) {
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return 0, nil, nil, errors.Join(dashboardaudit.ErrAuditorUnavailable, errors.New("connection refused"))
		},
	}
	_, handler, reader := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadGateway, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "upstream_unavailable", body["error"])
	assert.Equal(t, int64(1), queryCounter(t, reader, httpaudit.OutcomeUpstreamError))
}

func TestQueryHandler_NoMatch_EmptyItems(t *testing.T) {
	const payload = `{"items":[],"next_cursor":"","elapsed_ms":3}`
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	_, handler, _ := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=missing.action", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	items, ok := body["items"].([]any)
	require.True(t, ok)
	assert.Empty(t, items)
	assert.Equal(t, "", body["next_cursor"])
}

func TestQueryHandler_NoEmitterInvoked_OnlyQueryPath(t *testing.T) {
	backend := &fakeAuditBackend{}
	_, handler, _ := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.queryCalls, 1)
	assert.Empty(t, backend.exportCalls, "query handler must not invoke Export (read-only, no audit-of-audit)")
}

func TestQueryHandler_LiveTailAfterID_ForwardedVerbatim_IdlePollRelayed200(t *testing.T) {
	const afterID = "MjAyNi0wNi0yMVQwODowMDowMFp8ZGVmLTQ1Ng"
	rawQuery := "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&after_id=" + afterID
	payload := `{"items":[],"next_cursor":"` + afterID + `","elapsed_ms":1}`

	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	_, handler, _ := newQueryHandler(t, backend)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?"+rawQuery, nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, payload, rr.Body.String())
	require.Len(t, backend.queryCalls, 1)
	assert.Equal(t, rawQuery, backend.queryCalls[0], "after_id must be forwarded verbatim, not parsed or rewritten")

	var body map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	items, ok := body["items"].([]any)
	require.True(t, ok)
	assert.Empty(t, items)
	assert.Equal(t, afterID, body["next_cursor"])
}

// TestQueryHandler_LiveTailRegressionGuard locks US2 live-tail passthrough (FR-002, FR-009).
func TestQueryHandler_LiveTailRegressionGuard(t *testing.T) {
	cases := []struct {
		name       string
		rawQuery   string
		downstream string
	}{
		{
			name:       "simple_after_id",
			rawQuery:   "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&after_id=opaque-token-1",
			downstream: `{"items":[],"next_cursor":"opaque-token-1","elapsed_ms":0}`,
		},
		{
			name:       "url_encoded_after_id",
			rawQuery:   "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&after_id=abc%3D123",
			downstream: `{"items":[],"next_cursor":"abc=123","elapsed_ms":0}`,
		},
		{
			name:       "after_id_with_filters",
			rawQuery:   "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=secret.read&page_size=50&after_id=marker-with-filters",
			downstream: `{"items":[],"next_cursor":"marker-with-filters","elapsed_ms":2}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rawQuery := tc.rawQuery
			downstream := tc.downstream
			backend := &fakeAuditBackend{
				queryFn: func(_ context.Context, captured string) (int, http.Header, io.ReadCloser, error) {
					assert.Equal(t, rawQuery, captured, "AuditBackend.Query must receive inbound r.URL.RawQuery byte-for-byte unchanged")
					return http.StatusOK, jsonHeader(), jsonBody(t, downstream), nil
				},
			}
			_, handler, _ := newQueryHandler(t, backend)

			req := httptest.NewRequest(http.MethodGet, "/api/audit/events?"+rawQuery, nil)
			assert.Equal(t, rawQuery, req.URL.RawQuery, "test setup: inbound raw query must match case input")

			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code, "idle-poll downstream 200 must be relayed as 200, not 204 or error")
			assert.Equal(t, downstream, rr.Body.String(), "idle-poll body must be relayed intact")
			require.Len(t, backend.queryCalls, 1)
			assert.Equal(t, rawQuery, backend.queryCalls[0])
			assert.NotContains(t, backend.queryCalls[0], "cursor=", "after_id must not be renamed to cursor")
		})
	}
}

// errorResponseWriter rejects Write calls to simulate a client disconnect.
type errorResponseWriter struct {
	header     http.Header
	statusCode int
	writeErr   error
}

func (e *errorResponseWriter) Header() http.Header {
	if e.header == nil {
		e.header = make(http.Header)
	}
	return e.header
}

func (e *errorResponseWriter) Write(_ []byte) (int, error) { return 0, e.writeErr }

func (e *errorResponseWriter) WriteHeader(statusCode int) { e.statusCode = statusCode }

func TestQueryHandler_RelayWriteError_LoggedNotPanicked(t *testing.T) {
	const payload = `{"items":[],"next_cursor":"","elapsed_ms":1}`
	backend := &fakeAuditBackend{
		queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, jsonHeader(), jsonBody(t, payload), nil
		},
	}

	core, logs := observer.New(zap.WarnLevel)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.New(core))
	require.NoError(t, err)
	handler := httpaudit.NewQueryHandler(backend, obs)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	w := &errorResponseWriter{writeErr: errors.New("write: broken pipe")}

	require.NotPanics(t, func() { handler.ServeHTTP(w, req) })

	entries := logs.FilterMessage("audit.query.relay_write_error").All()
	require.Len(t, entries, 1)
	assert.Equal(t, zap.WarnLevel, entries[0].Level)
}

func TestQueryHandler_RecordsMetricsPerOutcomePath(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		outcome string
	}{
		{name: "ok", status: http.StatusOK, body: `{"items":[],"next_cursor":"","elapsed_ms":1}`, outcome: httpaudit.OutcomeOK},
		{name: "client_error", status: http.StatusBadRequest, body: `{"error":"invalid_page_size"}`, outcome: httpaudit.OutcomeClientError},
		{name: "upstream_error", status: http.StatusInternalServerError, body: `{"error":"internal_error"}`, outcome: httpaudit.OutcomeUpstreamError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload, outcome := tc.status, tc.body, tc.outcome
			backend := &fakeAuditBackend{
				queryFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
					return status, jsonHeader(), jsonBody(t, payload), nil
				},
			}
			_, handler, reader := newQueryHandler(t, backend)

			req := httptest.NewRequest(http.MethodGet, "/api/audit/events?start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			assert.Equal(t, status, rr.Code)
			assert.Equal(t, int64(1), queryCounter(t, reader, outcome))
		})
	}
}
