package sessions

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

func TestRegisterRoutes_NilServiceIsNoOp(t *testing.T) {
	r := chi.NewRouter()
	RegisterRoutes(r, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestRegisterRoutes_MountsHandlers(t *testing.T) {
	lister := &fakeSessionLister{pages: map[string]DownstreamPage{"__start__": {}}}
	r := chi.NewRouter()
	RegisterRoutes(r, testService(lister, &fakeClientNamer{}))

	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
}
