// Package http implements the HTTP transport layer for the client-admin API.
package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// Handler groups HTTP request handlers for the client-admin API.
type Handler struct {
	clients domain.ClientService
	roles   domain.RoleService
	authz   domain.AuthorizationService
	pinger  DBPinger
	logger  *zap.Logger
}

// NewHandler creates a Handler with the given service and infrastructure dependencies.
func NewHandler(
	clients domain.ClientService,
	roles domain.RoleService,
	authz domain.AuthorizationService,
	pinger DBPinger,
	logger *zap.Logger,
) *Handler {
	return &Handler{
		clients: clients,
		roles:   roles,
		authz:   authz,
		pinger:  pinger,
		logger:  logger,
	}
}

// --- Client handlers ---

type createClientRequest struct {
	DisplayName string            `json:"displayName"`
	Metadata    map[string]string `json:"metadata"`
}

type clientResponse struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
	DeletedAt   *time.Time        `json:"deletedAt,omitempty"`
}

type clientProfileResponse struct {
	ID          string             `json:"id"`
	DisplayName string             `json:"displayName"`
	Status      string             `json:"status"`
	Metadata    map[string]string  `json:"metadata,omitempty"`
	Roles       []roleRefResponse  `json:"roles"`
	PathRules   []pathRuleResponse `json:"pathRules"`
	CreatedAt   time.Time          `json:"createdAt"`
	UpdatedAt   time.Time          `json:"updatedAt"`
	DeletedAt   *time.Time         `json:"deletedAt,omitempty"`
}

type roleRefResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

// CreateClient handles POST /v1/clients.
func (h *Handler) CreateClient(w http.ResponseWriter, r *http.Request) {
	var req createClientRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	client, err := h.clients.Create(r.Context(), domain.CreateClientRequest{
		DisplayName: req.DisplayName,
		Metadata:    req.Metadata,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, clientResponse{
		ID:          client.ID.String(),
		DisplayName: client.DisplayName,
		Status:      string(client.Status),
		Metadata:    client.Metadata,
		CreatedAt:   client.CreatedAt,
		UpdatedAt:   client.UpdatedAt,
	})
}

type listClientsResponse struct {
	Clients    []clientProfileResponse `json:"clients"`
	NextCursor string                  `json:"nextCursor,omitempty"`
}

const (
	defaultListPageSize = 50
	maxListPageSize     = 200
)

// ListClients handles GET /v1/clients.
func (h *Handler) ListClients(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	cursorParam, hasCursor := q["cursor"]
	offsetParam, hasOffset := q["offset"]
	if hasCursor && len(cursorParam) > 0 && cursorParam[0] != "" && hasOffset && len(offsetParam) > 0 {
		writeError(w, http.StatusBadRequest, "validation_failed", "cursor and offset are mutually exclusive")
		return
	}

	pageSize := defaultListPageSize
	if ps := q.Get("pageSize"); ps != "" {
		n, err := strconv.Atoi(ps)
		if err != nil || n < 1 {
			writeError(w, http.StatusBadRequest, "validation_failed", "invalid pageSize")
			return
		}
		if n > maxListPageSize {
			n = maxListPageSize
		}
		pageSize = n
	}

	listQuery := domain.ListClientsQuery{PageSize: pageSize}

	if hasCursor && len(cursorParam) > 0 && cursorParam[0] != "" {
		cursor, err := decodeCursor(cursorParam[0])
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_failed", "invalid cursor")
			return
		}
		listQuery.Cursor = &cursor
	} else if hasOffset && len(offsetParam) > 0 {
		offset, err := strconv.Atoi(offsetParam[0])
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "validation_failed", "invalid offset")
			return
		}
		listQuery.Offset = &offset
	}

	if statusParams := q["status"]; len(statusParams) > 0 {
		for _, s := range statusParams {
			status := domain.ClientStatus(s)
			if !domain.IsValidClientStatus(status) {
				writeError(w, http.StatusBadRequest, "validation_failed", "invalid status")
				return
			}
			listQuery.Statuses = append(listQuery.Statuses, status)
		}
	}

	if name := q.Get("name"); name != "" {
		listQuery.NameQuery = name
	}

	if sortBy := q.Get("sortBy"); sortBy != "" {
		if _, ok := domain.ParseClientSortBy(sortBy); ok {
			listQuery.SortBy = sortBy
		}
	}
	if sortDir := q.Get("sortDir"); sortDir != "" {
		listQuery.SortDir = sortDir
	}

	page, err := h.clients.List(r.Context(), listQuery)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	clients := make([]clientProfileResponse, len(page.Clients))
	for i, profile := range page.Clients {
		clients[i] = clientProfileToResponse(profile)
	}

	resp := listClientsResponse{Clients: clients}
	if page.NextCursor != nil {
		resp.NextCursor = encodeCursor(*page.NextCursor)
	}

	writeJSON(w, http.StatusOK, resp)
}

func clientProfileToResponse(profile domain.ClientProfile) clientProfileResponse {
	roles := make([]roleRefResponse, len(profile.Roles))
	for i, role := range profile.Roles {
		roles[i] = roleRefResponse{
			ID:        role.ID.String(),
			Name:      role.Name,
			CreatedAt: role.CreatedAt,
		}
	}

	pathRules := make([]pathRuleResponse, len(profile.PathRules))
	for i, pr := range profile.PathRules {
		pathRules[i] = pathRuleResponse{
			ID:          pr.ID.String(),
			ClientID:    pr.ClientID.String(),
			Pattern:     pr.Pattern,
			PatternType: string(pr.PatternType),
			Effect:      pr.Effect,
			CreatedAt:   pr.CreatedAt,
		}
	}

	return clientProfileResponse{
		ID:          profile.Client.ID.String(),
		DisplayName: profile.Client.DisplayName,
		Status:      string(profile.Client.Status),
		Metadata:    profile.Client.Metadata,
		Roles:       roles,
		PathRules:   pathRules,
		CreatedAt:   profile.Client.CreatedAt,
		UpdatedAt:   profile.Client.UpdatedAt,
		DeletedAt:   profile.Client.DeletedAt,
	}
}

// GetClient handles GET /v1/clients/{clientId}.
func (h *Handler) GetClient(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	profile, err := h.clients.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, clientProfileToResponse(*profile))
}

// DeleteClient handles DELETE /v1/clients/{clientId}.
func (h *Handler) DeleteClient(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	if err := h.clients.Delete(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Role handlers ---

type createRoleRequest struct {
	Name string `json:"name"`
}

type roleResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
}

type listRolesResponse struct {
	Roles []roleResponse `json:"roles"`
}

// CreateRole handles POST /v1/roles.
func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var req createRoleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	role, err := h.roles.Create(r.Context(), domain.CreateRoleRequest{Name: req.Name})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, roleResponse{
		ID:        role.ID.String(),
		Name:      role.Name,
		CreatedAt: role.CreatedAt,
	})
}

// ListRoles handles GET /v1/roles.
func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, err := h.roles.List(r.Context())
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := make([]roleResponse, len(roles))
	for i, rl := range roles {
		resp[i] = roleResponse{
			ID:        rl.ID.String(),
			Name:      rl.Name,
			CreatedAt: rl.CreatedAt,
		}
	}

	writeJSON(w, http.StatusOK, listRolesResponse{Roles: resp})
}

// DeleteRole handles DELETE /v1/roles/{roleId}.
func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUID(chi.URLParam(r, "roleId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid role ID")
		return
	}

	if err := h.roles.Delete(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Role assignment handlers ---

type assignRoleRequest struct {
	RoleID     string `json:"roleId"`
	AssignedBy string `json:"assignedBy"`
}

type assignRoleResponse struct {
	ClientID string `json:"clientId"`
	RoleID   string `json:"roleId"`
}

// AssignRole handles POST /v1/clients/{clientId}/roles.
func (h *Handler) AssignRole(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	var req assignRoleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	roleID, err := parseUUID(req.RoleID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid role ID")
		return
	}

	if strings.TrimSpace(req.AssignedBy) == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:   "validation_failed",
			Message: "Request validation failed",
			Details: []fieldDetail{{Field: "assignedBy", Message: "must not be empty"}},
		})
		return
	}
	if detail := validateActorField("assignedBy", req.AssignedBy); detail != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:   "validation_failed",
			Message: "Request validation failed",
			Details: []fieldDetail{*detail},
		})
		return
	}

	if err := h.clients.AssignRole(r.Context(), clientID, roleID, req.AssignedBy); err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, assignRoleResponse{
		ClientID: clientID.String(),
		RoleID:   roleID.String(),
	})
}

// RevokeRole handles DELETE /v1/clients/{clientId}/roles/{roleId}.
func (h *Handler) RevokeRole(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	roleID, err := parseUUID(chi.URLParam(r, "roleId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid role ID")
		return
	}

	if err := h.clients.RevokeRole(r.Context(), clientID, roleID); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Path rule handlers ---

type grantPathRuleRequest struct {
	Pattern   string `json:"pattern"`
	CreatedBy string `json:"createdBy"`
}

type pathRuleResponse struct {
	ID          string    `json:"id"`
	ClientID    string    `json:"clientId"`
	Pattern     string    `json:"pattern"`
	PatternType string    `json:"patternType"`
	Effect      string    `json:"effect"`
	CreatedAt   time.Time `json:"createdAt"`
}

// GrantPathRule handles POST /v1/clients/{clientId}/path-rules.
func (h *Handler) GrantPathRule(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	var req grantPathRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	if strings.TrimSpace(req.CreatedBy) == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:   "validation_failed",
			Message: "Request validation failed",
			Details: []fieldDetail{{Field: "createdBy", Message: "must not be empty"}},
		})
		return
	}
	if detail := validateActorField("createdBy", req.CreatedBy); detail != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{
			Error:   "validation_failed",
			Message: "Request validation failed",
			Details: []fieldDetail{*detail},
		})
		return
	}

	rule, err := h.clients.GrantPathRule(r.Context(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   req.Pattern,
		CreatedBy: req.CreatedBy,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, pathRuleResponse{
		ID:          rule.ID.String(),
		ClientID:    rule.ClientID.String(),
		Pattern:     rule.Pattern,
		PatternType: string(rule.PatternType),
		Effect:      rule.Effect,
		CreatedAt:   rule.CreatedAt,
	})
}

// RevokePathRule handles DELETE /v1/clients/{clientId}/path-rules/{ruleId}.
func (h *Handler) RevokePathRule(w http.ResponseWriter, r *http.Request) {
	clientID, err := parseUUID(chi.URLParam(r, "clientId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	ruleID, err := parseUUID(chi.URLParam(r, "ruleId"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid rule ID")
		return
	}

	if err := h.clients.RevokePathRule(r.Context(), clientID, ruleID); err != nil {
		writeServiceError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// --- Authorization handler ---

type checkAuthorizationRequest struct {
	ClientID string `json:"clientId"`
	Path     string `json:"path"`
}

type authorizationResponse struct {
	Allowed     bool                 `json:"allowed"`
	ClientID    string               `json:"clientId"`
	Path        string               `json:"path"`
	MatchedRule *matchedRuleResponse `json:"matchedRule,omitempty"`
	Reason      string               `json:"reason,omitempty"`
}

type matchedRuleResponse struct {
	ID          string `json:"id"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
}

// CheckAuthorization handles POST /v1/authorize.
func (h *Handler) CheckAuthorization(w http.ResponseWriter, r *http.Request) {
	var req checkAuthorizationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}

	clientID, err := parseUUID(req.ClientID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation_failed", "Invalid client ID")
		return
	}

	result, err := h.authz.CheckAuthorization(r.Context(), clientID, req.Path)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	resp := authorizationResponse{
		Allowed:  result.Allowed,
		ClientID: req.ClientID,
		Path:     req.Path,
	}

	if result.Allowed && result.MatchedRule != nil {
		resp.MatchedRule = &matchedRuleResponse{
			ID:          result.MatchedRule.ID.String(),
			Pattern:     result.MatchedRule.Pattern,
			PatternType: string(result.MatchedRule.PatternType),
			Effect:      result.MatchedRule.Effect,
		}
	}

	if !result.Allowed {
		resp.Reason = result.DenialReason
	}

	writeJSON(w, http.StatusOK, resp)
}

func writeDecodeError(w http.ResponseWriter, err error) {
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "Request body too large")
		return
	}
	writeError(w, http.StatusBadRequest, "validation_failed", "Invalid request body")
}

func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}

const maxActorFieldLen = 256

func validateActorField(field, value string) *fieldDetail {
	if len(value) > maxActorFieldLen {
		return &fieldDetail{Field: field, Message: "must be at most 256 characters"}
	}
	for _, c := range value {
		if c < 0x20 || c > 0x7E {
			return &fieldDetail{Field: field, Message: "must contain only printable ASCII characters"}
		}
	}
	return nil
}
