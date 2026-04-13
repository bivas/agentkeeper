package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/domain"
)

type authorizationService struct {
	clientRepo   domain.ClientRepository
	pathRuleRepo domain.PathRuleRepository
	cache        *cache.AuthorizationCache
	logger       *zap.Logger
}

// NewAuthorizationService creates an AuthorizationService with the given dependencies.
func NewAuthorizationService(
	clientRepo domain.ClientRepository,
	pathRuleRepo domain.PathRuleRepository,
	authzCache *cache.AuthorizationCache,
	logger *zap.Logger,
) domain.AuthorizationService {
	return &authorizationService{
		clientRepo:   clientRepo,
		pathRuleRepo: pathRuleRepo,
		cache:        authzCache,
		logger:       logger,
	}
}

func (s *authorizationService) CheckAuthorization(ctx context.Context, clientID uuid.UUID, path string) (*domain.AuthorizationResult, error) {
	client, err := s.clientRepo.GetByID(ctx, clientID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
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
		return nil, err
	}

	if client.Status != domain.ClientStatusActive {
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
		return nil, err
	}

	result := evaluate(rules, path)

	s.logger.Info("admin.authz.checked",
		zap.String("client_id", clientID.String()),
		zap.String("path", path),
		zap.Bool("allowed", result.Allowed),
	)

	return result, nil
}

func (s *authorizationService) loadRules(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	if rules, ok := s.cache.Get(clientID); ok {
		s.logger.Debug("admin.authz.cache_hit", zap.String("client_id", clientID.String()))
		return rules, nil
	}

	s.logger.Debug("admin.authz.cache_miss", zap.String("client_id", clientID.String()))

	rules, err := s.pathRuleRepo.ListByClient(ctx, clientID)
	if err != nil {
		return nil, err
	}

	s.cache.Set(clientID, rules)
	return rules, nil
}

// evaluate implements: exact match first, then longest prefix match, then default deny.
func evaluate(rules []domain.PathRule, path string) *domain.AuthorizationResult {
	for i := range rules {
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
