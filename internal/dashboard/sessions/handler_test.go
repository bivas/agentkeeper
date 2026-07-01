package sessions

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newHandlerRouter(svc *Service) http.Handler {
	r := chi.NewRouter()
	RegisterRoutes(r, svc)
	return r
}

func TestGroupedSessionsHandler_Success(t *testing.T) {
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{
		names: map[uuid.UUID]string{clientID: "billing"},
	})
	router := newHandlerRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?limit=10", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var page GroupedSessionsPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page))
	require.Len(t, page.Groups, 1)
	assert.Equal(t, "billing", page.Groups[0].ClientName)
}

func TestGroupedSessionsHandler_FlatReadMode(t *testing.T) {
	clientID := "00000000-0000-0000-0000-000000000001"
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{SessionID: "s1", ClientID: clientID, Status: "active", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	router := newHandlerRouter(testService(lister, &fakeClientNamer{}))

	req := httptest.NewRequest(http.MethodGet, "/api/sessions?client_id="+clientID+"&group=false", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var page ClientSessionsPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page))
	require.Len(t, page.Sessions, 1)
	assert.Equal(t, "s1", page.Sessions[0].SessionID)
}

func TestGroupedSessionsHandler_ValidationErrors(t *testing.T) {
	router := newHandlerRouter(testService(&fakeSessionLister{pages: map[string]DownstreamPage{}}, &fakeClientNamer{}))

	tests := []struct {
		name string
		path string
	}{
		{name: "bad_limit", path: "/api/sessions?limit=not-int"},
		{name: "flat_bad_client_id", path: "/api/sessions?client_id=not-a-uuid&group=false"},
		{name: "grouped_end_before_start", path: "/api/sessions?start=" + fixedNow().Format(time.RFC3339) + "&end=" + fixedNow().Add(-time.Hour).Format(time.RFC3339)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			require.Equal(t, http.StatusBadRequest, rec.Code)

			var body errorResponse
			require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
			assert.Equal(t, "validation_failed", body.Error)
			require.NotEmpty(t, body.Details)
		})
	}
}

func TestRevokeSessionHandler_Outcomes(t *testing.T) {
	sessionID := uuid.New()

	t.Run("success", func(t *testing.T) {
		revoker := &fakeSessionRevoker{
			outcome: RevokeOutcome{
				SessionID: sessionID.String(),
				Status:    "revoked",
				Outcome:   RevokeResultSuccess,
			},
		}
		router := newHandlerRouter(testRevokeService(revoker, &recordingAuditor{}))

		req := httptest.NewRequest(http.MethodDelete, "/api/sessions/"+sessionID.String(), nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		var body RevokeResponse
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		assert.Equal(t, sessionID.String(), body.SessionID)
	})

	t.Run("not_found", func(t *testing.T) {
		revoker := &fakeSessionRevoker{
			outcome: RevokeOutcome{Outcome: RevokeResultNotFound},
		}
		router := newHandlerRouter(testRevokeService(revoker, &recordingAuditor{}))

		req := httptest.NewRequest(http.MethodDelete, "/api/sessions/"+sessionID.String(), nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("invalid_session_id", func(t *testing.T) {
		router := newHandlerRouter(testRevokeService(&fakeSessionRevoker{}, &recordingAuditor{}))
		req := httptest.NewRequest(http.MethodDelete, "/api/sessions/not-a-uuid", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestWriteHandlerError_InternalFallback(t *testing.T) {
	rec := httptest.NewRecorder()
	writeHandlerError(rec, assert.AnError)
	require.Equal(t, http.StatusInternalServerError, rec.Code)

	var body errorResponse
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Equal(t, "internal_error", body.Error)
}
