package http

import (
	"context"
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
	CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.ApiKeyCreated, error)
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
	if detail.ApiKeys == nil {
		detail.ApiKeys = []domain.ApiKeySummary{}
	}

	writeJSON(w, http.StatusOK, detail)
}
