package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceNoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
)

func newTestAuthorizationService(opts ...func(*authzServiceDeps)) *authorizationService {
	deps := &authzServiceDeps{
		clientRepo:   &mockClientRepository{},
		pathRuleRepo: &mockPathRuleRepository{},
		cache:        mustNewCache(30*time.Second, 0),
		logger:       zap.NewNop(),
	}
	for _, o := range opts {
		o(deps)
	}
	svc, err := NewAuthorizationService(
		deps.clientRepo,
		deps.pathRuleRepo,
		deps.cache,
		deps.logger,
		noop.Meter{},
		traceNoop.Tracer{},
	)
	if err != nil {
		panic("newTestAuthorizationService: " + err.Error())
	}
	return svc.(*authorizationService)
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
	authzCache := mustNewCache(30*time.Second, 0)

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
	authzCache := mustNewCache(30*time.Second, 0)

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

// --- T075: OTel Metrics & Trace Span Tests ---

func TestAuthorizationService_OTel_DecisionsCounterAllowed(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return []domain.PathRule{{
					ID: uuid.New(), ClientID: clientID,
					Pattern: "secrets/*", PatternType: domain.PatternTypePrefixWildcard, Effect: "allow",
				}}, nil
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "secrets/key")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterDataPoint(t, rm, "admin_authz_decisions_total", "result", "allowed")
	assert.Equal(t, int64(1), val)
}

func TestAuthorizationService_OTel_DecisionsCounterDenied(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, nil
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "forbidden/path")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterDataPoint(t, rm, "admin_authz_decisions_total", "result", "denied")
	assert.Equal(t, int64(1), val)
}

func TestAuthorizationService_OTel_DurationHistogramRecorded(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, nil
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "any/path")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	found := findHistogramCount(rm, "admin_authz_duration_seconds")
	assert.Equal(t, uint64(1), found)
}

func TestAuthorizationService_OTel_CacheHitCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()
	authzCache := mustNewCache(30*time.Second, 0)
	authzCache.Set(clientID, []domain.PathRule{{
		ID: uuid.New(), ClientID: clientID,
		Pattern: "cached/*", PatternType: domain.PatternTypePrefixWildcard, Effect: "allow",
	}})

	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{},
		authzCache,
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "cached/key")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterSum(rm, "admin_authz_cache_hits_total")
	assert.Equal(t, int64(1), val)
}

func TestAuthorizationService_OTel_CacheMissCounter(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	clientID := uuid.New()

	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, nil
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "uncached/path")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterSum(rm, "admin_authz_cache_misses_total")
	assert.Equal(t, int64(1), val)
}

func TestAuthorizationService_OTel_TraceSpan(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	clientID := uuid.New()
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, nil
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
		tracer,
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "any/path")
	require.NoError(t, err)

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "authz.evaluate", spans[0].Name)
}

func TestAuthorizationService_OTel_DecisionsCounterClientNotFound(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	svc, err := NewAuthorizationService(
		&mockClientRepository{},
		&mockPathRuleRepository{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		meter,
		traceNoop.Tracer{},
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), uuid.New(), "any/path")
	require.NoError(t, err)

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))

	val := findCounterDataPoint(t, rm, "admin_authz_decisions_total", "reason", "client not found")
	assert.Equal(t, int64(1), val)
}

// --- T093: Non-allow effect rule is denied ---

func TestAuthorizationService_NonAllowEffectExactMatch_Denied(t *testing.T) {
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
						Pattern:     "payments/db-password",
						PatternType: domain.PatternTypeExact,
						Effect:      "deny",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/db-password")
	require.NoError(t, err)
	assert.False(t, result.Allowed, "non-allow effect should result in denial")
	assert.Equal(t, "no matching rule", result.DenialReason)
}

func TestAuthorizationService_NonAllowEffectPrefixMatch_Denied(t *testing.T) {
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
						Effect:      "deny",
					},
				}, nil
			},
		}
	})

	result, err := svc.CheckAuthorization(context.Background(), clientID, "payments/api-key")
	require.NoError(t, err)
	assert.False(t, result.Allowed, "non-allow prefix rule should result in denial")
	assert.Equal(t, "no matching rule", result.DenialReason)
}

// --- T143: Span error recording on infrastructure errors ---

func TestAuthorizationService_SpanRecordsError_OnClientLookupFailure(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	infraErr := errors.New("connection refused")
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return nil, infraErr
			},
		},
		&mockPathRuleRepository{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
		tracer,
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), uuid.New(), "any/path")
	require.Error(t, err)

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "authz.evaluate", spans[0].Name)
	assert.Equal(t, codes.Error, spans[0].Status.Code)
	assert.Equal(t, "client lookup failed", spans[0].Status.Description)
	require.NotEmpty(t, spans[0].Events)
	foundErr := false
	for _, evt := range spans[0].Events {
		if evt.Name == "exception" {
			foundErr = true
		}
	}
	assert.True(t, foundErr, "span should have recorded an error event")
}

func TestAuthorizationService_SpanRecordsError_OnLoadRulesFailure(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	clientID := uuid.New()
	svc, err := NewAuthorizationService(
		&mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		},
		&mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, errors.New("db timeout")
			},
		},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
		tracer,
	)
	require.NoError(t, err)

	_, err = svc.CheckAuthorization(context.Background(), clientID, "any/path")
	require.Error(t, err)

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, "authz.evaluate", spans[0].Name)
	assert.Equal(t, codes.Error, spans[0].Status.Code)
	assert.Equal(t, "load rules failed", spans[0].Status.Description)
	require.NotEmpty(t, spans[0].Events)
	foundErr := false
	for _, evt := range spans[0].Events {
		if evt.Name == "exception" {
			foundErr = true
		}
	}
	assert.True(t, foundErr, "span should have recorded an error event")
}

func TestAuthorizationService_SpanNoError_OnErrNotFound(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	tracer := tp.Tracer("test")

	svc, err := NewAuthorizationService(
		&mockClientRepository{},
		&mockPathRuleRepository{},
		mustNewCache(30*time.Second, 0),
		zap.NewNop(),
		noop.Meter{},
		tracer,
	)
	require.NoError(t, err)

	result, err := svc.CheckAuthorization(context.Background(), uuid.New(), "any/path")
	require.NoError(t, err)
	assert.False(t, result.Allowed)

	spans := exporter.GetSpans()
	require.Len(t, spans, 1)
	assert.Equal(t, codes.Unset, spans[0].Status.Code)
}

// --- T150: Error wrapping in authorization service ---

func TestAuthorizationService_CheckAuthorization_ClientLookupError_Wrapped(t *testing.T) {
	infraErr := errors.New("connection refused")
	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return nil, infraErr
			},
		}
	})

	_, err := svc.CheckAuthorization(context.Background(), uuid.New(), "any/path")
	require.Error(t, err)
	assert.True(t, errors.Is(err, infraErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "lookup client")
}

func TestAuthorizationService_CheckAuthorization_LoadRulesError_Wrapped(t *testing.T) {
	rulesErr := errors.New("db timeout")
	clientID := uuid.New()
	svc := newTestAuthorizationService(func(d *authzServiceDeps) {
		d.clientRepo = &mockClientRepository{
			getByIDFn: func(_ context.Context, _ uuid.UUID) (*domain.Client, error) {
				return &domain.Client{ID: clientID, Status: domain.ClientStatusActive}, nil
			},
		}
		d.pathRuleRepo = &mockPathRuleRepository{
			listByClientFn: func(_ context.Context, _ uuid.UUID) ([]domain.PathRule, error) {
				return nil, rulesErr
			},
		}
	})

	_, err := svc.CheckAuthorization(context.Background(), clientID, "any/path")
	require.Error(t, err)
	assert.True(t, errors.Is(err, rulesErr), "original error must be preserved")
	assert.Contains(t, err.Error(), "list rules for client")
}

func TestAuthorizationService_MixedEffects_AllowWins(t *testing.T) {
	clientID := uuid.New()
	allowRuleID := uuid.New()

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
						Pattern:     "payments/db-password",
						PatternType: domain.PatternTypeExact,
						Effect:      "deny",
					},
					{
						ID:          allowRuleID,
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
	assert.True(t, result.Allowed, "allow rule should be matched, deny skipped")
	require.NotNil(t, result.MatchedRule)
	assert.Equal(t, allowRuleID, result.MatchedRule.ID)
}

// findCounterSum returns the total sum across all data points for a named counter.
func findCounterSum(rm metricdata.ResourceMetrics, metricName string) int64 {
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			var total int64
			for _, dp := range sum.DataPoints {
				total += dp.Value
			}
			return total
		}
	}
	return -1
}

// findHistogramCount returns the total count across all data points for a named histogram.
func findHistogramCount(rm metricdata.ResourceMetrics, metricName string) uint64 {
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				continue
			}
			var total uint64
			for _, dp := range hist.DataPoints {
				total += dp.Count
			}
			return total
		}
	}
	return 0
}
