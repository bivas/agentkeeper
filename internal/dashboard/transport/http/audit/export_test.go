package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
	httpaudit "github.com/bivas/agentkeeper/internal/dashboard/transport/http/audit"
)

func newExportHandler(t *testing.T, backend dashboardaudit.Backend, _ *zap.Logger) (http.Handler, *sdkmetric.ManualReader, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	obs, err := httpaudit.NewObservability(mp.Meter("test"), zap.New(core))
	require.NoError(t, err)
	return httpaudit.NewExportHandler(backend, obs), reader, logs
}

func exportCounter(t *testing.T, reader *sdkmetric.ManualReader, outcome string) int64 {
	t.Helper()
	return counterValue(t, reader, "bff_audit_export_total", outcome)
}

func exportHeaders(contentType, disposition string) http.Header {
	h := make(http.Header)
	if contentType != "" {
		h.Set("Content-Type", contentType)
	}
	if disposition != "" {
		h.Set("Content-Disposition", disposition)
	}
	return h
}

type midStreamErrReader struct {
	prefix []byte
	sent   bool
}

func (r *midStreamErrReader) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		n := copy(p, r.prefix)
		return n, nil
	}
	return 0, errors.New("downstream read failed")
}

func (r *midStreamErrReader) Close() error { return nil }

func TestExportHandler_ForwardsRawQueryVerbatim(t *testing.T) {
	const rawQuery = "format=csv&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=secret.read"
	backend := &fakeBackend{}
	handler, _, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?"+rawQuery, nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.exportCalls, 1)
	assert.Equal(t, rawQuery, backend.exportCalls[0])
}

func TestExportHandler_200StreamsBodyPreservesHeadersOmitsContentLength(t *testing.T) {
	const body = "id,action\n1,secret.read\n"
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			hdr := exportHeaders("text/csv; charset=utf-8", `attachment; filename="audit-export.csv"`)
			hdr.Set("Content-Length", "999")
			return http.StatusOK, hdr, io.NopCloser(strings.NewReader(body)), nil
		},
	}
	handler, reader, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=csv&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "text/csv; charset=utf-8", rr.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.csv"`, rr.Header().Get("Content-Disposition"))
	assert.Empty(t, rr.Header().Get("Content-Length"), "BFF must omit Content-Length for chunked streaming")
	assert.Equal(t, body, rr.Body.String())
	assert.Equal(t, int64(1), exportCounter(t, reader, httpaudit.OutcomeOK))
}

func TestExportHandler_RelaysPreStream400UnsupportedFormat(t *testing.T) {
	const payload = `{"error":"unsupported_format","message":"format must be csv or jsonl"}`
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusBadRequest, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	handler, reader, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=xml&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Equal(t, payload, rr.Body.String())
	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "unsupported_format", body["error"])
	assert.Equal(t, int64(1), exportCounter(t, reader, httpaudit.OutcomeClientError))
}

func TestExportHandler_RelaysPreStream400WindowTooLarge(t *testing.T) {
	const payload = `{"error":"window_too_large","message":"time range must not exceed 7 days"}`
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusBadRequest, jsonHeader(), jsonBody(t, payload), nil
		},
	}
	handler, reader, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-01-01T00:00:00Z&end=2026-02-01T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	assert.Equal(t, payload, rr.Body.String())
	assert.Equal(t, int64(1), exportCounter(t, reader, httpaudit.OutcomeClientError))
}

func TestExportHandler_AuditorUnreachable_502UpstreamUnavailable(t *testing.T) {
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return 0, nil, nil, errors.Join(dashboardaudit.ErrAuditorUnavailable, errors.New("connection refused"))
		},
	}
	handler, reader, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=csv&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadGateway, rr.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "upstream_unavailable", body["error"])
	assert.Equal(t, int64(1), exportCounter(t, reader, httpaudit.OutcomeUpstreamError))
}

// TestExportHandler_SmallBody_NoContentLength guards against the regression where a
// single-event (~400 byte) export response caused Go's net/http server to emit a
// Content-Length header instead of using chunked transfer encoding. It uses a real
// httptest.Server + http.Client so that the actual HTTP framing is observable.
func TestExportHandler_SmallBody_NoContentLength(t *testing.T) {
	const body = `{"id":"1","action":"secret.read","actor_id":"u1","actor_type":"user","actor_name":"alice","target_id":"t1","target_type":"secret","target_name":"s","result_status":"ok","source_service":"broker"}` + "\n"
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			hdr := exportHeaders("application/x-ndjson", `attachment; filename="audit-export.jsonl"`)
			return http.StatusOK, hdr, io.NopCloser(strings.NewReader(body)), nil
		},
	}
	handler, _, _ := newExportHandler(t, backend, nil)

	srv := httptest.NewServer(handler)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z")
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })

	assert.Empty(t, resp.Header.Get("Content-Length"), "small export body must not include Content-Length header (chunked streaming required)")
	gotBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, body, string(gotBody))
}

func TestExportHandler_EmptyResult_HeaderOnlyCSV(t *testing.T) {
	const body = "id,timestamp,action,actor_id,actor_type,actor_name,target_id,target_type,target_name,result_status,source_service,source_instance,correlation_id\n"
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, exportHeaders("text/csv; charset=utf-8", `attachment; filename="audit-export.csv"`), io.NopCloser(strings.NewReader(body)), nil
		},
	}
	handler, _, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=csv&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=missing", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, body, rr.Body.String())
}

func TestExportHandler_EmptyResult_EmptyJSONL(t *testing.T) {
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, exportHeaders("application/x-ndjson", `attachment; filename="audit-export.jsonl"`), io.NopCloser(strings.NewReader("")), nil
		},
	}
	handler, _, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&action=missing", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, rr.Body.String())
}

func TestExportHandler_MidStreamCopyError_PanicsErrAbortHandler(t *testing.T) {
	backend := &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			return http.StatusOK, exportHeaders("application/x-ndjson", `attachment; filename="audit-export.jsonl"`), io.NopCloser(&midStreamErrReader{prefix: []byte(`{"id":"1"}`)}), nil
		},
	}
	handler, reader, logs := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()

	var panicked any
	func() {
		defer func() { panicked = recover() }()
		handler.ServeHTTP(rr, req)
	}()

	require.Equal(t, http.ErrAbortHandler, panicked)
	assert.Equal(t, int64(1), exportCounter(t, reader, httpaudit.OutcomeError))

	entries := logs.FilterMessage("audit.export.proxy_read_error").All()
	require.Len(t, entries, 1)
	assert.Equal(t, zap.ErrorLevel, entries[0].Level)
}

func TestExportHandler_NoEmitterInvoked_OnlyExportPath(t *testing.T) {
	backend := &fakeBackend{}
	handler, _, _ := newExportHandler(t, backend, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, backend.exportCalls, 1)
	assert.Empty(t, backend.queryCalls, "export handler must not invoke Query (read-only, no audit-of-audit)")
}

// discardResponseWriter drains streamed export bodies without retaining them,
// mirroring a client download while keeping allocations attributable to the relay path.
type discardResponseWriter struct {
	header http.Header
	status int
}

func (d *discardResponseWriter) Header() http.Header {
	if d.header == nil {
		d.header = make(http.Header)
	}
	return d.header
}

func (d *discardResponseWriter) Write(p []byte) (int, error) { return len(p), nil }

func (d *discardResponseWriter) WriteHeader(statusCode int) { d.status = statusCode }

func (d *discardResponseWriter) Flush() {}

func exportBodyBackend(body string) *fakeBackend {
	return &fakeBackend{
		exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
			hdr := exportHeaders("application/x-ndjson", `attachment; filename="audit-export.jsonl"`)
			return http.StatusOK, hdr, io.NopCloser(strings.NewReader(body)), nil
		},
	}
}

// TestExportHandler_StreamAllocationBound verifies the streaming relay uses a fixed working set
// and does not allocate proportionally to the downstream body size (SC-003 / FR-005).
func TestExportHandler_StreamAllocationBound(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode")
	}

	const maxAllocsPerRequest = 80.0

	allocsPerRequest := func(bodyBytes int) float64 {
		body := strings.Repeat("x", bodyBytes)
		handler, _, _ := newExportHandler(t, exportBodyBackend(body), nil)
		req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)

		return testing.AllocsPerRun(3, func() {
			w := &discardResponseWriter{}
			handler.ServeHTTP(w, req)
		})
	}

	small := allocsPerRequest(256 * 1024)
	large := allocsPerRequest(8 * 1024 * 1024)

	assert.LessOrEqual(t, small, maxAllocsPerRequest, "256KiB body: allocs/request must stay bounded")
	assert.LessOrEqual(t, large, maxAllocsPerRequest, "8MiB body: allocs/request must stay bounded")
	assert.InDelta(t, small, large, 15.0, "allocs/request must not scale with body size")
}

func BenchmarkExportHandler_StreamCopy(b *testing.B) {
	sizes := []int{256 * 1024, 8 * 1024 * 1024}
	for _, size := range sizes {
		b.Run(fmt.Sprintf("bodyBytes=%d", size), func(b *testing.B) {
			body := strings.Repeat("y", size)
			backend := exportBodyBackend(body)
			reader := sdkmetric.NewManualReader()
			mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			obs, err := httpaudit.NewObservability(mp.Meter("bench"), zap.NewNop())
			if err != nil {
				b.Fatal(err)
			}
			handler := httpaudit.NewExportHandler(backend, obs)
			req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				w := &discardResponseWriter{}
				handler.ServeHTTP(w, req)
			}
		})
	}
}

func TestExportHandler_RecordsMetricsPerOutcomePath(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		outcome string
	}{
		{name: "ok", status: http.StatusOK, body: "data", outcome: httpaudit.OutcomeOK},
		{name: "client_error", status: http.StatusBadRequest, body: `{"error":"unsupported_format"}`, outcome: httpaudit.OutcomeClientError},
		{name: "upstream_error", status: http.StatusInternalServerError, body: `{"error":"internal_error"}`, outcome: httpaudit.OutcomeUpstreamError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, payload, outcome := tc.status, tc.body, tc.outcome
			backend := &fakeBackend{
				exportFn: func(_ context.Context, _ string) (int, http.Header, io.ReadCloser, error) {
					if status == http.StatusOK {
						return status, exportHeaders("application/x-ndjson", `attachment; filename="audit-export.jsonl"`), io.NopCloser(strings.NewReader(payload)), nil
					}
					return status, jsonHeader(), jsonBody(t, payload), nil
				},
			}
			handler, reader, _ := newExportHandler(t, backend, nil)

			req := httptest.NewRequest(http.MethodGet, "/api/audit/events/export?format=jsonl&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z", nil)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			assert.Equal(t, status, rr.Code)
			assert.Equal(t, int64(1), exportCounter(t, reader, outcome))
		})
	}
}
