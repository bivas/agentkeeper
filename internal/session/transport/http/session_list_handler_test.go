package http

import (
	"context"
	"encoding/json"
	"errors"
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

func TestHandler_ListSessions_InvalidClientID(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&client_id=not-a-uuid"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_UnknownStatus(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&status=bogus"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_RepeatedStatusParams(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
			require.Equal(t, []domain.SessionStatus{
				domain.SessionStatusActive,
				domain.SessionStatusRevoked,
			}, filter.Statuses)
			return &domain.SessionPage{Sessions: nil, NextCursor: nil}, nil
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&status=active&status=revoked"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestHandler_ListSessions_CombinedFilters(t *testing.T) {
	clientID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	start := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
			require.NotNil(t, filter.ClientID)
			assert.Equal(t, clientID, *filter.ClientID)
			assert.Equal(t, []domain.SessionStatus{domain.SessionStatusActive, domain.SessionStatusExpired}, filter.Statuses)
			assert.Equal(t, start, filter.Start)
			assert.Equal(t, end, filter.End)
			assert.Equal(t, 25, filter.Limit)
			return &domain.SessionPage{Sessions: nil, NextCursor: nil}, nil
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z" +
		"&client_id=550e8400-e29b-41d4-a716-446655440000" +
		"&status=active&status=expired&limit=25"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestHandler_ListSessions_LimitZeroReturns400(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&limit=0"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListSessions_LimitAbsentDefaultsTo50(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
			assert.Equal(t, domain.DefaultPageSize, filter.Limit)
			return &domain.SessionPage{Sessions: nil, NextCursor: nil}, nil
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestHandler_ListSessions_StaleOrPastEndCursor(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
			require.NotNil(t, filter.Cursor)
			return &domain.SessionPage{Sessions: []*domain.Session{}, NextCursor: nil}, nil
		},
	}

	clientID := uuid.New()
	sessionID := uuid.New()
	cursorVal := &domain.SessionCursor{
		ClientID:  clientID,
		CreatedAt: time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC),
		ID:        sessionID,
	}
	encoded := encodeCursor(cursorVal)

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&cursor=" + encoded
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp listSessionsResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Empty(t, resp.Sessions)
	assert.Empty(t, resp.NextCursor)
}

func TestHandler_ListSessions_AggregatedParseErrors(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=not-a-date&end=also-not-a-date&limit=not-a-number&client_id=not-a-uuid"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)

	fieldNames := make(map[string]bool, len(resp.Details))
	for _, fe := range resp.Details {
		fieldNames[fe.Field] = true
	}
	assert.True(t, fieldNames["start"])
	assert.True(t, fieldNames["end"])
	assert.True(t, fieldNames["limit"])
	assert.True(t, fieldNames["client_id"])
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

func TestHandler_ListSessions_ServiceError(t *testing.T) {
	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return nil, errors.New("db connection lost")
		},
	}

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "internal_error", resp.Error)
}

func TestHandler_ListSessions_RevokedAtIncluded(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revokedAt := now.Add(30 * time.Minute)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return &domain.SessionPage{
				Sessions: []*domain.Session{{
					ID:             sessionID,
					ClientID:       clientID,
					Status:         domain.SessionStatusRevoked,
					CreatedAt:      now,
					ExpiresAt:      now.Add(time.Hour),
					LastActivityAt: now,
					RevokedAt:      &revokedAt,
				}},
				NextCursor: nil,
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
	require.NotNil(t, resp.Sessions[0].RevokedAt)
	_, parseErr := time.Parse(time.RFC3339, *resp.Sessions[0].RevokedAt)
	assert.NoError(t, parseErr, "revokedAt must be a valid RFC 3339 timestamp")
	assert.Equal(t, "revoked", resp.Sessions[0].Status)
}

func TestHandler_ListSessions_RotatedAtIncluded(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	rotatedAt := now

	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return &domain.SessionPage{
				Sessions: []*domain.Session{{
					ID:             sessionID,
					ClientID:       clientID,
					Status:         domain.SessionStatusActive,
					CreatedAt:      now,
					ExpiresAt:      now.Add(time.Hour),
					LastActivityAt: now,
					RotatedAt:      &rotatedAt,
				}},
				NextCursor: nil,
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
	require.NotNil(t, resp.Sessions[0].RotatedAt)
	_, parseErr := time.Parse(time.RFC3339, *resp.Sessions[0].RotatedAt)
	assert.NoError(t, parseErr, "rotatedAt must be a valid RFC 3339 timestamp")
}

func TestHandler_ListSessions_RotatedAtNullWhenUnset(t *testing.T) {
	sessionID := uuid.New()
	clientID := uuid.New()
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)

	h := newTestHandler()
	h.sessions = &mockSessionService{
		listFn: func(_ context.Context, _ domain.SessionFilter) (*domain.SessionPage, error) {
			return &domain.SessionPage{
				Sessions: []*domain.Session{{
					ID:             sessionID,
					ClientID:       clientID,
					Status:         domain.SessionStatusActive,
					CreatedAt:      now,
					ExpiresAt:      now.Add(time.Hour),
					LastActivityAt: now,
				}},
				NextCursor: nil,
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
	assert.Nil(t, resp.Sessions[0].RotatedAt)
}

func TestHandler_ListSessions_MixedValidInvalidStatuses(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&status=active&status=bogus"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)

	hasStatusField := false
	for _, d := range resp.Details {
		if d.Field == "status" {
			hasStatusField = true
		}
	}
	assert.True(t, hasStatusField, "error details should include 'status' field")
}

func TestHandler_ListSessions_LimitTooHighReturns400(t *testing.T) {
	h := newTestHandler()

	url := "/v1/sessions?start=2026-06-14T00:00:00Z&end=2026-06-21T00:00:00Z&limit=201"
	req := httptest.NewRequest(http.MethodGet, url, nil)
	rr := httptest.NewRecorder()
	listSessionsRouter(h).ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)

	hasLimitField := false
	for _, d := range resp.Details {
		if d.Field == "limit" {
			hasLimitField = true
		}
	}
	assert.True(t, hasLimitField, "error details should include 'limit' field")
}
