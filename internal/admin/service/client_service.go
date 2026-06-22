package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type clientService struct {
	clientRepo     domain.ClientRepository
	clientRoleRepo domain.ClientRoleRepository
	pathRuleRepo   domain.PathRuleRepository
	auditEmitter   domain.AuditEmitter
	cache          *cache.AuthorizationCache
	logger         *zap.Logger

	createdCounter metric.Int64Counter
	deletedCounter metric.Int64Counter
}

// NewClientService creates a ClientService with the given dependencies.
func NewClientService(
	clientRepo domain.ClientRepository,
	clientRoleRepo domain.ClientRoleRepository,
	pathRuleRepo domain.PathRuleRepository,
	auditEmitter domain.AuditEmitter,
	authzCache *cache.AuthorizationCache,
	logger *zap.Logger,
	meter metric.Meter,
) (domain.ClientService, error) {
	created, err := meter.Int64Counter("admin_clients_created_total",
		metric.WithDescription("Total clients created"),
	)
	if err != nil {
		return nil, fmt.Errorf("create clients_created counter: %w", err)
	}
	deleted, err := meter.Int64Counter("admin_clients_deleted_total",
		metric.WithDescription("Total clients deleted"),
	)
	if err != nil {
		return nil, fmt.Errorf("create clients_deleted counter: %w", err)
	}
	return &clientService{
		clientRepo:     clientRepo,
		clientRoleRepo: clientRoleRepo,
		pathRuleRepo:   pathRuleRepo,
		auditEmitter:   auditEmitter,
		cache:          authzCache,
		logger:         logger,
		createdCounter: created,
		deletedCounter: deleted,
	}, nil
}

func (s *clientService) Create(ctx context.Context, req domain.CreateClientRequest) (*domain.Client, error) {
	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: req.DisplayName,
		Status:      domain.ClientStatusActive,
		Metadata:    req.Metadata,
	}

	if err := client.Validate(); err != nil {
		return nil, err
	}

	unique, err := s.clientRepo.IsDisplayNameUnique(ctx, req.DisplayName)
	if err != nil {
		return nil, fmt.Errorf("check display name uniqueness: %w", err)
	}
	if !unique {
		return nil, fmt.Errorf("%w: display name %q already exists", domain.ErrConflict, req.DisplayName)
	}

	if err := s.clientRepo.Create(ctx, client); err != nil {
		return nil, fmt.Errorf("persist client: %w", err)
	}

	s.createdCounter.Add(ctx, 1)

	s.logger.Info("admin.client.created",
		zap.String("client_id", client.ID.String()),
		zap.String("display_name", client.DisplayName),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.create",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   client.ID.String(),
		TargetType: "client",
		Result:     "success",
		Metadata:   map[string]string{"display_name": client.DisplayName},
	})

	return client, nil
}

func (s *clientService) Get(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
	profile, err := s.clientRepo.GetProfile(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get client profile: %w", err)
	}
	return profile, nil
}

func (s *clientService) List(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
	page, err := s.clientRepo.List(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list clients: %w", err)
	}
	return page, nil
}

func (s *clientService) Delete(ctx context.Context, id uuid.UUID) error {
	client, err := s.clientRepo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("delete client: %w", err)
	}

	if client.Status != domain.ClientStatusActive {
		return fmt.Errorf("%w: cannot delete client with status %q", domain.ErrClientNotActive, client.Status)
	}

	if err := s.clientRepo.Delete(ctx, id); err != nil {
		return fmt.Errorf("soft-delete client: %w", err)
	}

	s.cache.Invalidate(id)
	s.deletedCounter.Add(ctx, 1)

	s.logger.Info("admin.client.deleted",
		zap.String("client_id", id.String()),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.delete",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   id.String(),
		TargetType: "client",
		Result:     "success",
	})

	return nil
}

func (s *clientService) AssignRole(ctx context.Context, clientID, roleID uuid.UUID, assignedBy string) error {
	if err := s.requireActiveClient(ctx, clientID); err != nil {
		return err
	}

	assignment := &domain.ClientRoleAssignment{
		ClientID:   clientID,
		RoleID:     roleID,
		AssignedBy: assignedBy,
	}

	if err := s.clientRoleRepo.Assign(ctx, assignment); err != nil {
		return fmt.Errorf("assign role: %w", err)
	}

	s.logger.Info("admin.role.assigned",
		zap.String("client_id", clientID.String()),
		zap.String("role_id", roleID.String()),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.role.assign",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   clientID.String(),
		TargetType: "client",
		Result:     "success",
		Metadata: map[string]string{
			"role_id":     roleID.String(),
			"assigned_by": assignedBy,
		},
	})

	return nil
}

func (s *clientService) RevokeRole(ctx context.Context, clientID, roleID uuid.UUID) error {
	if err := s.requireActiveClient(ctx, clientID); err != nil {
		return err
	}

	if err := s.clientRoleRepo.Revoke(ctx, clientID, roleID); err != nil {
		return fmt.Errorf("revoke role: %w", err)
	}

	s.logger.Info("admin.role.revoked",
		zap.String("client_id", clientID.String()),
		zap.String("role_id", roleID.String()),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.role.revoke",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   clientID.String(),
		TargetType: "client",
		Result:     "success",
		Metadata:   map[string]string{"role_id": roleID.String()},
	})

	return nil
}

func (s *clientService) GrantPathRule(ctx context.Context, req domain.GrantPathRuleRequest) (*domain.PathRule, error) {
	if err := s.requireActiveClient(ctx, req.ClientID); err != nil {
		return nil, err
	}

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    req.ClientID,
		Pattern:     req.Pattern,
		PatternType: domain.DerivePatternType(req.Pattern),
		Effect:      "allow",
		CreatedBy:   req.CreatedBy,
	}

	if err := rule.Validate(); err != nil {
		return nil, err
	}

	if err := s.pathRuleRepo.Grant(ctx, rule); err != nil {
		return nil, fmt.Errorf("grant path rule: %w", err)
	}

	s.cache.Invalidate(req.ClientID)

	s.logger.Info("admin.path_rule.granted",
		zap.String("client_id", req.ClientID.String()),
		zap.String("pattern", req.Pattern),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.path.grant",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   req.ClientID.String(),
		TargetType: "client",
		Result:     "success",
		Metadata: map[string]string{
			"rule_id":    rule.ID.String(),
			"pattern":    req.Pattern,
			"created_by": req.CreatedBy,
		},
	})

	return rule, nil
}

func (s *clientService) RevokePathRule(ctx context.Context, clientID, ruleID uuid.UUID) error {
	if err := s.requireActiveClient(ctx, clientID); err != nil {
		return err
	}

	rule, err := s.pathRuleRepo.GetByID(ctx, ruleID)
	if err != nil {
		return fmt.Errorf("get path rule: %w", err)
	}

	if rule.ClientID != clientID {
		return domain.ErrNotFound
	}

	if err := s.pathRuleRepo.Revoke(ctx, ruleID); err != nil {
		return fmt.Errorf("revoke path rule: %w", err)
	}

	s.cache.Invalidate(rule.ClientID)

	s.logger.Info("admin.path_rule.revoked",
		zap.String("rule_id", ruleID.String()),
		zap.String("client_id", rule.ClientID.String()),
	)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	s.auditEmitter.Emit(ctx, domain.AuditEvent{
		Action:     "client.path.revoke",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   rule.ClientID.String(),
		TargetType: "client",
		Result:     "success",
		Metadata: map[string]string{
			"rule_id": ruleID.String(),
			"pattern": rule.Pattern,
		},
	})

	return nil
}

func (s *clientService) requireActiveClient(ctx context.Context, clientID uuid.UUID) error {
	client, err := s.clientRepo.GetByID(ctx, clientID)
	if err != nil {
		return fmt.Errorf("require active client: %w", err)
	}
	if client.Status != domain.ClientStatusActive {
		return fmt.Errorf("%w: client status is %q", domain.ErrClientNotActive, client.Status)
	}
	return nil
}

func auditActorFromContext(ctx context.Context) (actorType, actorID, actorName string) {
	identity, _ := operator.FromContext(ctx)
	return identity.Attribution()
}
