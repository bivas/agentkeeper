package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
)

func TestUsersHandler_ListClients_Success(t *testing.T) {
	svc := &mockUsersService{
		listClientsFn: func(_ context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
			assert.Equal(t, 50, q.PageSize)
			assert.Equal(t, []string{"active"}, q.Statuses)
			assert.Equal(t, "acme", q.NameQuery)
			return domain.ClientListPage{
				Clients: []domain.ClientSummary{
					{
						ID:          "11111111-1111-1111-1111-111111111111",
						DisplayName: "acme",
						Status:      "active",
						CreatedAt:   "2026-06-22T10:00:00Z",
						UpdatedAt:   "2026-06-22T11:00:00Z",
					},
				},
				NextCursor: "cursor-1",
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users?status=active&name=acme", nil)
	rr := httptest.NewRecorder()
	handler.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))

	var body struct {
		Clients    []domain.ClientSummary `json:"clients"`
		NextCursor string                 `json:"nextCursor"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Len(t, body.Clients, 1)
	assert.Equal(t, "acme", body.Clients[0].DisplayName)
	assert.Equal(t, "cursor-1", body.NextCursor)
}

func TestUsersHandler_ListClients_EmptyMatch(t *testing.T) {
	svc := &mockUsersService{
		listClientsFn: func(_ context.Context, _ domain.ListClientsQuery) (domain.ClientListPage, error) {
			return domain.ClientListPage{Clients: []domain.ClientSummary{}}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users?name=no-such-client", nil)
	rr := httptest.NewRecorder()
	handler.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body struct {
		Clients    []domain.ClientSummary `json:"clients"`
		NextCursor string                 `json:"nextCursor"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Empty(t, body.Clients)
	assert.Empty(t, body.NextCursor)
}

func TestUsersHandler_ListClients_ValidationErrors(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	tests := []struct {
		name string
		path string
	}{
		{"invalid pageSize", "/api/users?pageSize=0"},
		{"invalid status", "/api/users?status=invalid"},
		{"cursor and offset together", "/api/users?cursor=abc&offset=0"},
		{"invalid offset", "/api/users?offset=-1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rr := httptest.NewRecorder()
			handler.ListClients(rr, req)

			assert.Equal(t, http.StatusBadRequest, rr.Code)

			var body errorResponse
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
			assert.Equal(t, "validation_failed", body.Error)
		})
	}
}

func TestUsersHandler_ListClients_PageSizeAndCursorParsing(t *testing.T) {
	var captured domain.ListClientsQuery
	svc := &mockUsersService{
		listClientsFn: func(_ context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
			captured = q
			return domain.ClientListPage{}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users?pageSize=100&cursor=opaque&status=active&status=suspended", nil)
	rr := httptest.NewRecorder()
	handler.ListClients(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, 100, captured.PageSize)
	assert.Equal(t, "opaque", captured.Cursor)
	assert.Equal(t, []string{"active", "suspended"}, captured.Statuses)
}

func TestUsersHandler_GetClientDetail_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	svc := &mockUsersService{
		getClientDetailFn: func(_ context.Context, id string) (domain.ClientDetail, error) {
			assert.Equal(t, clientID, id)
			return domain.ClientDetail{
				Client: domain.ClientCore{
					ID: clientID, DisplayName: "acme", Status: "active",
					CreatedAt: "2026-06-22T10:00:00Z", UpdatedAt: "2026-06-22T11:00:00Z",
				},
				Roles:                    []domain.RoleRef{{ID: "role-1", Name: "admin", CreatedAt: "2026-06-01T10:00:00Z"}},
				PathRules:                []domain.PathRule{},
				ApiKeys:                  []domain.ApiKeySummary{},
				ActiveSessionCount:       2,
				ActiveSessionCountCapped: false,
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users/"+clientID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	rr := httptest.NewRecorder()
	handler.GetClientDetail(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body domain.ClientDetail
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "acme", body.Client.DisplayName)
	assert.Len(t, body.Roles, 1)
	assert.Equal(t, 2, body.ActiveSessionCount)
	assert.False(t, body.ActiveSessionCountCapped)
}

func TestUsersHandler_GetClientDetail_InvalidUUID(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	req := httptest.NewRequest(http.MethodGet, "/api/users/not-a-uuid", nil)
	req = withChiURLParam(req, "clientId", "not-a-uuid")
	rr := httptest.NewRecorder()
	handler.GetClientDetail(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var body errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "validation_failed", body.Error)
}

func TestUsersHandler_GetClientDetail_NotFound(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	svc := &mockUsersService{
		getClientDetailFn: func(_ context.Context, _ string) (domain.ClientDetail, error) {
			return domain.ClientDetail{}, upstream.ErrUpstreamNotFound
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users/"+clientID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	rr := httptest.NewRecorder()
	handler.GetClientDetail(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestUsersHandler_GetClientDetail_UpstreamErrors(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{"502 rejected", upstream.ErrUpstreamRejected, http.StatusBadGateway},
		{"503 unavailable", upstream.ErrUpstreamUnavailable, http.StatusServiceUnavailable},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockUsersService{
				getClientDetailFn: func(_ context.Context, _ string) (domain.ClientDetail, error) {
					return domain.ClientDetail{}, tc.err
				},
			}
			handler := NewUsersHandler(svc)

			req := httptest.NewRequest(http.MethodGet, "/api/users/"+clientID, nil)
			req = withChiURLParam(req, "clientId", clientID)
			rr := httptest.NewRecorder()
			handler.GetClientDetail(rr, req)

			assert.Equal(t, tc.wantStatus, rr.Code)
		})
	}
}

func withChiURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestUsersHandler_CreateClient_Success(t *testing.T) {
	svc := &mockUsersService{
		createClientFn: func(_ context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error) {
			assert.Equal(t, "acme", displayName)
			assert.Equal(t, map[string]string{"team": "payments"}, metadata)
			return domain.ClientCreated{
				ID:          "22222222-2222-2222-2222-222222222222",
				DisplayName: displayName,
				Status:      "active",
				Metadata:    metadata,
				CreatedAt:   "2026-06-22T10:00:00Z",
				UpdatedAt:   "2026-06-22T11:00:00Z",
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	body := bytes.NewBufferString(`{"displayName":"acme","metadata":{"team":"payments"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/users", body)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.CreateClient(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	var resp domain.ClientCreated
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "22222222-2222-2222-2222-222222222222", resp.ID)
	assert.Equal(t, "acme", resp.DisplayName)
}

func TestUsersHandler_CreateClient_ValidationErrors(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	tests := []struct {
		name string
		body string
	}{
		{"missing displayName", `{"metadata":{"team":"payments"}}`},
		{"empty displayName", `{"displayName":""}`},
		{"invalid json", `{not-json`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			handler.CreateClient(rr, req)

			assert.Equal(t, http.StatusBadRequest, rr.Code)
			var resp errorResponse
			require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
			assert.Equal(t, "validation_failed", resp.Error)
		})
	}
}

func TestUsersHandler_DeleteClient_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	svc := &mockUsersService{
		deleteClientFn: func(_ context.Context, id string) error {
			assert.Equal(t, clientID, id)
			return nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+clientID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	rr := httptest.NewRecorder()
	handler.DeleteClient(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
	assert.Empty(t, rr.Body.String())
}

func TestUsersHandler_DeleteClient_InvalidUUID(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	req := httptest.NewRequest(http.MethodDelete, "/api/users/not-a-uuid", nil)
	req = withChiURLParam(req, "clientId", "not-a-uuid")
	rr := httptest.NewRecorder()
	handler.DeleteClient(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestUsersHandler_DeleteClient_NotFound(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	svc := &mockUsersService{
		deleteClientFn: func(_ context.Context, _ string) error {
			return upstream.ErrUpstreamNotFound
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+clientID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	rr := httptest.NewRecorder()
	handler.DeleteClient(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestUsersHandler_DeleteClient_NonExistentUUID(t *testing.T) {
	clientID := uuid.New().String()
	handler := NewUsersHandler(&mockUsersService{
		deleteClientFn: func(_ context.Context, id string) error {
			assert.Equal(t, clientID, id)
			return upstream.ErrUpstreamNotFound
		},
	})

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+clientID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	rr := httptest.NewRecorder()
	handler.DeleteClient(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}
