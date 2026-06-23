package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

const testRolesJSON = `{"roles":[{"id":"role-2","name":"viewer","createdAt":"2026-06-02T11:30:00Z"},{"id":"role-1","name":"admin","createdAt":"2026-06-01T10:00:00Z"}]}`

func newTestClient(t *testing.T, url string, meter metric.Meter) *Client {
	t.Helper()
	if meter == nil {
		meter = noop.Meter{}
	}
	return NewClient(
		url,
		5*time.Second,
		identity.DownstreamHeaders{
			NameHeader:  httpmw.DefaultOperatorNameHeader,
			EmailHeader: httpmw.DefaultOperatorEmailHeader,
		},
		zap.NewNop(),
		traceNoop.Tracer{},
		meter,
	)
}

func TestListRoles_Success_VerbatimOrder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/roles", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, testRolesJSON)
	}))
	defer srv.Close()

	roles, err := newTestClient(t, srv.URL, nil).ListRoles(context.Background())
	require.NoError(t, err)
	require.Len(t, roles, 2)
	assert.Equal(t, "role-2", roles[0].ID)
	assert.Equal(t, "viewer", roles[0].Name)
	assert.Equal(t, "2026-06-02T11:30:00Z", roles[0].CreatedAt)
	assert.Equal(t, "role-1", roles[1].ID)
	assert.Equal(t, "admin", roles[1].Name)
	assert.Equal(t, "2026-06-01T10:00:00Z", roles[1].CreatedAt)
}

func TestListRoles_Non200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, nil).ListRoles(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClientAdminUnavailable)
}

func TestListRoles_TransportError(t *testing.T) {
	_, err := newTestClient(t, "http://127.0.0.1:1", nil).ListRoles(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClientAdminUnavailable)
}

func TestListRoles_UndecodableBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{not valid json`)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, nil).ListRoles(context.Background())
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClientAdminUnavailable)
}

func TestListRoles_ContextCanceled(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-block
	}))
	defer srv.Close()
	defer close(block)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newTestClient(t, srv.URL, nil).ListRoles(ctx)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrClientAdminUnavailable)
}

func TestListRoles_BoundedBodyRead(t *testing.T) {
	const maxResponseBytes = 1 << 20
	padding := strings.Repeat(" ", maxResponseBytes)
	body := `{"roles":[{"id":"x","name":"y","createdAt":"2026-01-01T00:00:00Z"}]}` + padding

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	roles, err := newTestClient(t, srv.URL, nil).ListRoles(context.Background())
	require.NoError(t, err)
	require.Len(t, roles, 1)
	assert.Equal(t, "x", roles[0].ID)
}

func TestListRoles_InjectsW3CTraceContext(t *testing.T) {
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
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"roles":[]}`)
	}))
	defer srv.Close()

	ctx, span := tp.Tracer("test").Start(context.Background(), "parent")
	defer span.End()

	_, err := newTestClient(t, srv.URL, nil).ListRoles(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, gotTraceparent)
}

func TestListRoles_RecordsCallDurationHistogram(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"roles":[]}`)
	}))
	defer srv.Close()

	client := NewClient(
		srv.URL,
		5*time.Second,
		identity.DownstreamHeaders{
			NameHeader:  httpmw.DefaultOperatorNameHeader,
			EmailHeader: httpmw.DefaultOperatorEmailHeader,
		},
		zap.NewNop(),
		traceNoop.Tracer{},
		mp.Meter("test"),
	)

	_, err := client.ListRoles(context.Background())
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := false
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == "dashboard_client_admin_call_duration_seconds" {
				found = true
			}
		}
	}
	assert.True(t, found, "dashboard_client_admin_call_duration_seconds histogram should be recorded")
}

func TestListRoles_InjectDownstream_OperatorHeaders(t *testing.T) {
	var captured http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"roles":[]}`)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})

	_, err := newTestClient(t, srv.URL, nil).ListRoles(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Alice Operator", captured.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "alice@example.com", captured.Get(httpmw.DefaultOperatorEmailHeader))
}

func TestHealthCheck_ProbesHealthz(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).HealthCheck(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "/healthz", path)
}

func TestHealthCheck_Unreachable(t *testing.T) {
	err := newTestClient(t, "http://127.0.0.1:1", nil).HealthCheck(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client-admin unreachable")
}

func TestHealthCheck_Non200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).HealthCheck(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client-admin unreachable")
}

func TestClient_Check_DelegatesToHealthCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := newTestClient(t, srv.URL, nil)
	require.NoError(t, client.Check(context.Background()))
}

func TestClient_Check_ReturnsHealthCheckError(t *testing.T) {
	client := newTestClient(t, "http://127.0.0.1:1", nil)
	err := client.Check(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client-admin unreachable")
}

func TestNewClient_MisconfiguredDownstreamHeaders_LogsWarning(t *testing.T) {
	core, logs := observer.New(zapcore.WarnLevel)
	logger := zap.New(core)

	_ = NewClient(
		"http://127.0.0.1:1",
		5*time.Second,
		identity.DownstreamHeaders{NameHeader: "", EmailHeader: ""},
		logger,
		traceNoop.Tracer{},
		noop.Meter{},
	)

	require.Equal(t, 1, logs.Len(), "expected exactly one warn log for misconfigured downstream headers")
	assert.Equal(t, "downstream headers misconfigured", logs.All()[0].Message)
}
