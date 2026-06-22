package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestMeHandler_WithNameAndEmail(t *testing.T) {
	handler := MeHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req = req.WithContext(operator.WithIdentity(req.Context(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	}))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "Alice Operator", body["name"])
	assert.Equal(t, "alice@example.com", body["email"])
}

func TestMeHandler_NameOnly(t *testing.T) {
	handler := MeHandler()

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req = req.WithContext(operator.WithIdentity(req.Context(), operator.Identity{
		Name: "Bob",
	}))
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "Bob", body["name"])
	assert.Equal(t, "", body["email"])
}

type fakeRoleCatalog struct {
	roles []dashboardadmin.Role
	err   error
}

func (f *fakeRoleCatalog) ListRoles(_ context.Context) ([]dashboardadmin.Role, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.roles, nil
}

func TestRolesHandler_Success_FaithfulMirror(t *testing.T) {
	catalog := &fakeRoleCatalog{
		roles: []dashboardadmin.Role{
			{ID: "role-2", Name: "viewer", CreatedAt: "2026-06-02T11:30:00Z"},
			{ID: "role-1", Name: "admin", CreatedAt: "2026-06-01T10:00:00Z"},
		},
	}
	handler := RolesHandler(catalog)

	req := httptest.NewRequest(http.MethodGet, "/api/roles", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "application/json; charset=utf-8", rr.Header().Get("Content-Type"))

	var body struct {
		Roles []dashboardadmin.Role `json:"roles"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Len(t, body.Roles, 2)
	assert.Equal(t, "role-2", body.Roles[0].ID)
	assert.Equal(t, "viewer", body.Roles[0].Name)
	assert.Equal(t, "2026-06-02T11:30:00Z", body.Roles[0].CreatedAt)
	assert.Equal(t, "role-1", body.Roles[1].ID)
	assert.Equal(t, "admin", body.Roles[1].Name)
	assert.Equal(t, "2026-06-01T10:00:00Z", body.Roles[1].CreatedAt)
}

func TestRolesHandler_UpstreamError_502Envelope(t *testing.T) {
	catalog := &fakeRoleCatalog{err: assert.AnError}
	handler := RolesHandler(catalog)

	req := httptest.NewRequest(http.MethodGet, "/api/roles", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusBadGateway, rr.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	assert.Equal(t, "upstream_unavailable", body["error"])
	assert.Equal(t, "role catalog is temporarily unavailable", body["message"])
}
