// Package service implements dashboard BFF application orchestration.
package service

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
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

// maxListActiveSessionCountConcurrency bounds the per-row CountActiveSessions
// fan-out so a full page (up to maxUsersListPageSize rows) never bursts more
// than this many concurrent requests at session-manager.
const maxListActiveSessionCountConcurrency = 10

// UsersService orchestrates Users slice fan-out, aggregation, and operator-intent audit.
type UsersService struct {
	admin                        domain.ClientAdminPort
	session                      domain.SessionManagerPort
	audit                        domain.AuditEmitter
	cfg                          UsersServiceConfig
	auditEmitTotal               metric.Int64Counter
	activeSessionCountErrorTotal metric.Int64Counter
}

// NewUsersService constructs a UsersService with the given downstream ports and config.
func NewUsersService(
	adminPort domain.ClientAdminPort,
	sessionPort domain.SessionManagerPort,
	auditEmitter domain.AuditEmitter,
	cfg UsersServiceConfig,
	meter metric.Meter,
) *UsersService {
	s := &UsersService{
		admin:   adminPort,
		session: sessionPort,
		audit:   auditEmitter,
		cfg:     cfg,
	}
	if meter != nil {
		if counter, err := meter.Int64Counter("dashboard_audit_emit_total",
			metric.WithDescription("Total dashboard-api operator-intent audit emit attempts"),
		); err == nil {
			s.auditEmitTotal = counter
		}
		if counter, err := meter.Int64Counter("dashboard_active_session_count_errors_total",
			metric.WithDescription("Total per-row active-session-count lookups that failed and were degraded to zero on the Users list"),
		); err == nil {
			s.activeSessionCountErrorTotal = counter
		}
	}
	return s
}

// ListClients returns a paginated, filtered client summary list with no audit emission.
// Active-session counts are fanned out per row, bounded to
// maxListActiveSessionCountConcurrency in-flight requests at a time (FR-001).
// Unlike GetClientDetail's fail-closed single-entity contract (R6), a list read is
// best-effort per row: if one client's session-count lookup fails, that row degrades
// to a zero count (recorded via the activeSessionCountErrorTotal counter) instead of
// failing the entire page — mirroring how internal/dashboard/sessions.Service.attachNames
// degrades a failed name-resolution fan-out to a fallback rather than erroring the read.
func (s *UsersService) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	page, err := s.admin.ListClients(ctx, q)
	if err != nil {
		return domain.ClientListPage{}, err
	}

	counts := make([]int, len(page.Clients))
	capped := make([]bool, len(page.Clients))

	var g errgroup.Group
	g.SetLimit(maxListActiveSessionCountConcurrency)
	for i, c := range page.Clients {
		i, clientID := i, c.ID
		g.Go(func() error {
			count, isCapped, err := s.session.CountActiveSessions(ctx, clientID)
			if err != nil {
				s.recordActiveSessionCountError(ctx)
				return nil
			}
			counts[i] = count
			capped[i] = isCapped
			return nil
		})
	}
	_ = g.Wait() // row goroutines never return an error; failures degrade in place above.

	summaries := make([]domain.ClientSummary, len(page.Clients))
	for i, c := range page.Clients {
		summaries[i] = projectClientSummary(c, counts[i], capped[i])
	}

	return domain.ClientListPage{
		Clients:    summaries,
		NextCursor: page.NextCursor,
	}, nil
}

func (s *UsersService) recordActiveSessionCountError(ctx context.Context) {
	if s.activeSessionCountErrorTotal != nil {
		s.activeSessionCountErrorTotal.Add(ctx, 1)
	}
}

func projectClientSummary(c domain.ClientSummary, activeSessionCount int, activeSessionCountCapped bool) domain.ClientSummary {
	return domain.ClientSummary{
		ID:                       c.ID,
		DisplayName:              c.DisplayName,
		Status:                   c.Status,
		CreatedAt:                c.CreatedAt,
		UpdatedAt:                c.UpdatedAt,
		ActiveSessionCount:       activeSessionCount,
		ActiveSessionCountCapped: activeSessionCountCapped,
	}
}

// GetClientDetail aggregates profile, API keys, and active-session count concurrently (R6 fail-closed).
func (s *UsersService) GetClientDetail(ctx context.Context, clientID string) (domain.ClientDetail, error) {
	var (
		profile      domain.ClientProfile
		apiKeys      []domain.APIKeySummary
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
		apiKeys = []domain.APIKeySummary{}
	}

	return domain.ClientDetail{
		Client:                   profile.Client,
		Roles:                    profile.Roles,
		PathRules:                profile.PathRules,
		APIKeys:                  apiKeys,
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

	if s.auditEmitTotal != nil {
		s.auditEmitTotal.Add(ctx, 1, metric.WithAttributes(
			attribute.String("status", status),
			attribute.String("action", action),
		))
	}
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

// AssignRole assigns a role downstream and emits one operator-intent audit event.
func (s *UsersService) AssignRole(ctx context.Context, clientID, roleID string) (domain.RoleAssignment, error) {
	assignedBy := identity.ResolveDownstreamActor(ctx)
	assignment, err := s.admin.AssignRole(ctx, clientID, roleID, assignedBy)
	s.emitOperatorIntent(ctx, domain.ActionRoleAssign, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, map[string]string{domain.MetaKeyRoleID: roleID}, err)
	return assignment, err
}

// RevokeRole removes a role assignment downstream and emits one operator-intent audit event.
func (s *UsersService) RevokeRole(ctx context.Context, clientID, roleID string) error {
	err := s.admin.RevokeRole(ctx, clientID, roleID)
	s.emitOperatorIntent(ctx, domain.ActionRoleRevoke, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, map[string]string{domain.MetaKeyRoleID: roleID}, err)
	return err
}

// GrantPathRule grants a path rule downstream and emits one operator-intent audit event.
func (s *UsersService) GrantPathRule(ctx context.Context, clientID, pattern string) (domain.PathRuleCreated, error) {
	createdBy := identity.ResolveDownstreamActor(ctx)
	created, err := s.admin.GrantPathRule(ctx, clientID, pattern, createdBy)
	meta := map[string]string{domain.MetaKeyPattern: pattern}
	if err == nil {
		meta[domain.MetaKeyPathRuleID] = created.ID
	}
	s.emitOperatorIntent(ctx, domain.ActionPathRuleGrant, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, meta, err)
	return created, err
}

// RevokePathRule removes a path rule downstream and emits one operator-intent audit event.
func (s *UsersService) RevokePathRule(ctx context.Context, clientID, ruleID string) error {
	err := s.admin.RevokePathRule(ctx, clientID, ruleID)
	s.emitOperatorIntent(ctx, domain.ActionPathRuleRevoke, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, map[string]string{domain.MetaKeyPathRuleID: ruleID}, err)
	return err
}

// CreateAPIKey mints an API key downstream and emits one redacted operator-intent audit event.
func (s *UsersService) CreateAPIKey(ctx context.Context, clientID string, expiresAt *string) (domain.APIKeyCreated, error) {
	created, err := s.session.CreateAPIKey(ctx, clientID, expiresAt)

	targetID := ""
	meta := map[string]string{}
	if err == nil {
		targetID = created.ID
		meta[domain.MetaKeyPrefix] = created.KeyPrefix
	}
	s.emitOperatorIntent(ctx, domain.ActionAPIKeyCreate, audit.Target{
		Type: audit.TargetTypeAPIKey,
		ID:   targetID,
	}, meta, err)

	return created, err
}

// RevokeAPIKey revokes an API key downstream and emits one operator-intent audit event.
func (s *UsersService) RevokeAPIKey(ctx context.Context, keyID string) error {
	err := s.session.RevokeAPIKey(ctx, keyID)
	s.emitOperatorIntent(ctx, domain.ActionAPIKeyRevoke, audit.Target{
		Type: audit.TargetTypeAPIKey,
		ID:   keyID,
	}, nil, err)
	return err
}

// CreateCredential mints a credential downstream and emits one redacted operator-intent audit event.
func (s *UsersService) CreateCredential(ctx context.Context, clientID string) (domain.CredentialCreated, error) {
	created, err := s.session.CreateCredential(ctx, clientID)

	meta := map[string]string{}
	if err == nil {
		meta[domain.MetaKeyCredentialID] = created.CredentialID
	}
	s.emitOperatorIntent(ctx, domain.ActionCredentialCreate, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, meta, err)

	return created, err
}

// RevokeAllSessions revokes all client sessions downstream and emits one operator-intent audit event.
func (s *UsersService) RevokeAllSessions(ctx context.Context, clientID string) (domain.SessionsRevoked, error) {
	revoked, err := s.session.RevokeClientSessions(ctx, clientID)

	meta := map[string]string{}
	if err == nil {
		meta[domain.MetaKeyRevokedCount] = strconv.Itoa(revoked.RevokedCount)
	}
	s.emitOperatorIntent(ctx, domain.ActionSessionRevokeAll, audit.Target{
		Type: audit.TargetTypeClient,
		ID:   clientID,
	}, meta, err)

	return revoked, err
}
