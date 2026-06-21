package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

func listSessionsRouter(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/v1/sessions", h.ListSessions)
	return r
}

func TestHandler_ListSessions_ValidWindow(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	nextCursor := &domain.SessionCursor{
		ClientID:  clientID,
		CreatedAt: now,
		ID:        sessionID,
	}

	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
			assert.Equal(t, domain.DefaultPageSize, filter.Limit)
			return &domain.SessionPage{
				Sessions: []*domain.Session{{
					ID:             sessionID,
					ClientID:       clientID,
					Status:         domain.SessionStatusActive,
					CreatedAt:      now,
					ExpiresAt:      now.Add(time.Hour),
					LastActivityAt: now,
				}},
				NextCursor: nextCursor,
			}, nil
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp listSessionsResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	require.Len(t, resp.Sessions, 1)
	assert.Equal(t, sessionID.String(), resp.Sessions[0].SessionID)
	assert.Equal(t, clientID.String(), resp.Sessions[0].ClientID)
	assert.Equal(t, "active", resp.Sessions[0].Status)
	assert.NotEmpty(t, resp.NextCursor)
}

func TestHandler_ListSessions_MissingStartEnd(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/sessions", nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_WindowExceeds7Days(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-01T00:00:00Z&end=2026-06-21T00:00:00Z"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_MalformedCursor(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&cursor=not-a-valid-cursor"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_NoMatches(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return &domain.SessionPage{Sessions: nil, NextCursor: nil}, nil
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp listSessionsResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Empty(t, resp.Sessions)
	assert.Empty(t, resp.NextCursor)
}
