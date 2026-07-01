package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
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

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
	"github.com/bivas/agentkeeper/pkg/httpmw"
	"github.com/bivas/agentkeeper/pkg/operator"
)

const testRolesJSON = `{"roles":[{"id":"role-2","name":"viewer","createdAt":"2026-06-02T11:30:00Z"},{"id":"role-1","name":"admin","createdAt":"2026-06-01T10:00:00Z"}]}`

const testListClientsJSON = `{
  "clients": [
    {
      "id": "11111111-1111-1111-1111-111111111111",
      "displayName": "acme",
      "status": "active",
      "metadata": {"team": "payments"},
      "roles": [{"id": "role-1", "name": "admin", "createdAt": "2026-06-01T10:00:00Z"}],
      "pathRules": [],
      "createdAt": "2026-06-22T10:00:00Z",
      "updatedAt": "2026-06-22T11:00:00Z"
    }
  ],
  "nextCursor": "opaque-cursor"
}`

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

func TestListClients_QueryForwarding(t *testing.T) {
	var gotQuery url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/clients", r.URL.Path)
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"clients":[],"nextCursor":""}`)
	}))
	defer srv.Close()

	offset := 10
	_, err := newTestClient(t, srv.URL, nil).ListClients(context.Background(), domain.ListClientsQuery{
		PageSize:  25,
		Cursor:    "abc",
		Statuses:  []string{"active", "suspended"},
		NameQuery: "acme",
	})
	require.NoError(t, err)
	assert.Equal(t, "25", gotQuery.Get("pageSize"))
	assert.Equal(t, "abc", gotQuery.Get("cursor"))
	assert.Empty(t, gotQuery.Get("offset"))
	assert.Equal(t, []string{"active", "suspended"}, gotQuery["status"])
	assert.Equal(t, "acme", gotQuery.Get("name"))

	gotQuery = nil
	_, err = newTestClient(t, srv.URL, nil).ListClients(context.Background(), domain.ListClientsQuery{
		PageSize: 50,
		Offset:   &offset,
	})
	require.NoError(t, err)
	assert.Equal(t, "50", gotQuery.Get("pageSize"))
	assert.Equal(t, "10", gotQuery.Get("offset"))
	assert.Empty(t, gotQuery.Get("cursor"))

	gotQuery = nil
	_, err = newTestClient(t, srv.URL, nil).ListClients(context.Background(), domain.ListClientsQuery{
		PageSize: 50,
		SortBy:   "displayName",
		SortDir:  "desc",
	})
	require.NoError(t, err)
	assert.Equal(t, "displayName", gotQuery.Get("sortBy"))
	assert.Equal(t, "desc", gotQuery.Get("sortDir"))
}

func TestListClients_Success_DecodesClientsAndNextCursor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/clients", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, testListClientsJSON)
	}))
	defer srv.Close()

	page, err := newTestClient(t, srv.URL, nil).ListClients(context.Background(), domain.ListClientsQuery{PageSize: 50})
	require.NoError(t, err)
	require.Len(t, page.Clients, 1)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", page.Clients[0].ID)
	assert.Equal(t, "acme", page.Clients[0].DisplayName)
	assert.Equal(t, "active", page.Clients[0].Status)
	assert.Equal(t, "2026-06-22T10:00:00Z", page.Clients[0].CreatedAt)
	assert.Equal(t, "2026-06-22T11:00:00Z", page.Clients[0].UpdatedAt)
	assert.Equal(t, "opaque-cursor", page.NextCursor)
}

func TestListClients_Non2xx_ReturnsTypedError(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		sentinel error
	}{
		{"404 not found", http.StatusNotFound, upstream.ErrUpstreamNotFound},
		{"403 denied", http.StatusForbidden, upstream.ErrUpstreamDenied},
		{"409 conflict", http.StatusConflict, upstream.ErrUpstreamConflict},
		{"502 rejected", http.StatusBadGateway, upstream.ErrUpstreamRejected},
		{"503 unavailable", http.StatusServiceUnavailable, upstream.ErrUpstreamUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			_, err := newTestClient(t, srv.URL, nil).ListClients(context.Background(), domain.ListClientsQuery{PageSize: 50})
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.sentinel)
		})
	}
}

func TestListClients_TransportError(t *testing.T) {
	_, err := newTestClient(t, "http://127.0.0.1:1", nil).ListClients(context.Background(), domain.ListClientsQuery{PageSize: 50})
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamUnavailable)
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

const testGetClientProfileJSON = `{
  "id": "11111111-1111-1111-1111-111111111111",
  "displayName": "acme",
  "status": "active",
  "metadata": {"team": "payments"},
  "roles": [{"id": "role-1", "name": "admin", "createdAt": "2026-06-01T10:00:00Z"}],
  "pathRules": [{
    "id": "rule-1",
    "clientId": "11111111-1111-1111-1111-111111111111",
    "pattern": "secret/acme/*",
    "patternType": "glob",
    "effect": "allow",
    "createdAt": "2026-06-02T10:00:00Z"
  }],
  "createdAt": "2026-06-22T10:00:00Z",
  "updatedAt": "2026-06-22T11:00:00Z"
}`

func TestGetClientProfile_Success_DecodesRolesAndPathRules(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/clients/11111111-1111-1111-1111-111111111111", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, testGetClientProfileJSON)
	}))
	defer srv.Close()

	profile, err := newTestClient(t, srv.URL, nil).GetClientProfile(
		context.Background(),
		"11111111-1111-1111-1111-111111111111",
	)
	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", profile.Client.ID)
	assert.Equal(t, "acme", profile.Client.DisplayName)
	assert.Equal(t, "active", profile.Client.Status)
	assert.Equal(t, map[string]string{"team": "payments"}, profile.Client.Metadata)
	assert.Equal(t, "2026-06-22T10:00:00Z", profile.Client.CreatedAt)
	assert.Equal(t, "2026-06-22T11:00:00Z", profile.Client.UpdatedAt)

	require.Len(t, profile.Roles, 1)
	assert.Equal(t, "role-1", profile.Roles[0].ID)
	assert.Equal(t, "admin", profile.Roles[0].Name)
	assert.Equal(t, "2026-06-01T10:00:00Z", profile.Roles[0].CreatedAt)

	require.Len(t, profile.PathRules, 1)
	assert.Equal(t, "rule-1", profile.PathRules[0].ID)
	assert.Equal(t, "secret/acme/*", profile.PathRules[0].Pattern)
	assert.Equal(t, "glob", profile.PathRules[0].PatternType)
	assert.Equal(t, "allow", profile.PathRules[0].Effect)
}

func TestGetClientProfile_NotFound_ReturnsErrUpstreamNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, nil).GetClientProfile(
		context.Background(),
		"11111111-1111-1111-1111-111111111111",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamNotFound)
}

const testCreateClientJSON = `{
  "id": "22222222-2222-2222-2222-222222222222",
  "displayName": "acme",
  "status": "active",
  "metadata": {"team": "payments"},
  "createdAt": "2026-06-22T10:00:00Z",
  "updatedAt": "2026-06-22T11:00:00Z"
}`

func TestCreateClient_Success_RequestBodyAndHeaders(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(traceNoop.NewTracerProvider())
	})

	var captured struct {
		method  string
		path    string
		body    createClientWireRequest
		headers http.Header
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.method = r.Method
		captured.path = r.URL.Path
		captured.headers = r.Header.Clone()
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured.body))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, testCreateClientJSON)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})
	ctx, span := tp.Tracer("test").Start(ctx, "create-client")
	defer span.End()
	traceID := span.SpanContext().TraceID().String()

	created, err := newTestClient(t, srv.URL, nil).CreateClient(ctx, "acme", map[string]string{"team": "payments"})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, captured.method)
	assert.Equal(t, "/v1/clients", captured.path)
	assert.Equal(t, "acme", captured.body.DisplayName)
	assert.Equal(t, map[string]string{"team": "payments"}, captured.body.Metadata)
	assert.Equal(t, "Alice Operator", captured.headers.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "alice@example.com", captured.headers.Get(httpmw.DefaultOperatorEmailHeader))
	assert.Equal(t, traceID, captured.headers.Get(identity.HeaderCorrelationID))
	assert.Equal(t, "22222222-2222-2222-2222-222222222222", created.ID)
	assert.Equal(t, "acme", created.DisplayName)
	assert.Equal(t, "active", created.Status)
}

func TestCreateClient_Non2xx_ReturnsTypedError(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		sentinel error
	}{
		{"403 denied", http.StatusForbidden, upstream.ErrUpstreamDenied},
		{"409 conflict", http.StatusConflict, upstream.ErrUpstreamConflict},
		{"502 rejected", http.StatusBadGateway, upstream.ErrUpstreamRejected},
		{"503 unavailable", http.StatusServiceUnavailable, upstream.ErrUpstreamUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			_, err := newTestClient(t, srv.URL, nil).CreateClient(context.Background(), "acme", nil)
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.sentinel)
		})
	}
}

func TestDeleteClient_Success_OperatorAndCorrelationHeaders(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		otel.SetTracerProvider(traceNoop.NewTracerProvider())
	})

	clientID := "11111111-1111-1111-1111-111111111111"
	var captured http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/clients/"+clientID, r.URL.Path)
		captured = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Bob Operator",
		Email: "bob@example.com",
	})
	ctx, span := tp.Tracer("test").Start(ctx, "delete-client")
	defer span.End()
	traceID := span.SpanContext().TraceID().String()

	err := newTestClient(t, srv.URL, nil).DeleteClient(ctx, clientID)
	require.NoError(t, err)
	assert.Equal(t, "Bob Operator", captured.Get(httpmw.DefaultOperatorNameHeader))
	assert.Equal(t, "bob@example.com", captured.Get(httpmw.DefaultOperatorEmailHeader))
	assert.Equal(t, traceID, captured.Get(identity.HeaderCorrelationID))
}

func TestDeleteClient_NotFound_ReturnsErrUpstreamNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).DeleteClient(
		context.Background(),
		"11111111-1111-1111-1111-111111111111",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamNotFound)
}

const (
	testAssignRoleJSON    = `{"clientId":"11111111-1111-1111-1111-111111111111","roleId":"22222222-2222-2222-2222-222222222222"}`
	testGrantPathRuleJSON = `{
  "id": "33333333-3333-3333-3333-333333333333",
  "clientId": "11111111-1111-1111-1111-111111111111",
  "pattern": "secret/bff/*",
  "patternType": "glob",
  "effect": "allow",
  "createdAt": "2026-06-22T10:00:00Z"
}`
)

func TestAssignRole_Success_AssignedByFromOperatorName(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"

	var captured assignRoleWireRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/clients/"+clientID+"/roles", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, testAssignRoleJSON)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})

	assignment, err := newTestClient(t, srv.URL, nil).AssignRole(ctx, clientID, roleID, "")
	require.NoError(t, err)
	assert.Equal(t, "Alice Operator", captured.AssignedBy)
	assert.Equal(t, roleID, captured.RoleID)
	assert.Equal(t, clientID, assignment.ClientID)
	assert.Equal(t, roleID, assignment.RoleID)
}

func TestAssignRole_Success_AssignedByFromOperatorEmail(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"

	var captured assignRoleWireRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, testAssignRoleJSON)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Email: "bob@example.com",
	})

	_, err := newTestClient(t, srv.URL, nil).AssignRole(ctx, clientID, roleID, "")
	require.NoError(t, err)
	assert.Equal(t, "bob@example.com", captured.AssignedBy)
}

func TestAssignRole_NoIdentity_UsesOperatorFallback(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"

	var captured assignRoleWireRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, testAssignRoleJSON)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, nil).AssignRole(context.Background(), clientID, roleID, "")
	require.NoError(t, err)
	assert.Equal(t, "operator", captured.AssignedBy)
}

func TestRevokeRole_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/clients/"+clientID+"/roles/"+roleID, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).RevokeRole(context.Background(), clientID, roleID)
	require.NoError(t, err)
}

func TestRevokeRole_NotFound_ReturnsErrUpstreamNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).RevokeRole(
		context.Background(),
		"11111111-1111-1111-1111-111111111111",
		"22222222-2222-2222-2222-222222222222",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamNotFound)
}

func TestGrantPathRule_Success_CreatedByFromOperator(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	pattern := "secret/bff/*"

	var captured grantPathRuleWireRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/v1/clients/"+clientID+"/path-rules", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, testGrantPathRuleJSON)
	}))
	defer srv.Close()

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Carol Operator",
		Email: "carol@example.com",
	})

	created, err := newTestClient(t, srv.URL, nil).GrantPathRule(ctx, clientID, pattern, "")
	require.NoError(t, err)
	assert.Equal(t, "Carol Operator", captured.CreatedBy)
	assert.Equal(t, pattern, captured.Pattern)
	assert.Equal(t, "33333333-3333-3333-3333-333333333333", created.ID)
	assert.Equal(t, pattern, created.Pattern)
	assert.Equal(t, "glob", created.PatternType)
	assert.Equal(t, "allow", created.Effect)
}

func TestGrantPathRule_NoIdentity_UsesOperatorFallback(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"

	var captured grantPathRuleWireRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, testGrantPathRuleJSON)
	}))
	defer srv.Close()

	_, err := newTestClient(t, srv.URL, nil).GrantPathRule(context.Background(), clientID, "secret/x/*", "")
	require.NoError(t, err)
	assert.Equal(t, "operator", captured.CreatedBy)
}

func TestRevokePathRule_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	ruleID := "33333333-3333-3333-3333-333333333333"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/v1/clients/"+clientID+"/path-rules/"+ruleID, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).RevokePathRule(context.Background(), clientID, ruleID)
	require.NoError(t, err)
}

func TestRevokePathRule_NotFound_ReturnsErrUpstreamNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	err := newTestClient(t, srv.URL, nil).RevokePathRule(
		context.Background(),
		"11111111-1111-1111-1111-111111111111",
		"33333333-3333-3333-3333-333333333333",
	)
	require.Error(t, err)
	assert.ErrorIs(t, err, upstream.ErrUpstreamNotFound)
}
