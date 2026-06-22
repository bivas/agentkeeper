// Package service implements dashboard BFF application orchestration.
package service

import (
	"context"
	"time"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
)

// UsersServiceConfig holds slice-specific settings for Users orchestration.
type UsersServiceConfig struct {
	ActiveSessionCountLookback time.Duration
	ActiveSessionCountWindow   time.Duration
	ActiveSessionCountMaxPages int
}

// UsersService orchestrates Users slice fan-out, aggregation, and operator-intent audit.
type UsersService struct {
	admin   domain.ClientAdminPort
	session domain.SessionManagerPort
	audit   domain.AuditEmitter
	cfg     UsersServiceConfig
}

// NewUsersService constructs a UsersService with the given downstream ports and config.
func NewUsersService(
	adminPort domain.ClientAdminPort,
	sessionPort domain.SessionManagerPort,
	auditEmitter domain.AuditEmitter,
	cfg UsersServiceConfig,
) *UsersService {
	return &UsersService{
		admin:   adminPort,
		session: sessionPort,
		audit:   auditEmitter,
		cfg:     cfg,
	}
}

// ListClients returns a paginated, filtered client summary list with no audit emission.
func (s *UsersService) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	page, err := s.admin.ListClients(ctx, q)
	if err != nil {
		return domain.ClientListPage{}, err
	}

	summaries := make([]domain.ClientSummary, len(page.Clients))
	for i, c := range page.Clients {
		summaries[i] = projectClientSummary(c)
	}

	return domain.ClientListPage{
		Clients:    summaries,
		NextCursor: page.NextCursor,
	}, nil
}

func projectClientSummary(c domain.ClientSummary) domain.ClientSummary {
	return domain.ClientSummary{
		ID:          c.ID,
		DisplayName: c.DisplayName,
		Status:      c.Status,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

func (s *UsersService) GetClientDetail(_ context.Context, _ string) (domain.ClientDetail, error) {
	return domain.ClientDetail{}, errNotImplemented("get client detail")
}

func (s *UsersService) CreateClient(_ context.Context, _ string, _ map[string]string) (domain.ClientCreated, error) {
	return domain.ClientCreated{}, errNotImplemented("create client")
}

func (s *UsersService) DeleteClient(_ context.Context, _ string) error {
	return errNotImplemented("delete client")
}

func (s *UsersService) AssignRole(_ context.Context, _, _ string) (domain.RoleAssignment, error) {
	return domain.RoleAssignment{}, errNotImplemented("assign role")
}

func (s *UsersService) RevokeRole(_ context.Context, _, _ string) error {
	return errNotImplemented("revoke role")
}

func (s *UsersService) GrantPathRule(_ context.Context, _, _ string) (domain.PathRuleCreated, error) {
	return domain.PathRuleCreated{}, errNotImplemented("grant path rule")
}

func (s *UsersService) RevokePathRule(_ context.Context, _, _ string) error {
	return errNotImplemented("revoke path rule")
}

func (s *UsersService) CreateAPIKey(_ context.Context, _ string, _ *string) (domain.ApiKeyCreated, error) {
	return domain.ApiKeyCreated{}, errNotImplemented("create api key")
}

func (s *UsersService) RevokeAPIKey(_ context.Context, _ string) error {
	return errNotImplemented("revoke api key")
}

func (s *UsersService) CreateCredential(_ context.Context, _ string) (domain.CredentialCreated, error) {
	return domain.CredentialCreated{}, errNotImplemented("create credential")
}

func (s *UsersService) RevokeAllSessions(_ context.Context, _ string) (domain.SessionsRevoked, error) {
	return domain.SessionsRevoked{}, errNotImplemented("revoke all sessions")
}

type notImplementedError string

func (e notImplementedError) Error() string { return string(e) }

func errNotImplemented(op string) error {
	return notImplementedError(op + " not implemented")
}
