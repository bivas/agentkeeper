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
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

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
						ID:                       "11111111-1111-1111-1111-111111111111",
						DisplayName:              "acme",
						Status:                   "active",
						CreatedAt:                "2026-06-22T10:00:00Z",
						UpdatedAt:                "2026-06-22T11:00:00Z",
						ActiveSessionCount:       50,
						ActiveSessionCountCapped: true,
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
	assert.Equal(t, 50, body.Clients[0].ActiveSessionCount)
	assert.True(t, body.Clients[0].ActiveSessionCountCapped)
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

func TestUsersHandler_ListClients_SortParamsForwarded(t *testing.T) {
	var captured domain.ListClientsQuery
	svc := &mockUsersService{
		listClientsFn: func(_ context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
			captured = q
			return domain.ClientListPage{}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users?sortBy=displayName&sortDir=desc", nil)
	rr := httptest.NewRecorder()
	handler.ListClients(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "displayName", captured.SortBy)
	assert.Equal(t, "desc", captured.SortDir)
}

func TestUsersHandler_ListClients_InvalidSortByIgnored(t *testing.T) {
	var captured domain.ListClientsQuery
	svc := &mockUsersService{
		listClientsFn: func(_ context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
			captured = q
			return domain.ClientListPage{}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/users?sortBy=evil&sortDir=desc", nil)
	rr := httptest.NewRecorder()
	handler.ListClients(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, captured.SortBy)
	assert.Equal(t, "desc", captured.SortDir)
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
				APIKeys:                  []domain.APIKeySummary{},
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
	if existing, ok := r.Context().Value(chi.RouteCtxKey).(*chi.Context); ok {
		for i, k := range existing.URLParams.Keys {
			rctx.URLParams.Add(k, existing.URLParams.Values[i])
		}
	}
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

func TestUsersHandler_AssignRole_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"
	svc := &mockUsersService{
		assignRoleFn: func(_ context.Context, cid, rid string) (domain.RoleAssignment, error) {
			assert.Equal(t, clientID, cid)
			assert.Equal(t, roleID, rid)
			return domain.RoleAssignment{ClientID: cid, RoleID: rid}, nil
		},
	}
	handler := NewUsersHandler(svc)

	body := bytes.NewBufferString(`{"roleId":"` + roleID + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/users/"+clientID+"/roles", body)
	req = withChiURLParam(req, "clientId", clientID)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.AssignRole(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	var resp domain.RoleAssignment
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID, resp.ClientID)
	assert.Equal(t, roleID, resp.RoleID)
}

func TestUsersHandler_AssignRole_ValidationErrors(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	handler := NewUsersHandler(&mockUsersService{})

	tests := []struct {
		name      string
		clientID  string
		body      string
		urlParams map[string]string
	}{
		{"invalid clientId", "not-a-uuid", `{"roleId":"22222222-2222-2222-2222-222222222222"}`, map[string]string{"clientId": "not-a-uuid"}},
		{"invalid roleId", clientID, `{"roleId":"not-a-uuid"}`, map[string]string{"clientId": clientID}},
		{"invalid json", clientID, `{bad`, map[string]string{"clientId": clientID}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/users/"+tc.clientID+"/roles", bytes.NewBufferString(tc.body))
			for k, v := range tc.urlParams {
				req = withChiURLParam(req, k, v)
			}
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			handler.AssignRole(rr, req)

			assert.Equal(t, http.StatusBadRequest, rr.Code)
		})
	}
}

func TestUsersHandler_RevokeRole_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	roleID := "22222222-2222-2222-2222-222222222222"
	svc := &mockUsersService{
		revokeRoleFn: func(_ context.Context, cid, rid string) error {
			assert.Equal(t, clientID, cid)
			assert.Equal(t, roleID, rid)
			return nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+clientID+"/roles/"+roleID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	req = withChiURLParam(req, "roleId", roleID)
	rr := httptest.NewRecorder()
	handler.RevokeRole(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
	assert.Empty(t, rr.Body.String())
}

func TestUsersHandler_RevokeRole_InvalidUUIDs(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	req := httptest.NewRequest(http.MethodDelete, "/api/users/not-a-uuid/roles/22222222-2222-2222-2222-222222222222", nil)
	req = withChiURLParam(req, "clientId", "not-a-uuid")
	req = withChiURLParam(req, "roleId", "22222222-2222-2222-2222-222222222222")
	rr := httptest.NewRecorder()
	handler.RevokeRole(rr, req)
	assert.Equal(t, http.StatusBadRequest, rr.Code)

	req = httptest.NewRequest(http.MethodDelete, "/api/users/11111111-1111-1111-1111-111111111111/roles/not-a-uuid", nil)
	req = withChiURLParam(req, "clientId", "11111111-1111-1111-1111-111111111111")
	req = withChiURLParam(req, "roleId", "not-a-uuid")
	rr = httptest.NewRecorder()
	handler.RevokeRole(rr, req)
	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestUsersHandler_GrantPathRule_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	pattern := "secret/bff/*"
	svc := &mockUsersService{
		grantPathRuleFn: func(_ context.Context, cid, pat string) (domain.PathRuleCreated, error) {
			assert.Equal(t, clientID, cid)
			assert.Equal(t, pattern, pat)
			return domain.PathRuleCreated{
				ID: "33333333-3333-3333-3333-333333333333", ClientID: cid, Pattern: pat,
				PatternType: "glob", Effect: "allow", CreatedAt: "2026-06-22T10:00:00Z",
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	body := bytes.NewBufferString(`{"pattern":"secret/bff/*"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/users/"+clientID+"/path-rules", body)
	req = withChiURLParam(req, "clientId", clientID)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	var resp domain.PathRuleCreated
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, pattern, resp.Pattern)
}

func TestUsersHandler_GrantPathRule_ValidationErrors(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	handler := NewUsersHandler(&mockUsersService{})

	tests := []struct {
		name string
		body string
	}{
		{"missing pattern", `{}`},
		{"empty pattern", `{"pattern":""}`},
		{"invalid json", `{bad`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/users/"+clientID+"/path-rules", bytes.NewBufferString(tc.body))
			req = withChiURLParam(req, "clientId", clientID)
			req.Header.Set("Content-Type", "application/json")
			rr := httptest.NewRecorder()
			handler.GrantPathRule(rr, req)
			assert.Equal(t, http.StatusBadRequest, rr.Code)
		})
	}
}

func TestUsersHandler_RevokePathRule_Success(t *testing.T) {
	clientID := "11111111-1111-1111-1111-111111111111"
	ruleID := "33333333-3333-3333-3333-333333333333"
	svc := &mockUsersService{
		revokePathRuleFn: func(_ context.Context, cid, rid string) error {
			assert.Equal(t, clientID, cid)
			assert.Equal(t, ruleID, rid)
			return nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+clientID+"/path-rules/"+ruleID, nil)
	req = withChiURLParam(req, "clientId", clientID)
	req = withChiURLParam(req, "ruleId", ruleID)
	rr := httptest.NewRecorder()
	handler.RevokePathRule(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
}

const (
	handlerTestClientID  = "11111111-1111-1111-1111-111111111111"
	handlerTestKeyID     = "22222222-2222-2222-2222-222222222222"
	handlerTestRawKey    = "agk_feedfacefeedfacefeedfacefeedfacefeedfacefeedfacefeedfacefeedface"
	handlerTestRawSecret = "bff-credential-secret-once-xyz"
)

func TestUsersHandler_CreateAPIKey_Success(t *testing.T) {
	svc := &mockUsersService{
		createAPIKeyFn: func(_ context.Context, clientID string, expiresAt *string) (domain.APIKeyCreated, error) {
			assert.Equal(t, handlerTestClientID, clientID)
			require.NotNil(t, expiresAt)
			return domain.APIKeyCreated{
				ID: handlerTestKeyID, ClientID: clientID, Key: handlerTestRawKey,
				KeyPrefix: "feedface", Status: "active", CreatedAt: "2026-06-22T10:00:00Z",
				ExpiresAt: expiresAt,
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	body := bytes.NewBufferString(`{"expiresAt":"2026-12-31T00:00:00Z"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/users/"+handlerTestClientID+"/api-keys", body)
	req = withChiURLParam(req, "clientId", handlerTestClientID)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	handler.CreateAPIKey(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	var resp domain.APIKeyCreated
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, handlerTestRawKey, resp.Key)
	assert.Equal(t, handlerTestKeyID, resp.ID)
}

func TestUsersHandler_CreateCredential_Success(t *testing.T) {
	svc := &mockUsersService{
		createCredentialFn: func(_ context.Context, clientID string) (domain.CredentialCreated, error) {
			assert.Equal(t, handlerTestClientID, clientID)
			return domain.CredentialCreated{
				CredentialID: "33333333-3333-3333-3333-333333333333",
				ClientID:     clientID,
				Secret:       handlerTestRawSecret,
				CreatedAt:    "2026-06-22T10:00:00Z",
			}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/users/"+handlerTestClientID+"/credentials", nil)
	req = withChiURLParam(req, "clientId", handlerTestClientID)
	rr := httptest.NewRecorder()
	handler.CreateCredential(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)
	var resp domain.CredentialCreated
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, handlerTestRawSecret, resp.Secret)
}

func TestUsersHandler_RevokeAPIKey_Success(t *testing.T) {
	svc := &mockUsersService{
		revokeAPIKeyFn: func(_ context.Context, keyID string) error {
			assert.Equal(t, handlerTestKeyID, keyID)
			return nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodDelete, "/api/users/"+handlerTestClientID+"/api-keys/"+handlerTestKeyID, nil)
	req = withChiURLParam(req, "clientId", handlerTestClientID)
	req = withChiURLParam(req, "keyId", handlerTestKeyID)
	rr := httptest.NewRecorder()
	handler.RevokeAPIKey(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
	assert.Empty(t, rr.Body.String())
}

func TestUsersHandler_SecretRoutes_SuppressBodyLogging(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	usersHandler := NewUsersHandler(&mockUsersService{
		createAPIKeyFn: func(_ context.Context, _ string, _ *string) (domain.APIKeyCreated, error) {
			return domain.APIKeyCreated{
				ID: handlerTestKeyID, ClientID: handlerTestClientID, Key: handlerTestRawKey,
				KeyPrefix: "feedface", Status: "active", CreatedAt: "2026-06-22T10:00:00Z",
			}, nil
		},
		createCredentialFn: func(_ context.Context, _ string) (domain.CredentialCreated, error) {
			return domain.CredentialCreated{
				CredentialID: "33333333-3333-3333-3333-333333333333",
				ClientID:     handlerTestClientID, Secret: handlerTestRawSecret, CreatedAt: "2026-06-22T10:00:00Z",
			}, nil
		},
		revokeAPIKeyFn: func(_ context.Context, _ string) error { return nil },
	})

	router := NewRouter(RouterDeps{
		Logger:             logger,
		IdentityMiddleware: func(next http.Handler) http.Handler { return next },
		MeHandler:          http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		RolesHandler:       http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		UsersHandler:       usersHandler,
		Readiness:          &fakeReadinessChecker{err: nil},
	})

	tests := []struct {
		name string
		req  *http.Request
	}{
		{
			name: "create api key",
			req: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/api/users/"+handlerTestClientID+"/api-keys", bytes.NewBufferString(`{"expiresAt":"2026-12-31T00:00:00Z"}`))
				req.Header.Set("Content-Type", "application/json")
				return req
			}(),
		},
		{
			name: "create credential",
			req:  httptest.NewRequest(http.MethodPost, "/api/users/"+handlerTestClientID+"/credentials", nil),
		},
		{
			name: "revoke api key",
			req:  httptest.NewRequest(http.MethodDelete, "/api/users/"+handlerTestClientID+"/api-keys/"+handlerTestKeyID, nil),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			logs.TakeAll()
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, tc.req)

			for _, entry := range logs.All() {
				for _, field := range entry.Context {
					if field.Type == zapcore.StringType || field.Type == zapcore.ByteStringType {
						val := field.String
						if field.Type == zapcore.ByteStringType {
							val = string(field.Interface.([]byte))
						}
						assert.NotContains(t, val, handlerTestRawKey, "raw key must not appear in log field %q", field.Key)
						assert.NotContains(t, val, handlerTestRawSecret, "raw secret must not appear in log field %q", field.Key)
					}
				}
			}
		})
	}
}

func TestUsersHandler_NonSecretRoute_LogsBodies(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	router := NewRouter(RouterDeps{
		Logger:             logger,
		IdentityMiddleware: func(next http.Handler) http.Handler { return next },
		MeHandler:          http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		RolesHandler:       http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) }),
		UsersHandler: NewUsersHandler(&mockUsersService{
			createClientFn: func(_ context.Context, displayName string, _ map[string]string) (domain.ClientCreated, error) {
				return domain.ClientCreated{ID: handlerTestClientID, DisplayName: displayName, Status: "active"}, nil
			},
		}),
		Readiness: &fakeReadinessChecker{err: nil},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/users", bytes.NewBufferString(`{"displayName":"logged-body"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var foundRequestBody bool
	for _, entry := range logs.All() {
		for _, field := range entry.Context {
			if field.Key == "request_body" {
				foundRequestBody = true
				assert.Contains(t, string(field.Interface.([]byte)), "logged-body")
			}
		}
	}
	assert.True(t, foundRequestBody, "non-secret routes should log request bodies")
}

func TestUsersHandler_RevokeAllSessions_Success(t *testing.T) {
	const revokedCount = 2
	svc := &mockUsersService{
		revokeAllSessionsFn: func(_ context.Context, clientID string) (domain.SessionsRevoked, error) {
			assert.Equal(t, handlerTestClientID, clientID)
			return domain.SessionsRevoked{ClientID: clientID, RevokedCount: revokedCount}, nil
		},
	}
	handler := NewUsersHandler(svc)

	req := httptest.NewRequest(http.MethodPost, "/api/users/"+handlerTestClientID+"/sessions/revoke-all", nil)
	req = withChiURLParam(req, "clientId", handlerTestClientID)
	rr := httptest.NewRecorder()
	handler.RevokeAllSessions(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	var resp domain.SessionsRevoked
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, handlerTestClientID, resp.ClientID)
	assert.Equal(t, revokedCount, resp.RevokedCount)
}

func TestUsersHandler_RevokeAllSessions_InvalidClientID(t *testing.T) {
	handler := NewUsersHandler(&mockUsersService{})

	req := httptest.NewRequest(http.MethodPost, "/api/users/not-a-uuid/sessions/revoke-all", nil)
	req = withChiURLParam(req, "clientId", "not-a-uuid")
	rr := httptest.NewRecorder()
	handler.RevokeAllSessions(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var errBody map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &errBody))
	assert.Equal(t, "validation_failed", errBody["error"])
}
