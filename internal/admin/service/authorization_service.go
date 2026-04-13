package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type authorizationService struct {
	clientRepo   domain.ClientRepository
	pathRuleRepo domain.PathRuleRepository
	cache        *cache.AuthorizationCache
	logger       *zap.Logger

	decisionsCounter metric.Int64Counter
	durationHist     metric.Float64Histogram
	cacheHitsCounter metric.Int64Counter
	cacheMissCounter metric.Int64Counter
	tracer           trace.Tracer
}

// NewAuthorizationService creates an AuthorizationService with the given dependencies.
func NewAuthorizationService(
	clientRepo domain.ClientRepository,
	pathRuleRepo domain.PathRuleRepository,
	authzCache *cache.AuthorizationCache,
	logger *zap.Logger,
	meter metric.Meter,
	tracer trace.Tracer,
) (domain.AuthorizationService, error) {
	decisions, err := meter.Int64Counter("admin_authz_decisions_total",
		metric.WithDescription("Total authorization decisions"),
	)
	if err != nil {
		return nil, fmt.Errorf("create authz_decisions counter: %w", err)
	}
	duration, err := meter.Float64Histogram("admin_authz_duration_seconds",
		metric.WithDescription("Authorization evaluation duration in seconds"),
	)
	if err != nil {
		return nil, fmt.Errorf("create authz_duration histogram: %w", err)
	}
	cacheHits, err := meter.Int64Counter("admin_authz_cache_hits_total",
		metric.WithDescription("Total authorization cache hits"),
	)
	if err != nil {
		return nil, fmt.Errorf("create authz_cache_hits counter: %w", err)
	}
	cacheMisses, err := meter.Int64Counter("admin_authz_cache_misses_total",
		metric.WithDescription("Total authorization cache misses"),
	)
	if err != nil {
		return nil, fmt.Errorf("create authz_cache_misses counter: %w", err)
	}
	return &authorizationService{
		clientRepo:       clientRepo,
		pathRuleRepo:     pathRuleRepo,
		cache:            authzCache,
		logger:           logger,
		decisionsCounter: decisions,
		durationHist:     duration,
		cacheHitsCounter: cacheHits,
		cacheMissCounter: cacheMisses,
		tracer:           tracer,
	}, nil
}

func (s *authorizationService) CheckAuthorization(ctx context.Context, clientID uuid.UUID, path string) (*domain.AuthorizationResult, error) {
	ctx, span := s.tracer.Start(ctx, "authz.evaluate")
	defer span.End()

	start := time.Now()

	client, err := s.clientRepo.GetByID(ctx, clientID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			s.recordDecision(ctx, start, "denied", "client not found")
			s.logger.Info("admin.authz.checked",
				zap.String("client_id", clientID.String()),
				zap.String("path", path),
				zap.Bool("allowed", false),
				zap.String("reason", "client not found"),
			)
			return &domain.AuthorizationResult{
				Allowed:      false,
				DenialReason: "client not found",
			}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "client lookup failed")
		return nil, fmt.Errorf("lookup client: %w", err)
	}

	if client.Status != domain.ClientStatusActive {
		s.recordDecision(ctx, start, "denied", "client not active")
		s.logger.Info("admin.authz.checked",
			zap.String("client_id", clientID.String()),
			zap.String("path", path),
			zap.Bool("allowed", false),
			zap.String("reason", "client not active"),
		)
		return &domain.AuthorizationResult{
			Allowed:      false,
			DenialReason: "client not active",
		}, nil
	}

	rules, err := s.loadRules(ctx, clientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "load rules failed")
		return nil, fmt.Errorf("list rules for client %s: %w", clientID, err)
	}

	result := evaluate(rules, path)

	if result.Allowed {
		s.recordDecision(ctx, start, "allowed", "rule matched")
	} else {
		s.recordDecision(ctx, start, "denied", result.DenialReason)
	}

	s.logger.Info("admin.authz.checked",
		zap.String("client_id", clientID.String()),
		zap.String("path", path),
		zap.Bool("allowed", result.Allowed),
	)

	return result, nil
}

func (s *authorizationService) recordDecision(ctx context.Context, start time.Time, result, reason string) {
	attrs := metric.WithAttributes(
		attribute.String("result", result),
		attribute.String("reason", reason),
	)
	s.decisionsCounter.Add(ctx, 1, attrs)
	s.durationHist.Record(ctx, time.Since(start).Seconds(), attrs)
}

func (s *authorizationService) loadRules(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	if rules, ok := s.cache.Get(clientID); ok {
		s.cacheHitsCounter.Add(ctx, 1)
		s.logger.Debug("admin.authz.cache_hit", zap.String("client_id", clientID.String()))
		return rules, nil
	}

	s.cacheMissCounter.Add(ctx, 1)
	s.logger.Debug("admin.authz.cache_miss", zap.String("client_id", clientID.String()))

	rules, err := s.pathRuleRepo.ListByClient(ctx, clientID)
	if err != nil {
		return nil, err
	}

	s.cache.Set(clientID, rules)
	return rules, nil
}

// evaluate implements: exact match first, then longest prefix match, then default deny.
// Only rules with Effect == "allow" are considered; non-allow rules are skipped.
func evaluate(rules []domain.PathRule, path string) *domain.AuthorizationResult {
	for i := range rules {
		if rules[i].Effect != "allow" {
			continue
		}
		if rules[i].PatternType == domain.PatternTypeExact && rules[i].Pattern == path {
			return &domain.AuthorizationResult{
				Allowed:     true,
				MatchedRule: &rules[i],
			}
		}
	}

	var bestMatch *domain.PathRule
	bestLen := 0

	for i := range rules {
		if rules[i].Effect != "allow" {
			continue
		}
		if rules[i].PatternType != domain.PatternTypePrefixWildcard {
			continue
		}
		prefix := strings.TrimSuffix(rules[i].Pattern, "*")
		if strings.HasPrefix(path, prefix) && len(prefix) > bestLen {
			bestLen = len(prefix)
			bestMatch = &rules[i]
		}
	}

	if bestMatch != nil {
		return &domain.AuthorizationResult{
			Allowed:     true,
			MatchedRule: bestMatch,
		}
	}

	return &domain.AuthorizationResult{
		Allowed:      false,
		DenialReason: "no matching rule",
	}
}
