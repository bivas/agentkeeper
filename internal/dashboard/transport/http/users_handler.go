package http

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
)

const (
	defaultUsersListPageSize = 50
	maxUsersListPageSize     = 200
)

var validClientStatuses = map[string]struct{}{
	"active":    {},
	"suspended": {},
	"deleted":   {},
}

// UsersService is the application seam consumed by Users HTTP handlers.
type UsersService interface {
	ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
	GetClientDetail(ctx context.Context, clientID string) (domain.ClientDetail, error)
	CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error)
	DeleteClient(ctx context.Context, clientID string) error
	AssignRole(ctx context.Context, clientID, roleID string) (domain.RoleAssignment, error)
	RevokeRole(ctx context.Context, clientID, roleID string) error
	GrantPathRule(ctx context.Context, clientID, pattern string) (domain.PathRuleCreated, error)
	RevokePathRule(ctx context.Context, clientID, ruleID string) error
	CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.APIKeyCreated, error)
	RevokeAPIKey(ctx context.Context, keyID string) error
	CreateCredential(ctx context.Context, clientID string) (domain.CredentialCreated, error)
	RevokeAllSessions(ctx context.Context, clientID string) (domain.SessionsRevoked, error)
}

// UsersHandler serves /api/users/* routes.
type UsersHandler struct {
	svc UsersService
}

// NewUsersHandler constructs a UsersHandler backed by the given service.
func NewUsersHandler(svc UsersService) *UsersHandler {
	return &UsersHandler{svc: svc}
}

type listClientsHTTPResponse struct {
	Clients    []domain.ClientSummary `json:"clients"`
	NextCursor string                 `json:"nextCursor"`
}

// ListClients handles GET /api/users.
func (h *UsersHandler) ListClients(w http.ResponseWriter, r *http.Request) {
	q, err := parseListClientsQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", err.Error())
		return
	}

	page, err := h.svc.ListClients(r.Context(), q)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	if page.Clients == nil {
		page.Clients = []domain.ClientSummary{}
	}

	writeJSON(w, http.StatusOK, listClientsHTTPResponse{
		Clients:    page.Clients,
		NextCursor: page.NextCursor,
	})
}

func parseListClientsQuery(r *http.Request) (domain.ListClientsQuery, error) {
	q := r.URL.Query()

	cursorParam, hasCursor := q["cursor"]
	offsetParam, hasOffset := q["offset"]
	if hasCursor && len(cursorParam) > 0 && cursorParam[0] != "" && hasOffset && len(offsetParam) > 0 {
		return domain.ListClientsQuery{}, errValidation("cursor and offset are mutually exclusive")
	}

	pageSize := defaultUsersListPageSize
	if ps := q.Get("pageSize"); ps != "" {
		n, err := strconv.Atoi(ps)
		if err != nil || n < 1 {
			return domain.ListClientsQuery{}, errValidation("invalid pageSize")
		}
		if n > maxUsersListPageSize {
			n = maxUsersListPageSize
		}
		pageSize = n
	}

	listQuery := domain.ListClientsQuery{PageSize: pageSize}

	if hasCursor && len(cursorParam) > 0 && cursorParam[0] != "" {
		listQuery.Cursor = cursorParam[0]
	} else if hasOffset && len(offsetParam) > 0 {
		offset, err := strconv.Atoi(offsetParam[0])
		if err != nil || offset < 0 {
			return domain.ListClientsQuery{}, errValidation("invalid offset")
		}
		listQuery.Offset = &offset
	}

	if statusParams := q["status"]; len(statusParams) > 0 {
		for _, s := range statusParams {
			if _, ok := validClientStatuses[s]; !ok {
				return domain.ListClientsQuery{}, errValidation("invalid status")
			}
			listQuery.Statuses = append(listQuery.Statuses, s)
		}
	}

	if name := q.Get("name"); name != "" {
		listQuery.NameQuery = name
	}

	if sortBy := q.Get("sortBy"); sortBy != "" {
		if normalized := domain.NormalizeClientListSortBy(sortBy); normalized != "" {
			listQuery.SortBy = normalized
		}
	}
	if sortDir := q.Get("sortDir"); sortDir != "" {
		listQuery.SortDir = domain.NormalizeClientListSortDir(sortDir)
	}

	return listQuery, nil
}

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// GetClientDetail handles GET /api/users/{clientId}.
func (h *UsersHandler) GetClientDetail(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	detail, err := h.svc.GetClientDetail(r.Context(), clientID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	if detail.Roles == nil {
		detail.Roles = []domain.RoleRef{}
	}
	if detail.PathRules == nil {
		detail.PathRules = []domain.PathRule{}
	}
	if detail.APIKeys == nil {
		detail.APIKeys = []domain.APIKeySummary{}
	}

	writeJSON(w, http.StatusOK, detail)
}

type createClientHTTPRequest struct {
	DisplayName string            `json:"displayName"`
	Metadata    map[string]string `json:"metadata"`
}

// CreateClient handles POST /api/users.
func (h *UsersHandler) CreateClient(w http.ResponseWriter, r *http.Request) {
	var req createClientHTTPRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid request body")
		return
	}
	if req.DisplayName == "" {
		writeError(w, http.StatusBadRequest, "validation_failed", "displayName is required")
		return
	}

	created, err := h.svc.CreateClient(r.Context(), req.DisplayName, req.Metadata)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// DeleteClient handles DELETE /api/users/{clientId}.
func (h *UsersHandler) DeleteClient(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	if err := h.svc.DeleteClient(r.Context(), clientID); err != nil {
		writeUpstreamError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type assignRoleHTTPRequest struct {
	RoleID string `json:"roleId"`
}

// AssignRole handles POST /api/users/{clientId}/roles.
func (h *UsersHandler) AssignRole(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	var req assignRoleHTTPRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid request body")
		return
	}
	if _, err := uuid.Parse(req.RoleID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid roleId")
		return
	}

	assignment, err := h.svc.AssignRole(r.Context(), clientID, req.RoleID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, assignment)
}

// RevokeRole handles DELETE /api/users/{clientId}/roles/{roleId}.
func (h *UsersHandler) RevokeRole(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}
	roleID := chi.URLParam(r, "roleId")
	if _, err := uuid.Parse(roleID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid roleId")
		return
	}

	if err := h.svc.RevokeRole(r.Context(), clientID, roleID); err != nil {
		writeUpstreamError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type grantPathRuleHTTPRequest struct {
	Pattern string `json:"pattern"`
}

// GrantPathRule handles POST /api/users/{clientId}/path-rules.
func (h *UsersHandler) GrantPathRule(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	var req grantPathRuleHTTPRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid request body")
		return
	}
	if req.Pattern == "" {
		writeError(w, http.StatusBadRequest, "validation_failed", "pattern is required")
		return
	}

	created, err := h.svc.GrantPathRule(r.Context(), clientID, req.Pattern)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// RevokePathRule handles DELETE /api/users/{clientId}/path-rules/{ruleId}.
func (h *UsersHandler) RevokePathRule(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}
	ruleID := chi.URLParam(r, "ruleId")
	if _, err := uuid.Parse(ruleID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid ruleId")
		return
	}

	if err := h.svc.RevokePathRule(r.Context(), clientID, ruleID); err != nil {
		writeUpstreamError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

type createAPIKeyHTTPRequest struct {
	ExpiresAt *string `json:"expiresAt"`
}

// CreateAPIKey handles POST /api/users/{clientId}/api-keys.
func (h *UsersHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	var req createAPIKeyHTTPRequest
	if r.ContentLength > 0 {
		if err := decodeJSONBody(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "validation_failed", "invalid request body")
			return
		}
	}

	created, err := h.svc.CreateAPIKey(r.Context(), clientID, req.ExpiresAt)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// RevokeAPIKey handles DELETE /api/users/{clientId}/api-keys/{keyId}.
func (h *UsersHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}
	keyID := chi.URLParam(r, "keyId")
	if _, err := uuid.Parse(keyID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid keyId")
		return
	}

	if err := h.svc.RevokeAPIKey(r.Context(), keyID); err != nil {
		writeUpstreamError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// CreateCredential handles POST /api/users/{clientId}/credentials.
func (h *UsersHandler) CreateCredential(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	created, err := h.svc.CreateCredential(r.Context(), clientID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

// RevokeAllSessions handles POST /api/users/{clientId}/sessions/revoke-all.
func (h *UsersHandler) RevokeAllSessions(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientId")
	if _, err := uuid.Parse(clientID); err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "invalid clientId")
		return
	}

	result, err := h.svc.RevokeAllSessions(r.Context(), clientID)
	if err != nil {
		writeUpstreamError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func decodeJSONBody(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}
