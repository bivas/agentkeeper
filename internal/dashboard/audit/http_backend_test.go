package audit_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceNoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/bivas/agentkeeper/internal/dashboard/audit"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func newTestBackend(t *testing.T, baseURL string, queryTimeout time.Duration) audit.AuditBackend {
	t.Helper()
	return audit.NewHTTPAuditBackend(
		baseURL,
		queryTimeout,
		identity.DownstreamHeaders{
			NameHeader:  httpmw.DefaultOperatorNameHeader,
			EmailHeader: httpmw.DefaultOperatorEmailHeader,
		},
	)
}

func TestHTTPAuditBackend_Query_BuildsExpectedURL(t *testing.T) {
	const rawQuery = "start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z&page_size=50"
	var gotMethod, gotPath, gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"items":[],"next_cursor":"","elapsed_ms":1}`)
	}))
	defer srv.Close()

	status, hdr, body, err := newTestBackend(t, srv.URL, 5*time.Second).Query(context.Background(), rawQuery)
	require.NoError(t, err)
	defer func() { _ = body.Close() }()

	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, "/v1/events", gotPath)
	assert.Equal(t, rawQuery, gotRawQuery)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "application/json", hdr.Get("Content-Type"))
}

func TestHTTPAuditBackend_Export_BuildsExpectedURL(t *testing.T) {
	const rawQuery = "format=csv&start=2026-06-01T00:00:00Z&end=2026-06-02T00:00:00Z"
	var gotMethod, gotPath, gotRawQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotRawQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		_, _ = io.WriteString(w, "id,timestamp\n")
	}))
	defer srv.Close()

	status, hdr, body, err := newTestBackend(t, srv.URL, 5*time.Second).Export(context.Background(), rawQuery)
	require.NoError(t, err)
	defer func() { _ = body.Close() }()

	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, "/v1/events/export", gotPath)
	assert.Equal(t, rawQuery, gotRawQuery)
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "text/csv; charset=utf-8", hdr.Get("Content-Type"))
}

func TestHTTPAuditBackend_ForwardsRawQueryVerbatim(t *testing.T) {
	const rawQuery = "after_id=abc%3D123&page_size=10"
	var captured string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.URL.RawQuery
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()

	_, _, body, err := newTestBackend(t, srv.URL, 5*time.Second).Query(context.Background(), rawQuery)
	require.NoError(t, err)
	defer func() { _ = body.Close() }()
	assert.Equal(t, rawQuery, captured)
}

func TestHTTPAuditBackend_ThreadsOperatorIdentityHeaders(t *testing.T) {
	var captured http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Clone()
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})

	_, _, body, err := newTestBackend(t, srv.URL, 5*time.Second).Query(ctx, "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.NoError(t, err)
	defer func() { _ = body.Close() }()

	assert.Equal(t, "Alice Operator", captured.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "alice@example.com", captured.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestHTTPAuditBackend_ThreadsW3CTraceContext(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(traceNoop.NewTracerProvider())
	})

	var gotTraceparent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotTraceparent = r.Header.Get("traceparent")
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()

	ctx, span := tp.Tracer("test").Start(context.Background(), "parent")
	defer span.End()

	_, _, body, err := newTestBackend(t, srv.URL, 5*time.Second).Query(ctx, "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.NoError(t, err)
	defer func() { _ = body.Close() }()
	assert.NotEmpty(t, gotTraceparent)
}

func TestHTTPAuditBackend_ReturnsStreamingBodyWithoutBuffering(t *testing.T) {
	const payload = `{"items":[{"id":"evt-1"}],"next_cursor":"","elapsed_ms":2}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()

	_, _, body, err := newTestBackend(t, srv.URL, 5*time.Second).Query(context.Background(), "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.NoError(t, err)
	defer func() { _ = body.Close() }()

	got, readErr := io.ReadAll(body)
	require.NoError(t, readErr)
	assert.Equal(t, payload, string(got))
}

func TestHTTPAuditBackend_ConnectionRefused_ReturnsTransportError(t *testing.T) {
	backend := newTestBackend(t, "http://127.0.0.1:1", time.Second)

	_, _, body, err := backend.Query(context.Background(), "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.Error(t, err)
	assert.ErrorIs(t, err, audit.ErrAuditorUnavailable)
	assert.Nil(t, body)

	_, _, body, err = backend.Export(context.Background(), "format=csv&start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.Error(t, err)
	assert.ErrorIs(t, err, audit.ErrAuditorUnavailable)
	assert.Nil(t, body)
}

func TestHTTPAuditBackend_QueryTimeout_ReturnsTransportError(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-block
	}))
	defer srv.Close()
	defer close(block)

	_, _, body, err := newTestBackend(t, srv.URL, 50*time.Millisecond).Query(context.Background(), "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.Error(t, err)
	assert.ErrorIs(t, err, audit.ErrAuditorUnavailable)
	assert.Nil(t, body)
}

func TestHTTPAuditBackend_OnlyReadPathsCalled(t *testing.T) {
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+r.URL.Path)
		mu.Unlock()
		_, _ = io.WriteString(w, `{}`)
	}))
	defer srv.Close()

	backend := newTestBackend(t, srv.URL, 5*time.Second)

	_, _, body, err := backend.Query(context.Background(), "start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.NoError(t, err)
	_ = body.Close()

	_, _, body, err = backend.Export(context.Background(), "format=csv&start=2026-01-01T00:00:00Z&end=2026-01-02T00:00:00Z")
	require.NoError(t, err)
	_ = body.Close()

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, calls, 2)
	assert.Equal(t, "GET /v1/events", calls[0])
	assert.Equal(t, "GET /v1/events/export", calls[1])
	for _, call := range calls {
		assert.NotContains(t, call, "POST")
	}
}
