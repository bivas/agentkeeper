package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func mustNewCache(ttl time.Duration, maxSize int) *cache.AuthorizationCache {
	c, err := cache.New(ttl, maxSize, noop.Meter{})
	if err != nil {
		panic("mustNewCache: " + err.Error())
	}
	return c
}

func newTestClientService(opts ...func(*clientServiceDeps)) *clientService {
	deps := &clientServiceDeps{
		clientRepo:     &mockClientRepository{},
		clientRoleRepo: &mockClientRoleRepository{},
		pathRuleRepo:   &mockPathRuleRepository{},
		auditEmitter:   &mockAuditEmitter{},
		cache:          mustNewCache(30*time.Second, 0),
		logger:         zap.NewNop(),
	}
	for _, o := range opts {
		o(deps)
	}
	svc, err := NewClientService(
		deps.clientRepo,
		deps.clientRoleRepo,
		deps.pathRuleRepo,
		deps.auditEmitter,
		deps.cache,
		deps.logger,
		noop.Meter{},
	)
	if err != nil {
		panic("newTestClientService: " + err.Error())
	}
	return svc.(*clientService)
}

type clientServiceDeps struct {
	clientRepo     domain.ClientRepository
	clientRoleRepo domain.ClientRoleRepository
	pathRuleRepo   domain.PathRuleRepository
	auditEmitter   *mockAuditEmitter
	cache          *cache.AuthorizationCache
	logger         *zap.Logger
}

// --- T022: Create and Get ---

func TestClientService_Create_Success(t *testing.T) {
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.auditEmitter = audit
	})

	client, err := svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "test-agent",
		Metadata:    map[string]string{"team": "platform"},
	})

	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, client.ID)
	assert.Equal(t, "test-agent", client.DisplayName)
	assert.Equal(t, domain.ClientStatusActive, client.Status)
	assert.Equal(t, map[string]string{"team": "platform"}, client.Metadata)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.create", audit.events[0].Action)
	assert.Equal(t, client.ID.String(), audit.events[0].TargetID)
}

func TestClientService_Create_DuplicateName(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			isDisplayNameUniqueFn: func(_ context.Context, _ string) (bool, error) {
				return false, nil
			},
		}
	})

	_, err := svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "existing-agent",
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrConflict))
}

func TestClientService_Create_ValidationError(t *testing.T) {
	svc := newTestClientService()

	_, err := svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "",
	})

	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err))
}

func TestClientService_Create_RepoError(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			createFn: func(_ context.Context, _ *domain.Client) error {
				return errors.New("db connection failed")
			},
		}
	})

	_, err := svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "test-agent",
	})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "db connection failed")
}

func TestClientService_Get_Success(t *testing.T) {
	clientID := uuid.New()
	expectedProfile := &domain.ClientProfile{
		Client: domain.Client{
			ID:          clientID,
			DisplayName: "my-agent",
			Status:      domain.ClientStatusActive,
		},
		Roles: []domain.Role{{ID: uuid.New(), Name: "reader"}},
		PathRules: []domain.PathRule{{
			ID:       uuid.New(),
			ClientID: clientID,
			Pattern:  "secrets/*",
		}},
	}

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getProfileFn: func(_ context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
				if id == clientID {
					return expectedProfile, nil
				}
				return nil, domain.ErrNotFound
			},
		}
	})

	profile, err := svc.Get(context.Background(), clientID)
	require.NoError(t, err)
	assert.Equal(t, expectedProfile, profile)
}

func TestClientService_Get_NotFound(t *testing.T) {
	svc := newTestClientService()

	_, err := svc.Get(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound))
}

// --- T024: Soft-Delete ---

func TestClientService_Delete_Success(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	deleteCalled := false

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Client, error) {
				return &domain.Client{
					ID:     id,
					Status: domain.ClientStatusActive,
				}, nil
			},
			deleteFn: func(_ context.Context, _ uuid.UUID) error {
				deleteCalled = true
				return nil
			},
		}
		d.auditEmitter = audit
	})

	err := svc.Delete(context.Background(), clientID)
	require.NoError(t, err)
	assert.True(t, deleteCalled)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.delete", audit.events[0].Action)
	assert.Equal(t, clientID.String(), audit.events[0].TargetID)
}

func TestClientService_Delete_NotFound(t *testing.T) {
	svc := newTestClientService()

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound))
}

func TestClientService_Delete_AlreadyDeleted(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{Status: domain.ClientStatusDeleted}, nil
			},
		}
	})

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrClientNotActive))
}

// --- T028: Role Assignment/Revocation ---

func TestClientService_AssignRole_Success(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	assignCalled := false

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.clientRoleRepo = &mockClientRoleRepository{
			assignFn: func(_ context.Context, a *domain.ClientRoleAssignment) error {
				assignCalled = true
				assert.Equal(t, clientID, a.ClientID)
				assert.Equal(t, roleID, a.RoleID)
				assert.Equal(t, "operator-1", a.AssignedBy)
				return nil
			},
		}
		d.auditEmitter = audit
	})

	err := svc.AssignRole(context.Background(), clientID, roleID, "operator-1")
	require.NoError(t, err)
	assert.True(t, assignCalled)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.assign", audit.events[0].Action)
	assert.Equal(t, clientID.String(), audit.events[0].TargetID)
}

func TestClientService_AssignRole_Idempotent(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	callCount := 0

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.clientRoleRepo = &mockClientRoleRepository{
			assignFn: func(_ context.Context, _ *domain.ClientRoleAssignment) error {
				callCount++
				return nil
			},
		}
	})

	require.NoError(t, svc.AssignRole(context.Background(), clientID, roleID, "op"))
	require.NoError(t, svc.AssignRole(context.Background(), clientID, roleID, "op"))
	assert.Equal(t, 2, callCount)
}

func TestClientService_AssignRole_NonActiveClient(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{Status: domain.ClientStatusDeleted}, nil
			},
		}
	})

	err := svc.AssignRole(context.Background(), uuid.New(), uuid.New(), "op")
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrClientNotActive))
}

func TestClientService_RevokeRole_Success(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	revokeCalled := false

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.clientRoleRepo = &mockClientRoleRepository{
			revokeFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
				revokeCalled = true
				return nil
			},
		}
		d.auditEmitter = audit
	})

	err := svc.RevokeRole(context.Background(), clientID, roleID)
	require.NoError(t, err)
	assert.True(t, revokeCalled)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.revoke", audit.events[0].Action)
}

func TestClientService_RevokeRole_NotFound(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{Status: domain.ClientStatusActive}, nil
			},
		}
		d.clientRoleRepo = &mockClientRoleRepository{
			revokeFn: func(_ context.Context, _ uuid.UUID, _ uuid.UUID) error {
				return domain.ErrNotFound
			},
		}
	})

	err := svc.RevokeRole(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound))
}

// --- T030: Path Rule Grant/Revoke ---

func TestClientService_GrantPathRule_Success(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	authzCache := mustNewCache(30*time.Second, 0)
	authzCache.Set(clientID, []domain.PathRule{})

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
		d.cache = authzCache
	})

	rule, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "payments/db-password",
		CreatedBy: "operator-1",
	})

	require.NoError(t, err)
	assert.NotEqual(t, uuid.Nil, rule.ID)
	assert.Equal(t, clientID, rule.ClientID)
	assert.Equal(t, "payments/db-password", rule.Pattern)
	assert.Equal(t, domain.PatternTypeExact, rule.PatternType)
	assert.Equal(t, "allow", rule.Effect)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.grant", audit.events[0].Action)

	_, cached := authzCache.Get(clientID)
	assert.False(t, cached, "cache should be invalidated after grant")
}

func TestClientService_GrantPathRule_WildcardPattern(t *testing.T) {
	clientID := uuid.New()

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
	})

	rule, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "payments/*",
		CreatedBy: "operator-1",
	})

	require.NoError(t, err)
	assert.Equal(t, domain.PatternTypePrefixWildcard, rule.PatternType)
}

func TestClientService_GrantPathRule_DuplicateRejection(t *testing.T) {
	clientID := uuid.New()

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			grantFn: func(_ context.Context, _ *domain.PathRule) error {
				return fmt.Errorf("%w: path rule already exists", domain.ErrConflict)
			},
		}
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "payments/db-password",
		CreatedBy: "operator-1",
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrConflict))
}

func TestClientService_GrantPathRule_NonActiveClient(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{Status: domain.ClientStatusDeleted}, nil
			},
		}
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  uuid.New(),
		Pattern:   "payments/*",
		CreatedBy: "op",
	})

	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrClientNotActive))
}

func TestClientService_GrantPathRule_InvalidPattern(t *testing.T) {
	clientID := uuid.New()

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "",
		CreatedBy: "op",
	})

	require.Error(t, err)
	assert.True(t, domain.IsValidationError(err))
}

func TestClientService_RevokePathRule_Success(t *testing.T) {
	ruleID := uuid.New()
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	authzCache := mustNewCache(30*time.Second, 0)
	authzCache.Set(clientID, []domain.PathRule{})

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{
					ID:       ruleID,
					ClientID: clientID,
					Pattern:  "payments/*",
				}, nil
			},
		}
		d.auditEmitter = audit
		d.cache = authzCache
	})

	err := svc.RevokePathRule(context.Background(), clientID, ruleID)
	require.NoError(t, err)

	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.revoke", audit.events[0].Action)

	_, cached := authzCache.Get(clientID)
	assert.False(t, cached, "cache should be invalidated after revoke")
}

func TestClientService_RevokePathRule_NotFound(t *testing.T) {
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return nil, domain.ErrNotFound
			},
		}
	})

	err := svc.RevokePathRule(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound))
}

// --- T082: Cross-client revocation must return 404 ---

func TestClientService_RevokePathRule_CrossClientReturnsNotFound(t *testing.T) {
	ruleID := uuid.New()
	ownerClientID := uuid.New()
	attackerClientID := uuid.New()

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: attackerClientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{
					ID:       ruleID,
					ClientID: ownerClientID,
					Pattern:  "payments/*",
				}, nil
			},
		}
	})

	err := svc.RevokePathRule(context.Background(), attackerClientID, ruleID)
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrNotFound), "cross-client revocation must return ErrNotFound")
}

// --- T125: RevokePathRule on deleted client returns ErrClientNotActive ---

func TestClientService_RevokePathRule_DeletedClientReturnsNotActive(t *testing.T) {
	ruleID := uuid.New()
	clientID := uuid.New()

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusDeleted}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{ID: ruleID, ClientID: clientID, Pattern: "payments/*"}, nil
			},
		}
	})

	err := svc.RevokePathRule(context.Background(), clientID, ruleID)
	require.Error(t, err)
	assert.True(t, errors.Is(err, domain.ErrClientNotActive), "RevokePathRule on deleted client must return ErrClientNotActive")
}

// --- T150: Consistent error wrapping ---

func TestClientService_Get_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("pg connection lost")
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getProfileFn: func(_ context.Context, _ uuid.UUID) (*domain.ClientProfile, error) {
				return nil, repoErr
			},
		}
	})

	_, err := svc.Get(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "get client profile")
}

func TestClientService_RevokeRole_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("network error")
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{Status: domain.ClientStatusActive}, nil
			},
		}
		d.clientRoleRepo = &mockClientRoleRepository{
			revokeFn: func(_ context.Context, _, _ uuid.UUID) error {
				return repoErr
			},
		}
	})

	err := svc.RevokeRole(context.Background(), uuid.New(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "revoke role")
}

func TestClientService_RevokePathRule_GetByID_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("timeout")
	clientID := uuid.New()
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return nil, repoErr
			},
		}
	})

	err := svc.RevokePathRule(context.Background(), clientID, uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "get path rule")
}

func TestClientService_RevokePathRule_Revoke_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("disk full")
	clientID := uuid.New()
	ruleID := uuid.New()
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{ID: ruleID, ClientID: clientID, Pattern: "p/*"}, nil
			},
			revokeFn: func(_ context.Context, _ uuid.UUID) error {
				return repoErr
			},
		}
	})

	err := svc.RevokePathRule(context.Background(), clientID, ruleID)
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "revoke path rule")
}

// --- T171: Bare error return wrapping ---

func TestClientService_Delete_GetByID_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("connection reset")
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return nil, repoErr
			},
		}
	})

	err := svc.Delete(context.Background(), uuid.New())
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "delete client")
}

func TestClientService_GrantPathRule_RepoGrant_Error_Wrapped(t *testing.T) {
	repoErr := errors.New("disk full")
	clientID := uuid.New()
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			grantFn: func(_ context.Context, _ *domain.PathRule) error {
				return repoErr
			},
		}
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "payments/db-password",
		CreatedBy: "operator-1",
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "grant path rule")
}

func TestClientService_RequireActiveClient_GetByID_RepoError_Wrapped(t *testing.T) {
	repoErr := errors.New("timeout")
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return nil, repoErr
			},
		}
	})

	err := svc.AssignRole(context.Background(), uuid.New(), uuid.New(), "op")
	require.Error(t, err)
	assert.True(t, errors.Is(err, repoErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "require active client")
}

func TestClientService_GrantPathRule_CacheInvalidation(t *testing.T) {
	clientID := uuid.New()
	authzCache := mustNewCache(30*time.Second, 0)

	authzCache.Set(clientID, []domain.PathRule{
		{ID: uuid.New(), ClientID: clientID, Pattern: "old/*"},
	})

	_, ok := authzCache.Get(clientID)
	require.True(t, ok, "precondition: cache should have entry")

	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.cache = authzCache
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "new/path",
		CreatedBy: "op",
	})
	require.NoError(t, err)

	_, ok = authzCache.Get(clientID)
	assert.False(t, ok, "cache entry should be invalidated after grant")
}

// --- FR-009: List emits no audit events ---

func TestClientService_List_NoAudit(t *testing.T) {
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.auditEmitter = audit
	})

	_, err := svc.List(context.Background(), domain.ListClientsQuery{PageSize: 10})
	require.NoError(t, err)
	require.Empty(t, audit.events, "List must not emit any audit events (FR-009)")
}

// --- T077: OTel Counter Tests ---

func TestClientService_OTel_CreatedCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewClientService(
		&mockClientRepository{},
		&mockClientRoleRepository{},
		&mockPathRuleRepository{},
		&mockAuditEmitter{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
	)
	require.NoError(t, err)

	_, err = svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "otel-test-agent",
	})
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterSum(rm, "admin_clients_created_total")
	assert.Equal(t, int64(1), val)
}

func TestClientService_OTel_DeletedCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()
	svc, err := NewClientService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockClientRoleRepository{},
		&mockPathRuleRepository{},
		&mockAuditEmitter{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
	)
	require.NoError(t, err)

	err = svc.Delete(context.Background(), clientID)
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterSum(rm, "admin_clients_deleted_total")
	assert.Equal(t, int64(1), val)
}

func TestClientService_OTel_CreatedCounterNotIncrementedOnError(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewClientService(
		&mockClientRepository{
			createFn: func(_ context.Context, _ *domain.Client) error {
				return errors.New("db error")
			},
		},
		&mockClientRoleRepository{},
		&mockPathRuleRepository{},
		&mockAuditEmitter{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
	)
	require.NoError(t, err)

	_, err = svc.Create(context.Background(), domain.CreateClientRequest{
		DisplayName: "fail-agent",
	})
	require.Error(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterSum(rm, "admin_clients_created_total")
	assert.Equal(t, int64(-1), val, "counter should not be incremented on error")
}

// --- T021 (US1): operator attribution on mutating methods ---

func testCtxWithOperator(name string) context.Context {
	return operator.WithIdentity(context.Background(), operator.Identity{Name: name})
}

func assertOperatorAuditEvent(t *testing.T, evt domain.AuditEvent, operatorName string) {
	t.Helper()
	assert.Equal(t, "operator", evt.ActorType)
	assert.Equal(t, operatorName, evt.ActorName)
	assert.Equal(t, operatorName, evt.ActorID)
}

func TestClientService_OperatorAttribution_Create(t *testing.T) {
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) { d.auditEmitter = audit })

	ctx := testCtxWithOperator("alice")
	_, err := svc.Create(ctx, domain.CreateClientRequest{DisplayName: "op-client"})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.create", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
}

func TestClientService_OperatorAttribution_Delete(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: id, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	ctx := testCtxWithOperator("alice")
	require.NoError(t, svc.Delete(ctx, clientID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.delete", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
}

func TestClientService_OperatorAttribution_AssignRole(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	ctx := testCtxWithOperator("alice")
	require.NoError(t, svc.AssignRole(ctx, clientID, roleID, "operator-1"))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.assign", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
	assert.Equal(t, "operator-1", audit.events[0].Metadata["assigned_by"])
}

func TestClientService_OperatorAttribution_RevokeRole(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	ctx := testCtxWithOperator("alice")
	require.NoError(t, svc.RevokeRole(ctx, clientID, roleID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.revoke", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
}

func TestClientService_OperatorAttribution_GrantPathRule(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	ctx := testCtxWithOperator("alice")
	_, err := svc.GrantPathRule(ctx, domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "secrets/*",
		CreatedBy: "rule-author",
	})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.grant", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
	assert.Equal(t, "rule-author", audit.events[0].Metadata["created_by"])
}

func TestClientService_OperatorAttribution_RevokePathRule(t *testing.T) {
	ruleID := uuid.New()
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{ID: ruleID, ClientID: clientID, Pattern: "secrets/*"}, nil
			},
		}
		d.auditEmitter = audit
	})

	ctx := testCtxWithOperator("alice")
	require.NoError(t, svc.RevokePathRule(ctx, clientID, ruleID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.revoke", audit.events[0].Action)
	assertOperatorAuditEvent(t, audit.events[0], "alice")
}

func TestClientService_OperatorAttribution_EmailOnly(t *testing.T) {
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) { d.auditEmitter = audit })

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Email: "ops@example.com"})
	_, err := svc.Create(ctx, domain.CreateClientRequest{DisplayName: "email-op-client"})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.create", audit.events[0].Action)
	assert.Equal(t, "operator", audit.events[0].ActorType)
	assert.Equal(t, "ops@example.com", audit.events[0].ActorID, "email used as actor ID when name absent")
	assert.Empty(t, audit.events[0].ActorName, "ActorName empty for email-only operator")
}

// --- T030 (US2): system attribution when no operator identity in ctx ---

func assertSystemAuditEvent(t *testing.T, evt domain.AuditEvent) {
	t.Helper()
	assert.Equal(t, "system", evt.ActorType)
	assert.Empty(t, evt.ActorName)
	assert.Equal(t, "system", evt.ActorID)
}

func TestClientService_SystemAttribution_Create(t *testing.T) {
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) { d.auditEmitter = audit })

	_, err := svc.Create(context.Background(), domain.CreateClientRequest{DisplayName: "sys-client"})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.create", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

func TestClientService_SystemAttribution_Delete(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: id, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	require.NoError(t, svc.Delete(context.Background(), clientID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.delete", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

func TestClientService_SystemAttribution_AssignRole(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	require.NoError(t, svc.AssignRole(context.Background(), clientID, roleID, "operator-1"))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.assign", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

func TestClientService_SystemAttribution_RevokeRole(t *testing.T) {
	clientID := uuid.New()
	roleID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	require.NoError(t, svc.RevokeRole(context.Background(), clientID, roleID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.role.revoke", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

func TestClientService_SystemAttribution_GrantPathRule(t *testing.T) {
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.auditEmitter = audit
	})

	_, err := svc.GrantPathRule(context.Background(), domain.GrantPathRuleRequest{
		ClientID:  clientID,
		Pattern:   "secrets/*",
		CreatedBy: "rule-author",
	})
	require.NoError(t, err)
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.grant", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

func TestClientService_SystemAttribution_RevokePathRule(t *testing.T) {
	ruleID := uuid.New()
	clientID := uuid.New()
	audit := &mockAuditEmitter{}
	svc := newTestClientService(func(d *clientServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.PathRule, error) {
				return &domain.PathRule{ID: ruleID, ClientID: clientID, Pattern: "secrets/*"}, nil
			},
		}
		d.auditEmitter = audit
	})

	require.NoError(t, svc.RevokePathRule(context.Background(), clientID, ruleID))
	require.Len(t, audit.events, 1)
	assert.Equal(t, "client.path.revoke", audit.events[0].Action)
	assertSystemAuditEvent(t, audit.events[0])
}

// --- T036 (US3): ActorName reaches audit.Actor.Name via the real emitter ---

func newCapturingAdminAuditEmitter(t *testing.T) (domain.AuditEmitter, func() audit.Event) {
	t.Helper()
	var captured audit.Event
	auditor := &mockAuditor{
		writeFn: func(_ context.Context, event audit.Event) (audit.WriteResult, error) {
			captured = event
			return audit.WriteResult{ID: "evt-1"}, nil
		},
	}
	emitter, err := NewAuditEmitter(auditor, "client-admin", zap.NewNop(), noop.Meter{}, traceNoop.Tracer{})
	require.NoError(t, err)
	return emitter, func() audit.Event { return captured }
}

func TestClientService_OperatorNameThreadedToAuditRecord(t *testing.T) {
	emitter, captured := newCapturingAdminAuditEmitter(t)
	svc, err := NewClientService(
		&mockClientRepository{},
		&mockClientRoleRepository{},
		&mockPathRuleRepository{},
		emitter,
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
	)
	require.NoError(t, err)

	ctx := testCtxWithOperator("alice")
	_, err = svc.Create(ctx, domain.CreateClientRequest{DisplayName: "us3-name-thread"})
	require.NoError(t, err)

	evt := captured()
	assert.Equal(t, "alice", evt.Actor.Name)
	assert.Equal(t, "alice", evt.Actor.ID)
	assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
}

func TestClientService_SystemNameEmptyInAuditRecord(t *testing.T) {
	emitter, captured := newCapturingAdminAuditEmitter(t)
	svc, err := NewClientService(
		&mockClientRepository{},
		&mockClientRoleRepository{},
		&mockPathRuleRepository{},
		emitter,
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
	)
	require.NoError(t, err)

	_, err = svc.Create(context.Background(), domain.CreateClientRequest{DisplayName: "us3-sys-name"})
	require.NoError(t, err)

	evt := captured()
	assert.Empty(t, evt.Actor.Name)
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.Type)
	assert.Equal(t, audit.ActorTypeSystem, evt.Actor.ID)
}
