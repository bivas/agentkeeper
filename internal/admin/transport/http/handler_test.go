package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func newTestHandler() *Handler {
	return &Handler{
		clients: &mockClientService{},
		roles:   &mockRoleService{},
		authz:   &mockAuthorizationService{},
		pinger:  &mockDBPinger{},
		logger:  zap.NewNop(),
	}
}

func withChiURLParam(r *http.Request, key, value string) *http.Request {
	rctx, _ := r.Context().Value(chi.RouteCtxKey).(*chi.Context)
	if rctx == nil {
		rctx = chi.NewRouteContext()
	}
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// --- T037: Client handler tests ---

func TestHandler_CreateClient_Success(t *testing.T) {
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.clients = &mockClientService{
		createFn: func(_ context.Context, req domain.CreateClientRequest) (*domain.Client, error) {
			return &domain.Client{
				ID:          clientID,
				DisplayName: req.DisplayName,
				Status:      domain.ClientStatusActive,
				Metadata:    req.Metadata,
				CreatedAt:   now,
				UpdatedAt:   now,
			}, nil
		},
	}

	body := `{"displayName":"test-agent","metadata":{"team":"platform"}}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CreateClient(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["id"])
	assert.Equal(t, "test-agent", resp["displayName"])
	assert.Equal(t, "active", resp["status"])
}

func TestHandler_CreateClient_ValidationError(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		createFn: func(_ context.Context, _ domain.CreateClientRequest) (*domain.Client, error) {
			return nil, domain.NewValidationError(domain.FieldError{Field: "displayName", Message: "must not be empty"})
		},
	}

	body := `{"displayName":""}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CreateClient(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "displayName", resp.Details[0].Field)
}

func TestHandler_CreateClient_Conflict(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		createFn: func(_ context.Context, _ domain.CreateClientRequest) (*domain.Client, error) {
			return nil, fmt.Errorf("%w: display name %q already exists", domain.ErrConflict, "dup-agent")
		},
	}

	body := `{"displayName":"dup-agent"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CreateClient(rr, req)

	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestHandler_CreateClient_InvalidJSON(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/clients", bytes.NewBufferString(`{bad`))
	rr := httptest.NewRecorder()

	h.CreateClient(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_GetClient_Success(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	ruleID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.clients = &mockClientService{
		getFn: func(_ context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
			return &domain.ClientProfile{
				Client: domain.Client{
					ID:          id,
					DisplayName: "agent-1",
					Status:      domain.ClientStatusActive,
					Metadata:    map[string]string{"team": "platform"},
					CreatedAt:   now,
					UpdatedAt:   now,
				},
				Roles: []domain.Role{
					{ID: roleID, Name: "reader", CreatedAt: now},
				},
				PathRules: []domain.PathRule{
					{ID: ruleID, ClientID: id, Pattern: "payments/*", PatternType: domain.PatternTypePrefixWildcard, Effect: "allow", CreatedAt: now},
				},
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients/"+clientID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GetClient(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, clientID.String(), resp["id"])
	assert.Equal(t, "agent-1", resp["displayName"])
	roles := resp["roles"].([]any)
	require.Len(t, roles, 1)
	pathRules := resp["pathRules"].([]any)
	require.Len(t, pathRules, 1)
}

func TestHandler_GetClient_NotFound(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		getFn: func(_ context.Context, _ uuid.UUID) (*domain.ClientProfile, error) {
			return nil, domain.ErrNotFound
		},
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodGet, "/v1/clients/"+id.String(), nil)
	req = withChiURLParam(req, "clientId", id.String())
	rr := httptest.NewRecorder()

	h.GetClient(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestHandler_GetClient_InvalidUUID(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodGet, "/v1/clients/not-a-uuid", nil)
	req = withChiURLParam(req, "clientId", "not-a-uuid")
	rr := httptest.NewRecorder()

	h.GetClient(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_DeleteClient_Success(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error {
			return nil
		},
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+id.String(), nil)
	req = withChiURLParam(req, "clientId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteClient(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
}

func TestHandler_DeleteClient_NotFound(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error {
			return domain.ErrNotFound
		},
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+id.String(), nil)
	req = withChiURLParam(req, "clientId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteClient(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestHandler_DeleteClient_NotActive(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error {
			return fmt.Errorf("%w: client status is %q", domain.ErrClientNotActive, "deleted")
		},
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+id.String(), nil)
	req = withChiURLParam(req, "clientId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteClient(rr, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

// --- T039: Role handler tests ---

func TestHandler_CreateRole_Success(t *testing.T) {
	roleID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.roles = &mockRoleService{
		createFn: func(_ context.Context, req domain.CreateRoleRequest) (*domain.Role, error) {
			return &domain.Role{ID: roleID, Name: req.Name, CreatedAt: now}, nil
		},
	}

	body := `{"name":"deployer"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/roles", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CreateRole(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, roleID.String(), resp["id"])
	assert.Equal(t, "deployer", resp["name"])
}

func TestHandler_CreateRole_Conflict(t *testing.T) {
	h := newTestHandler()
	h.roles = &mockRoleService{
		createFn: func(_ context.Context, _ domain.CreateRoleRequest) (*domain.Role, error) {
			return nil, fmt.Errorf("%w: role %q already exists", domain.ErrConflict, "reader")
		},
	}

	body := `{"name":"reader"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/roles", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CreateRole(rr, req)

	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestHandler_CreateRole_InvalidJSON(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/roles", bytes.NewBufferString(`{bad`))
	rr := httptest.NewRecorder()

	h.CreateRole(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_ListRoles_Success(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.roles = &mockRoleService{
		listFn: func(_ context.Context) ([]domain.Role, error) {
			return []domain.Role{
				{ID: uuid.New(), Name: "reader", CreatedAt: now},
				{ID: uuid.New(), Name: "writer", CreatedAt: now},
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/roles", nil)
	rr := httptest.NewRecorder()

	h.ListRoles(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	roles := resp["roles"].([]any)
	assert.Len(t, roles, 2)
}

func TestHandler_ListRoles_Empty(t *testing.T) {
	h := newTestHandler()
	h.roles = &mockRoleService{
		listFn: func(_ context.Context) ([]domain.Role, error) {
			return []domain.Role{}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/roles", nil)
	rr := httptest.NewRecorder()

	h.ListRoles(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	roles := resp["roles"].([]any)
	assert.Len(t, roles, 0)
}

func TestHandler_DeleteRole_Success(t *testing.T) {
	h := newTestHandler()
	h.roles = &mockRoleService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error { return nil },
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/roles/"+id.String(), nil)
	req = withChiURLParam(req, "roleId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteRole(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
}

func TestHandler_DeleteRole_NotFound(t *testing.T) {
	h := newTestHandler()
	h.roles = &mockRoleService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error { return domain.ErrNotFound },
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/roles/"+id.String(), nil)
	req = withChiURLParam(req, "roleId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteRole(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestHandler_DeleteRole_Conflict(t *testing.T) {
	h := newTestHandler()
	h.roles = &mockRoleService{
		deleteFn: func(_ context.Context, _ uuid.UUID) error {
			return fmt.Errorf("%w: role is assigned to 3 client(s)", domain.ErrConflict)
		},
	}

	id := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/roles/"+id.String(), nil)
	req = withChiURLParam(req, "roleId", id.String())
	rr := httptest.NewRecorder()

	h.DeleteRole(rr, req)

	assert.Equal(t, http.StatusConflict, rr.Code)
}

// --- T041: Role assignment handler tests ---

func TestHandler_AssignRole_Success(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		assignRoleFn: func(_ context.Context, _, _ uuid.UUID, _ string) error { return nil },
	}

	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"operator-001"}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestHandler_AssignRole_ClientNotActive(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		assignRoleFn: func(_ context.Context, _, _ uuid.UUID, _ string) error {
			return fmt.Errorf("%w: client status is %q", domain.ErrClientNotActive, "deleted")
		},
	}

	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"op"}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestHandler_AssignRole_NotFound(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		assignRoleFn: func(_ context.Context, _, _ uuid.UUID, _ string) error {
			return domain.ErrNotFound
		},
	}

	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"op"}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

func TestHandler_AssignRole_InvalidJSON(t *testing.T) {
	h := newTestHandler()

	clientID := uuid.New()
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(`{bad`))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_RevokeRole_Success(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		revokeRoleFn: func(_ context.Context, _, _ uuid.UUID) error { return nil },
	}

	clientID := uuid.New()
	roleID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+clientID.String()+"/roles/"+roleID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	req = withChiURLParam(req, "roleId", roleID.String())
	rr := httptest.NewRecorder()

	h.RevokeRole(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
}

func TestHandler_RevokeRole_NotFound(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		revokeRoleFn: func(_ context.Context, _, _ uuid.UUID) error { return domain.ErrNotFound },
	}

	clientID := uuid.New()
	roleID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+clientID.String()+"/roles/"+roleID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	req = withChiURLParam(req, "roleId", roleID.String())
	rr := httptest.NewRecorder()

	h.RevokeRole(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// --- T043: Path rule handler tests ---

func TestHandler_GrantPathRule_Success(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.clients = &mockClientService{
		grantPathFn: func(_ context.Context, req domain.GrantPathRuleRequest) (*domain.PathRule, error) {
			return &domain.PathRule{
				ID:          ruleID,
				ClientID:    req.ClientID,
				Pattern:     req.Pattern,
				PatternType: domain.DerivePatternType(req.Pattern),
				Effect:      "allow",
				CreatedAt:   now,
			}, nil
		},
	}

	body := `{"pattern":"payments/db-password","createdBy":"operator-001"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusCreated, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, ruleID.String(), resp["id"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, "payments/db-password", resp["pattern"])
	assert.Equal(t, "exact", resp["patternType"])
}

func TestHandler_GrantPathRule_ClientNotActive(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		grantPathFn: func(_ context.Context, _ domain.GrantPathRuleRequest) (*domain.PathRule, error) {
			return nil, fmt.Errorf("%w: client status is %q", domain.ErrClientNotActive, "deleted")
		},
	}

	clientID := uuid.New()
	body := `{"pattern":"payments/*","createdBy":"op"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusUnprocessableEntity, rr.Code)
}

func TestHandler_GrantPathRule_Conflict(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		grantPathFn: func(_ context.Context, _ domain.GrantPathRuleRequest) (*domain.PathRule, error) {
			return nil, fmt.Errorf("%w: duplicate path rule", domain.ErrConflict)
		},
	}

	clientID := uuid.New()
	body := `{"pattern":"payments/*","createdBy":"op"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusConflict, rr.Code)
}

func TestHandler_RevokePathRule_Success(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()

	h := newTestHandler()
	h.clients = &mockClientService{
		revokePathFn: func(_ context.Context, gotClientID, gotRuleID uuid.UUID) error {
			assert.Equal(t, clientID, gotClientID, "handler must pass clientId to service")
			assert.Equal(t, ruleID, gotRuleID)
			return nil
		},
	}

	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+clientID.String()+"/path-rules/"+ruleID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	req = withChiURLParam(req, "ruleId", ruleID.String())
	rr := httptest.NewRecorder()

	h.RevokePathRule(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
}

func TestHandler_RevokePathRule_NotFound(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		revokePathFn: func(_ context.Context, _, _ uuid.UUID) error { return domain.ErrNotFound },
	}

	clientID := uuid.New()
	ruleID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+clientID.String()+"/path-rules/"+ruleID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	req = withChiURLParam(req, "ruleId", ruleID.String())
	rr := httptest.NewRecorder()

	h.RevokePathRule(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// --- T082: Cross-client revocation test at handler level ---

func TestHandler_RevokePathRule_CrossClient_Returns404(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		revokePathFn: func(_ context.Context, _, _ uuid.UUID) error {
			return domain.ErrNotFound
		},
	}

	clientID := uuid.New()
	ruleID := uuid.New()
	req := httptest.NewRequest(http.MethodDelete, "/v1/clients/"+clientID.String()+"/path-rules/"+ruleID.String(), nil)
	req = withChiURLParam(req, "clientId", clientID.String())
	req = withChiURLParam(req, "ruleId", ruleID.String())
	rr := httptest.NewRecorder()

	h.RevokePathRule(rr, req)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// --- T119: Actor identity validation tests ---

func TestHandler_AssignRole_EmptyAssignedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		assignRoleFn: func(_ context.Context, _, _ uuid.UUID, _ string) error { return nil },
	}

	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":""}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "assignedBy", resp.Details[0].Field)
}

func TestHandler_GrantPathRule_EmptyCreatedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		grantPathFn: func(_ context.Context, _ domain.GrantPathRuleRequest) (*domain.PathRule, error) {
			return nil, nil
		},
	}

	clientID := uuid.New()
	body := `{"pattern":"payments/db-password","createdBy":""}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "createdBy", resp.Details[0].Field)
}

// --- T154: Actor field length and character validation ---

func TestHandler_AssignRole_LongAssignedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	clientID := uuid.New()
	roleID := uuid.New()
	longAssignedBy := strings.Repeat("a", 257)
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"%s"}`, roleID, longAssignedBy)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "assignedBy", resp.Details[0].Field)
}

func TestHandler_AssignRole_ControlCharsAssignedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"op\ninjected"}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_GrantPathRule_LongCreatedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	clientID := uuid.New()
	longCreatedBy := strings.Repeat("a", 257)
	body := fmt.Sprintf(`{"pattern":"payments/*","createdBy":"%s"}`, longCreatedBy)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
	require.Len(t, resp.Details, 1)
	assert.Equal(t, "createdBy", resp.Details[0].Field)
}

func TestHandler_GrantPathRule_ControlCharsCreatedBy_Returns400(t *testing.T) {
	h := newTestHandler()
	clientID := uuid.New()
	body := `{"pattern":"payments/*","createdBy":"op\x00evil"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/path-rules", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.GrantPathRule(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestHandler_AssignRole_ValidAssignedBy_Accepted(t *testing.T) {
	h := newTestHandler()
	h.clients = &mockClientService{
		assignRoleFn: func(_ context.Context, _, _ uuid.UUID, _ string) error { return nil },
	}

	clientID := uuid.New()
	roleID := uuid.New()
	body := fmt.Sprintf(`{"roleId":"%s","assignedBy":"valid-operator-256chars"}`, roleID)
	req := httptest.NewRequest(http.MethodPost, "/v1/clients/"+clientID.String()+"/roles", bytes.NewBufferString(body))
	req = withChiURLParam(req, "clientId", clientID.String())
	rr := httptest.NewRecorder()

	h.AssignRole(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

// --- T045: Authorization handler tests ---

func TestHandler_CheckAuthorization_Allowed(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()

	h := newTestHandler()
	h.authz = &mockAuthorizationService{
		checkFn: func(_ context.Context, _ uuid.UUID, _ string) (*domain.AuthorizationResult, error) {
			return &domain.AuthorizationResult{
				Allowed: true,
				MatchedRule: &domain.PathRule{
					ID:          ruleID,
					Pattern:     "payments/db-password",
					PatternType: domain.PatternTypeExact,
					Effect:      "allow",
				},
			}, nil
		},
	}

	body := fmt.Sprintf(`{"clientId":"%s","path":"payments/db-password"}`, clientID)
	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, true, resp["allowed"])
	assert.Equal(t, clientID.String(), resp["clientId"])
	assert.Equal(t, "payments/db-password", resp["path"])
	assert.NotNil(t, resp["matchedRule"])
}

func TestHandler_CheckAuthorization_Denied_NoRule(t *testing.T) {
	clientID := uuid.New()

	h := newTestHandler()
	h.authz = &mockAuthorizationService{
		checkFn: func(_ context.Context, _ uuid.UUID, _ string) (*domain.AuthorizationResult, error) {
			return &domain.AuthorizationResult{
				Allowed:      false,
				DenialReason: "no matching rule",
			}, nil
		},
	}

	body := fmt.Sprintf(`{"clientId":"%s","path":"secret/unknown"}`, clientID)
	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["allowed"])
	assert.Contains(t, resp["reason"], "no matching rule")
}

func TestHandler_CheckAuthorization_Denied_ClientNotActive(t *testing.T) {
	clientID := uuid.New()

	h := newTestHandler()
	h.authz = &mockAuthorizationService{
		checkFn: func(_ context.Context, _ uuid.UUID, _ string) (*domain.AuthorizationResult, error) {
			return &domain.AuthorizationResult{
				Allowed:      false,
				DenialReason: "client not active",
			}, nil
		},
	}

	body := fmt.Sprintf(`{"clientId":"%s","path":"payments/db-password"}`, clientID)
	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["allowed"])
	assert.Equal(t, "client not active", resp["reason"])
}

func TestHandler_CheckAuthorization_Denied_ClientNotFound(t *testing.T) {
	clientID := uuid.New()

	h := newTestHandler()
	h.authz = &mockAuthorizationService{
		checkFn: func(_ context.Context, _ uuid.UUID, _ string) (*domain.AuthorizationResult, error) {
			return &domain.AuthorizationResult{
				Allowed:      false,
				DenialReason: "client not found",
			}, nil
		},
	}

	body := fmt.Sprintf(`{"clientId":"%s","path":"payments/db-password"}`, clientID)
	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, false, resp["allowed"])
	assert.Equal(t, "client not found", resp["reason"])
}

func TestHandler_CheckAuthorization_InvalidJSON(t *testing.T) {
	h := newTestHandler()

	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(`{bad`))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// --- US1: ListClients handler tests (T009) ---

type listClientsTestResp struct {
	Clients    []clientProfileResponse `json:"clients"`
	NextCursor string                  `json:"nextCursor"`
}

func sampleClientProfile(id uuid.UUID, name string, now time.Time) domain.ClientProfile {
	roleID := uuid.New()
	ruleID := uuid.New()
	return domain.ClientProfile{
		Client: domain.Client{
			ID:          id,
			DisplayName: name,
			Status:      domain.ClientStatusActive,
			Metadata:    map[string]string{"team": "platform"},
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		Roles: []domain.Role{
			{ID: roleID, Name: "reader", CreatedAt: now},
		},
		PathRules: []domain.PathRule{
			{ID: ruleID, ClientID: id, Pattern: "secrets/*", PatternType: domain.PatternTypePrefixWildcard, Effect: "allow", CreatedAt: now},
		},
	}
}

func TestHandler_ListClients_DefaultPageSize(t *testing.T) {
	h := newTestHandler()
	var gotPageSize int
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotPageSize = q.PageSize
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, 50, gotPageSize)
}

func TestHandler_ListClients_ItemShape(t *testing.T) {
	clientID := uuid.New()
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, _ domain.ListClientsQuery) (*domain.ClientPage, error) {
			return &domain.ClientPage{
				Clients: []domain.ClientProfile{sampleClientProfile(clientID, "agent-1", now)},
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp listClientsTestResp
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	require.Len(t, resp.Clients, 1)

	item := resp.Clients[0]
	assert.Equal(t, clientID.String(), item.ID)
	assert.Equal(t, "agent-1", item.DisplayName)
	assert.Equal(t, "active", item.Status)
	assert.Equal(t, "platform", item.Metadata["team"])
	require.Len(t, item.Roles, 1)
	assert.NotEmpty(t, item.Roles[0].ID)
	assert.Equal(t, "reader", item.Roles[0].Name)
	require.Len(t, item.PathRules, 1)
	assert.Equal(t, clientID.String(), item.PathRules[0].ClientID)
	assert.Equal(t, "secrets/*", item.PathRules[0].Pattern)
	assert.Equal(t, "prefix_wildcard", item.PathRules[0].PatternType)
	assert.Equal(t, "allow", item.PathRules[0].Effect)
}

func TestHandler_ListClients_NextCursorWhenMoreRows(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	next := &domain.ClientCursor{CreatedAt: now, ID: uuid.New()}

	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, _ domain.ListClientsQuery) (*domain.ClientPage, error) {
			return &domain.ClientPage{
				Clients:    []domain.ClientProfile{sampleClientProfile(uuid.New(), "a", now)},
				NextCursor: next,
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?pageSize=1", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp listClientsTestResp
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.NextCursor)
	assert.Equal(t, encodeCursor(*next), resp.NextCursor)
}

func TestHandler_ListClients_NextCursorEmptyOnLastPage(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, _ domain.ListClientsQuery) (*domain.ClientPage, error) {
			return &domain.ClientPage{
				Clients:    []domain.ClientProfile{sampleClientProfile(uuid.New(), "last", now)},
				NextCursor: nil,
			}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	_, hasCursor := resp["nextCursor"]
	assert.False(t, hasCursor)
}

func TestHandler_ListClients_StaleCursorReturnsEmptyPage(t *testing.T) {
	stale := domain.ClientCursor{CreatedAt: time.Now().UTC(), ID: uuid.New()}
	token := encodeCursor(stale)

	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			require.NotNil(t, q.Cursor)
			assert.Equal(t, stale.ID, q.Cursor.ID)
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?cursor="+token, nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	clients := resp["clients"].([]any)
	assert.Len(t, clients, 0)
	_, hasCursor := resp["nextCursor"]
	assert.False(t, hasCursor)
}

func TestHandler_ListClients_OffsetMode(t *testing.T) {
	h := newTestHandler()
	var gotOffset *int
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotOffset = q.Offset
			assert.Nil(t, q.Cursor)
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?offset=10", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.NotNil(t, gotOffset)
	assert.Equal(t, 10, *gotOffset)
}

func TestHandler_ListClients_OversizedPageSizeCapped(t *testing.T) {
	h := newTestHandler()
	var gotPageSize int
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotPageSize = q.PageSize
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?pageSize=500", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, 200, gotPageSize)
}

func TestHandler_ListClients_InvalidCursorReturns400(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/clients?cursor=not-valid", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListClients_InvalidPageSizeReturns400(t *testing.T) {
	h := newTestHandler()

	for _, query := range []string{"pageSize=abc", "pageSize=0"} {
		t.Run(query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/clients?"+query, nil)
			rr := httptest.NewRecorder()
			h.ListClients(rr, req)
			assert.Equal(t, http.StatusBadRequest, rr.Code)
		})
	}
}

func TestHandler_ListClients_InvalidOffsetReturns400(t *testing.T) {
	h := newTestHandler()

	for _, query := range []string{"offset=abc", "offset=-1"} {
		t.Run(query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/clients?"+query, nil)
			rr := httptest.NewRecorder()
			h.ListClients(rr, req)
			assert.Equal(t, http.StatusBadRequest, rr.Code)
		})
	}
}

func TestHandler_ListClients_CursorAndOffsetBothSuppliedReturns400(t *testing.T) {
	token := encodeCursor(domain.ClientCursor{CreatedAt: time.Now().UTC(), ID: uuid.New()})
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/clients?cursor="+token+"&offset=0", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

// --- US2: ListClients status filter handler tests (T015) ---

func TestHandler_ListClients_StatusFilterMultiple(t *testing.T) {
	h := newTestHandler()
	var gotStatuses []domain.ClientStatus
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotStatuses = q.Statuses
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?status=active&status=suspended", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	require.Len(t, gotStatuses, 2)
	assert.Equal(t, domain.ClientStatusActive, gotStatuses[0])
	assert.Equal(t, domain.ClientStatusSuspended, gotStatuses[1])
}

func TestHandler_ListClients_InvalidStatusReturns400(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/v1/clients?status=invalid", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
	var resp errorResponse
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &resp))
	assert.Equal(t, "validation_failed", resp.Error)
}

func TestHandler_ListClients_NoStatusFilter(t *testing.T) {
	h := newTestHandler()
	var gotStatuses []domain.ClientStatus
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotStatuses = q.Statuses
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, gotStatuses)
}

// --- US3: ListClients name search handler tests (T020) ---

func TestHandler_ListClients_NameQueryPopulated(t *testing.T) {
	h := newTestHandler()
	var gotNameQuery string
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotNameQuery = q.NameQuery
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?name=foo", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "foo", gotNameQuery)
}

func TestHandler_ListClients_NoNameFilter(t *testing.T) {
	h := newTestHandler()
	var gotNameQuery string
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			gotNameQuery = q.NameQuery
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	for _, query := range []string{"/v1/clients", "/v1/clients?name="} {
		t.Run(query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, query, nil)
			rr := httptest.NewRecorder()
			h.ListClients(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Empty(t, gotNameQuery)
		})
	}
}

func TestHandler_ListClients_SortParamsForwarded(t *testing.T) {
	var captured domain.ListClientsQuery
	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			captured = q
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?sortBy=displayName&sortDir=desc", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "displayName", captured.SortBy)
	assert.Equal(t, "desc", captured.SortDir)
}

func TestHandler_ListClients_InvalidSortByIgnored(t *testing.T) {
	var captured domain.ListClientsQuery
	h := newTestHandler()
	h.clients = &mockClientService{
		ListFunc: func(_ context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
			captured = q
			return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/clients?sortBy=evil", nil)
	rr := httptest.NewRecorder()
	h.ListClients(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, captured.SortBy)
}

func TestHandler_CheckAuthorization_ServiceError(t *testing.T) {
	h := newTestHandler()
	h.authz = &mockAuthorizationService{
		checkFn: func(_ context.Context, _ uuid.UUID, _ string) (*domain.AuthorizationResult, error) {
			return nil, fmt.Errorf("database connection lost")
		},
	}

	body := fmt.Sprintf(`{"clientId":"%s","path":"payments/db-password"}`, uuid.New())
	req := httptest.NewRequest(http.MethodPost, "/v1/authorize", bytes.NewBufferString(body))
	rr := httptest.NewRecorder()

	h.CheckAuthorization(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
}
