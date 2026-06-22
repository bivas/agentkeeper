package http_test

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/auditor/query"
	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type exportEvent struct {
	ev  audit.Event
	raw []byte
}

type mockExportReader struct {
	events         []exportEvent
	capturedFilter query.Filter
	readFunc       func(ctx context.Context, filter query.Filter, yield query.YieldFunc) error
	probeErr       error
}

func (m *mockExportReader) Probe(_ context.Context) error {
	return m.probeErr
}

func (m *mockExportReader) Read(ctx context.Context, f query.Filter, yield query.YieldFunc) error {
	m.capturedFilter = f
	if m.readFunc != nil {
		return m.readFunc(ctx, f, yield)
	}
	for _, e := range m.events {
		if err := yield(e.ev, e.raw); err != nil {
			return err
		}
	}
	return nil
}

const (
	exportStart = "2026-06-21T10:00:00Z"
	exportEnd   = "2026-06-21T12:00:00Z"
)

func sampleExportEvent(t *testing.T) (audit.Event, []byte) {
	t.Helper()
	raw := []byte(`{"id":"550e8400-e29b-41d4-a716-446655440000","timestamp":"2026-06-21T10:30:00Z","schemaVersion":"1.0","action":"secret.read","actor":{"id":"agent-001","type":"agent"},"target":{"id":"secret-42","type":"secret"},"result":{"status":"success"},"source":{"service":"secret-broker"}}`)
	var ev audit.Event
	require.NoError(t, json.Unmarshal(raw, &ev))
	return ev, raw
}

func exportRequestURL(base string, params url.Values) string {
	u, _ := url.Parse(base + "/v1/events/export")
	u.RawQuery = params.Encode()
	return u.String()
}

func baseExportParams() url.Values {
	return url.Values{
		"format": {"jsonl"},
		"start":  {exportStart},
		"end":    {exportEnd},
	}
}

func newExportHandler(reader query.Reader, maxWindow time.Duration) *transporthttp.ExportHandler {
	return transporthttp.NewExportHandler(reader, maxWindow, zap.NewNop())
}

func assertPreStreamJSONError(t *testing.T, rec *httptest.ResponseRecorder, wantCode int, wantError string) {
	t.Helper()
	assert.Equal(t, wantCode, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Empty(t, rec.Header().Get("Content-Disposition"))
	assert.NotContains(t, rec.Header().Get("Content-Type"), "ndjson")

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	assert.Equal(t, wantError, resp["error"])
}

func TestHandleExport_JSONL_Returns200WithAttachmentHeaders(t *testing.T) {
	ev, raw := sampleExportEvent(t)
	reader := &mockExportReader{events: []exportEvent{{ev: ev, raw: raw}}}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.jsonl"`, rec.Header().Get("Content-Disposition"))
	assert.Equal(t, string(raw)+"\n", rec.Body.String())
}

func TestHandleExport_JSONL_EmptyResult_Returns200WithEmptyBody(t *testing.T) {
	reader := &mockExportReader{events: nil}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.jsonl"`, rec.Header().Get("Content-Disposition"))
	assert.Empty(t, rec.Body.String())
}

func TestHandleExport_FilterParamsPassedToReader(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := baseExportParams()
	params.Set("action", "secret.read")
	params.Set("actor_id", "agent-001")
	params.Set("actor_type", "agent")
	params.Set("actor_name", "AgentOne")
	params.Set("target_id", "secret-42")
	params.Set("target_type", "secret")
	params.Set("target_name", "SecretOne")
	params.Set("result_status", "success")
	params.Set("source_service", "secret-broker")
	params.Set("correlation_id", "req-789")

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	start, err := time.Parse(time.RFC3339, exportStart)
	require.NoError(t, err)
	end, err := time.Parse(time.RFC3339, exportEnd)
	require.NoError(t, err)

	assert.Equal(t, start, reader.capturedFilter.Start)
	assert.Equal(t, end, reader.capturedFilter.End)
	assert.Equal(t, "secret.read", reader.capturedFilter.Action)
	assert.Equal(t, "agent-001", reader.capturedFilter.ActorID)
	assert.Equal(t, "agent", reader.capturedFilter.ActorType)
	assert.Equal(t, "AgentOne", reader.capturedFilter.ActorName)
	assert.Equal(t, "secret-42", reader.capturedFilter.TargetID)
	assert.Equal(t, "secret", reader.capturedFilter.TargetType)
	assert.Equal(t, "SecretOne", reader.capturedFilter.TargetName)
	assert.Equal(t, "success", reader.capturedFilter.ResultStatus)
	assert.Equal(t, "secret-broker", reader.capturedFilter.SourceService)
	assert.Equal(t, "req-789", reader.capturedFilter.CorrelationID)
}

func TestHandleExport_UnsupportedFormat_Returns400PreStream(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	cases := []struct {
		name   string
		params url.Values
	}{
		{
			name: "missing format",
			params: url.Values{
				"start": {exportStart},
				"end":   {exportEnd},
			},
		},
		{
			name: "invalid format",
			params: url.Values{
				"format": {"xml"},
				"start":  {exportStart},
				"end":    {exportEnd},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, exportRequestURL("", tc.params), nil)
			rec := httptest.NewRecorder()
			handler.HandleExport(rec, req)
			assertPreStreamJSONError(t, rec, http.StatusBadRequest, "unsupported_format")
			assert.Empty(t, reader.capturedFilter.Start)
		})
	}
}

func TestHandleExport_MissingRange_Returns400PreStream(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{"format": {"jsonl"}, "start": {exportStart}}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assertPreStreamJSONError(t, rec, http.StatusBadRequest, "missing_range")
}

func TestHandleExport_InvalidTimestamp_Returns400PreStream(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {"not-a-date"},
		"end":    {exportEnd},
	}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assertPreStreamJSONError(t, rec, http.StatusBadRequest, "invalid_timestamp")
}

func TestHandleExport_StartEqualsEnd_Returns200(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {exportStart},
		"end":    {exportStart},
	}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	start, err := time.Parse(time.RFC3339, exportStart)
	require.NoError(t, err)
	assert.Equal(t, start, reader.capturedFilter.Start)
	assert.Equal(t, start, reader.capturedFilter.End)
}

func TestHandleExport_InvalidRange_Returns400PreStream(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {exportEnd},
		"end":    {exportStart},
	}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assertPreStreamJSONError(t, rec, http.StatusBadRequest, "invalid_range")
}

func TestHandleExport_WindowTooLarge_Returns400PreStream(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {"2026-06-01T00:00:00Z"},
		"end":    {"2026-06-15T00:00:01Z"},
	}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assertPreStreamJSONError(t, rec, http.StatusBadRequest, "window_too_large")
}

func TestHandleExport_PreStreamErrorDoesNotWriteStreamBody(t *testing.T) {
	reader := &mockExportReader{}
	handler := newExportHandler(reader, 168*time.Hour)

	params := url.Values{"format": {"jsonl"}, "start": {exportStart}}
	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)

	sw := &preStreamTracker{ResponseWriter: httptest.NewRecorder()}
	handler.HandleExport(sw, req)

	assert.False(t, sw.bodyWrittenBeforeHeader, "stream body must not be written before status on validation error")
	assert.Equal(t, http.StatusBadRequest, sw.status)
}

type preStreamTracker struct {
	http.ResponseWriter
	status                  int
	bodyWrittenBeforeHeader bool
	headerWritten           bool
}

func (p *preStreamTracker) WriteHeader(code int) {
	if !p.headerWritten {
		p.status = code
		p.headerWritten = true
	}
	p.ResponseWriter.WriteHeader(code)
}

func (p *preStreamTracker) Write(b []byte) (int, error) {
	if !p.headerWritten {
		p.bodyWrittenBeforeHeader = true
	}
	return p.ResponseWriter.Write(b)
}

func TestHandleExport_CSV_Returns200WithCSVContentTypeAndHeaderRow(t *testing.T) {
	ev, _ := sampleExportEvent(t)
	reader := &mockExportReader{events: []exportEvent{{ev: ev, raw: nil}}}
	handler := newExportHandler(reader, 168*time.Hour)

	params := baseExportParams()
	params.Set("format", "csv")

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/csv; charset=utf-8", rec.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="audit-export.csv"`, rec.Header().Get("Content-Disposition"))

	records, err := csv.NewReader(rec.Body).ReadAll()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(records), 1)
	assert.Equal(t, []string{
		"id", "timestamp", "schemaVersion", "action",
		"actor.id", "actor.type", "actor.name", "actor.roles",
		"target.id", "target.type", "target.name",
		"result.status", "result.reason",
		"source.service", "source.instance",
		"correlationId", "metadata",
	}, records[0])
}

func TestHandleExport_CSV_EmptyResult_Returns200HeaderOnly(t *testing.T) {
	reader := &mockExportReader{events: nil}
	handler := newExportHandler(reader, 168*time.Hour)

	params := baseExportParams()
	params.Set("format", "csv")

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/csv; charset=utf-8", rec.Header().Get("Content-Type"))

	records, err := csv.NewReader(rec.Body).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 1, "empty CSV export must contain header row only")
}

func TestHandleExport_JSONL_ContentTypeIsNDJSON(t *testing.T) {
	reader := &mockExportReader{events: nil}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
}

// mockFlusherWriter records write and Flush calls in order to verify incremental streaming.
type mockFlusherWriter struct {
	inner *httptest.ResponseRecorder
	ops   []string
}

func newMockFlusherWriter() *mockFlusherWriter {
	return &mockFlusherWriter{inner: httptest.NewRecorder()}
}

func (m *mockFlusherWriter) Header() http.Header {
	return m.inner.Header()
}

func (m *mockFlusherWriter) WriteHeader(code int) {
	m.inner.WriteHeader(code)
}

func (m *mockFlusherWriter) Write(b []byte) (int, error) {
	n, err := m.inner.Write(b)
	if n > 0 {
		m.ops = append(m.ops, fmt.Sprintf("write:%d", n))
	}
	return n, err
}

func (m *mockFlusherWriter) Flush() {
	m.ops = append(m.ops, "flush")
}

func assertFlushesInterleavedWithWrites(t *testing.T, ops []string, minWrites int) {
	t.Helper()
	writeCount := 0
	flushCount := 0
	firstFlushIdx := -1
	lastWriteIdx := -1
	for i, op := range ops {
		if strings.HasPrefix(op, "write:") {
			writeCount++
			lastWriteIdx = i
		}
		if op == "flush" {
			flushCount++
			if firstFlushIdx < 0 {
				firstFlushIdx = i
			}
		}
	}
	require.GreaterOrEqual(t, writeCount, minWrites, "expected at least %d writes", minWrites)
	require.GreaterOrEqual(t, flushCount, 1, "expected at least one flush")
	if writeCount > 1 {
		require.Less(t, firstFlushIdx, lastWriteIdx,
			"flushes must be interleaved with writes, not deferred until end: %v", ops)
	}
}

func TestHandleExport_JSONL_FlushesIncrementallyPerEvent(t *testing.T) {
	ev1, raw1 := sampleExportEvent(t)
	ev2, raw2 := sampleExportEvent(t)
	ev2.ID = "660e8400-e29b-41d4-a716-446655440001"
	raw2 = []byte(strings.Replace(string(raw2), ev1.ID, ev2.ID, 1))
	ev3, raw3 := sampleExportEvent(t)
	ev3.ID = "770e8400-e29b-41d4-a716-446655440002"
	raw3 = []byte(strings.Replace(string(raw3), ev1.ID, ev3.ID, 1))

	reader := &mockExportReader{
		events: []exportEvent{
			{ev: ev1, raw: raw1},
			{ev: ev2, raw: raw2},
			{ev: ev3, raw: raw3},
		},
	}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	w := newMockFlusherWriter()
	handler.HandleExport(w, req)

	assert.Equal(t, http.StatusOK, w.inner.Code)
	assertFlushesInterleavedWithWrites(t, w.ops, 3)
}

func TestHandleExport_StoreUnreadable_Returns503PreStream(t *testing.T) {
	reader := &mockExportReader{probeErr: errors.New("output dir inaccessible")}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	assertPreStreamJSONError(t, rec, http.StatusServiceUnavailable, "service_unavailable")
}

func TestHandleExport_CSV_FlushesIncrementallyPerRow(t *testing.T) {
	ev1, _ := sampleExportEvent(t)
	ev2, _ := sampleExportEvent(t)
	ev2.ID = "660e8400-e29b-41d4-a716-446655440001"

	reader := &mockExportReader{
		events: []exportEvent{
			{ev: ev1, raw: nil},
			{ev: ev2, raw: nil},
		},
	}
	handler := newExportHandler(reader, 168*time.Hour)

	params := baseExportParams()
	params.Set("format", "csv")

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", params), nil)
	w := newMockFlusherWriter()
	handler.HandleExport(w, req)

	assert.Equal(t, http.StatusOK, w.inner.Code)
	assertFlushesInterleavedWithWrites(t, w.ops, 2)
}

func TestHandleExport_MultipleEvents_BodyContainsAllLines(t *testing.T) {
	ev1, raw1 := sampleExportEvent(t)
	ev2, raw2 := sampleExportEvent(t)
	ev2.ID = "660e8400-e29b-41d4-a716-446655440001"
	raw2 = []byte(strings.Replace(string(raw2), ev1.ID, ev2.ID, 1))

	reader := &mockExportReader{
		events: []exportEvent{
			{ev: ev1, raw: raw1},
			{ev: ev2, raw: raw2},
		},
	}
	handler := newExportHandler(reader, 168*time.Hour)

	req := httptest.NewRequest(http.MethodGet, exportRequestURL("", baseExportParams()), nil)
	rec := httptest.NewRecorder()
	handler.HandleExport(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body, err := io.ReadAll(rec.Body)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(string(body), "\n"), "\n")
	require.Len(t, lines, 2)
	assert.JSONEq(t, string(raw1), lines[0])
	assert.JSONEq(t, string(raw2), lines[1])
}
