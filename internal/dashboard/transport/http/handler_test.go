package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
