// Package service implements dashboard BFF application orchestration.
package service

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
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

// GetClientDetail aggregates profile, API keys, and active-session count concurrently (R6 fail-closed).
func (s *UsersService) GetClientDetail(ctx context.Context, clientID string) (domain.ClientDetail, error) {
	var (
		profile      domain.ClientProfile
		apiKeys      []domain.ApiKeySummary
		sessionCount int
		capped       bool
	)

	g, gctx := errgroup.WithContext(ctx)

	g.Go(func() error {
		var err error
		profile, err = s.admin.GetClientProfile(gctx, clientID)
		return err
	})
	g.Go(func() error {
		var err error
		apiKeys, err = s.session.ListAPIKeys(gctx, clientID)
		return err
	})
	g.Go(func() error {
		var err error
		sessionCount, capped, err = s.session.CountActiveSessions(gctx, clientID)
		return err
	})

	if err := g.Wait(); err != nil {
		return domain.ClientDetail{}, err
	}

	if profile.Roles == nil {
		profile.Roles = []domain.RoleRef{}
	}
	if profile.PathRules == nil {
		profile.PathRules = []domain.PathRule{}
	}
	if apiKeys == nil {
		apiKeys = []domain.ApiKeySummary{}
	}

	return domain.ClientDetail{
		Client:                   profile.Client,
		Roles:                    profile.Roles,
		PathRules:                profile.PathRules,
		ApiKeys:                  apiKeys,
		ActiveSessionCount:       sessionCount,
		ActiveSessionCountCapped: capped,
	}, nil
}

// CreateClient registers a client downstream and emits one operator-intent audit event.
func (s *UsersService) CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error) {
	created, err := s.admin.CreateClient(ctx, displayName, metadata)

	targetID := ""
	if err == nil {
		targetID = created.ID
	}
	meta := map[string]string{domain.MetaKeyDisplayName: displayName}
	s.emitOperatorIntent(ctx, domain.ActionClientCreate, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   targetID,
	}, meta, err)

	return created, err
}

// DeleteClient removes a client downstream and emits one operator-intent audit event.
func (s *UsersService) DeleteClient(ctx context.Context, clientID string) error {
	err := s.admin.DeleteClient(ctx, clientID)
	s.emitOperatorIntent(ctx, domain.ActionClientDelete, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, nil, err)
	return err
}

func (s *UsersService) emitOperatorIntent(
	ctx context.Context,
	action string,
	target audit.Target,
	metadata map[string]string,
	downstreamErr error,
) {
	actorType, actorID, actorName := operatorActor(ctx)
	status, reason := resultFromUpstreamErr(downstreamErr)

	meta := make(map[string]string, len(metadata))
	for k, v := range metadata {
		meta[k] = v
	}

	s.audit.Emit(ctx, audit.Event{
		SchemaVersion: "1.0",
		Action:        action,
		Actor: audit.Actor{
			Type: actorType,
			ID:   actorID,
			Name: actorName,
		},
		Target: target,
		Result: audit.Result{
			Status: status,
			Reason: reason,
		},
		Source: audit.Source{
			Service: "dashboard-api",
		},
		CorrelationID: identity.ResolveCorrelationID(ctx),
		Metadata:      meta,
	})
}

func operatorActor(ctx context.Context) (actorType, actorID, actorName string) {
	if id, ok := operator.FromContext(ctx); ok {
		return id.Attribution()
	}
	return operator.Identity{}.Attribution()
}

func resultFromUpstreamErr(err error) (status, reason string) {
	if err == nil {
		return audit.ResultStatusSuccess, ""
	}
	if errors.Is(err, upstream.ErrUpstreamDenied) {
		return audit.ResultStatusDenied, err.Error()
	}
	return audit.ResultStatusError, err.Error()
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
