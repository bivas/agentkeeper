package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func newTestAuthorizationService(opts ...func(*authzServiceDeps)) *authorizationService {
	deps := &authzServiceDeps{
		clientRepo:   &mockClientRepository{},
		pathRuleRepo: &mockPathRuleRepository{},
		cache:        cache.New(30 * time.Second),
		logger:       zap.NewNop(),
	}
	for _, o := range opts {
		o(deps)
	}
	return &authorizationService{
		clientRepo:   deps.clientRepo,
		pathRuleRepo: deps.pathRuleRepo,
		cache:        deps.cache,
		logger:       deps.logger,
	}
}

type authzServiceDeps struct {
	clientRepo   domain.ClientRepository
	pathRuleRepo domain.PathRuleRepository
	cache        *cache.AuthorizationCache
	logger       *zap.Logger
}

func TestAuthorizationService_ExactMatch(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{
					{
						ID:          ruleID,
						ClientID:    clientID,
						Pattern:     "payments/db-password",
						PatternType: domain.PatternTypeExact,
						Effect:      "allow",
					},
					{
						ID:          uuid.New(),
						ClientID:    clientID,
						Pattern:     "payments/*",
						PatternType: domain.PatternTypePrefixWildcard,
						Effect:      "allow",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/db-password")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	require.NotNil(t, result.MatchedRule)
	assert.Equal(t, ruleID, result.MatchedRule.ID)
	assert.Equal(t, domain.PatternTypeExact, result.MatchedRule.PatternType)
}

func TestAuthorizationService_PrefixMatch(t *testing.T) {
	clientID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{
					{
						ID:          uuid.New(),
						ClientID:    clientID,
						Pattern:     "payments/*",
						PatternType: domain.PatternTypePrefixWildcard,
						Effect:      "allow",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/api-key")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	require.NotNil(t, result.MatchedRule)
	assert.Equal(t, "payments/*", result.MatchedRule.Pattern)
}

func TestAuthorizationService_LongestPrefixMatch(t *testing.T) {
	clientID := uuid.New()
	longerRuleID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{
					{
						ID:          uuid.New(),
						ClientID:    clientID,
						Pattern:     "payments/*",
						PatternType: domain.PatternTypePrefixWildcard,
						Effect:      "allow",
					},
					{
						ID:          longerRuleID,
						ClientID:    clientID,
						Pattern:     "payments/secrets/*",
						PatternType: domain.PatternTypePrefixWildcard,
						Effect:      "allow",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/secrets/api-key")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	require.NotNil(t, result.MatchedRule)
	assert.Equal(t, longerRuleID, result.MatchedRule.ID)
}

func TestAuthorizationService_DefaultDeny(t *testing.T) {
	clientID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "secrets/something")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Nil(t, result.MatchedRule)
	assert.Equal(t, "no matching rule", result.DenialReason)
}

func TestAuthorizationService_NonActiveClientDenied(t *testing.T) {
	clientID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusDeleted}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/db-password")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, "client not active", result.DenialReason)
}

func TestAuthorizationService_ClientNotFound(t *testing.T) {
	svc := newTestAuthorizationService()

	result, err := svc.CheckAuthorization(context.Background(), uuid.New(), "payments/db-password")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, "client not found", result.DenialReason)
}

func TestAuthorizationService_CacheHit(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()
	authzCache := cache.New(30 * time.Second)

	cachedRules := []domain.PathRule{
		{
			ID:          ruleID,
			ClientID:    clientID,
			Pattern:     "cached-path/secret",
			PatternType: domain.PatternTypeExact,
			Effect:      "allow",
		},
	}
	authzCache.Set(clientID, cachedRules)

	repoCallCount := 0
	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				repoCallCount++
				return nil, nil
			},
		}
		d.cache = authzCache
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "cached-path/secret")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.Equal(t, ruleID, result.MatchedRule.ID)
	assert.Equal(t, 0, repoCallCount, "repo should not be called on cache hit")
}

func TestAuthorizationService_CacheMiss(t *testing.T) {
	clientID := uuid.New()
	ruleID := uuid.New()
	authzCache := cache.New(30 * time.Second)

	repoCallCount := 0
	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				repoCallCount++
				return []domain.PathRule{
					{
						ID:          ruleID,
						ClientID:    clientID,
						Pattern:     "fresh-path/secret",
						PatternType: domain.PatternTypeExact,
						Effect:      "allow",
					},
				}, nil
			},
		}
		d.cache = authzCache
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "fresh-path/secret")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	assert.Equal(t, 1, repoCallCount, "repo should be called on cache miss")

	_, cached := authzCache.Get(clientID)
	assert.True(t, cached, "result should be cached after miss")
}

func TestAuthorizationService_ExactMatchPrecedence(t *testing.T) {
	clientID := uuid.New()
	exactRuleID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{
					{
						ID:          uuid.New(),
						ClientID:    clientID,
						Pattern:     "payments/*",
						PatternType: domain.PatternTypePrefixWildcard,
						Effect:      "allow",
					},
					{
						ID:          exactRuleID,
						ClientID:    clientID,
						Pattern:     "payments/db-password",
						PatternType: domain.PatternTypeExact,
						Effect:      "allow",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/db-password")
	require.NoError(t, err)
	assert.True(t, result.Allowed)
	require.NotNil(t, result.MatchedRule)
	assert.Equal(t, exactRuleID, result.MatchedRule.ID)
	assert.Equal(t, domain.PatternTypeExact, result.MatchedRule.PatternType)
}

func TestAuthorizationService_NoRulesDefaultDeny(t *testing.T) {
	clientID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "anything")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, "no matching rule", result.DenialReason)
}

func TestAuthorizationService_SuspendedClientDenied(t *testing.T) {
	clientID := uuid.New()

	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusSuspended}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/db-password")
	require.NoError(t, err)
	assert.False(t, result.Allowed)
	assert.Equal(t, "client not active", result.DenialReason)
}
