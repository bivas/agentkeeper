package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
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
