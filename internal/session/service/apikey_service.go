package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

// APIKeyServiceImpl implements domain.APIKeyService.
type APIKeyServiceImpl struct {
	repo             domain.APIKeyRepository
	registry         domain.ClientRegistryClient
	audit            domain.AuditEmitter
	maxKeysPerClient int

	logger      *zap.Logger
	tracer      trace.Tracer
	meter       metric.Meter
	opCount     metric.Int64Counter
	resDur      metric.Float64Histogram
	activeCount metric.Int64UpDownCounter
}

// NewAPIKeyService creates an APIKeyService with all dependencies.
func NewAPIKeyService(
	repo domain.APIKeyRepository,
	registry domain.ClientRegistryClient,
	audit domain.AuditEmitter,
	maxKeysPerClient int,
	logger *zap.Logger,
	meter metric.Meter,
	tracer trace.Tracer,
) (domain.APIKeyService, error) {
	opCount, err := meter.Int64Counter("apikey_operations_total",
		metric.WithDescription("Total API key operations"),
	)
	if err != nil {
		return nil, fmt.Errorf("create apikey operations counter: %w", err)
	}
	resDur, err := meter.Float64Histogram("apikey_resolve_duration_seconds",
		metric.WithDescription("Duration of API key resolve operations"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, fmt.Errorf("create apikey resolve duration histogram: %w", err)
	}
	activeCount, err := meter.Int64UpDownCounter("apikey_active_count",
		metric.WithDescription("Current number of active API keys"),
	)
	if err != nil {
		return nil, fmt.Errorf("create apikey active count gauge: %w", err)
	}
	return &APIKeyServiceImpl{
		repo:             repo,
		registry:         registry,
		audit:            audit,
		maxKeysPerClient: maxKeysPerClient,
		logger:           logger,
		tracer:           tracer,
		meter:            meter,
		opCount:          opCount,
		resDur:           resDur,
		activeCount:      activeCount,
	}, nil
}

// Create generates a new API key for the given client, persists its SHA-256
// hash, and returns the key entity plus the plaintext (returned exactly once).
func (s *APIKeyServiceImpl) Create(ctx context.Context, clientID uuid.UUID, expiresAt *time.Time) (*domain.APIKey, string, error) {
	ctx, span := s.tracer.Start(ctx, "apikey.create",
		trace.WithAttributes(attribute.String("client_id", clientID.String())),
	)
	defer span.End()

	if _, err := s.registry.GetClient(ctx, clientID); err != nil {
		span.RecordError(err)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"), attribute.String("result", "error"),
		))
		return nil, "", err
	}

	count, err := s.repo.CountActiveByClientID(ctx, clientID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "count active keys failed")
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"), attribute.String("result", "error"),
		))
		return nil, "", err
	}
	if count >= s.maxKeysPerClient {
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"), attribute.String("result", "error"),
		))
		return nil, "", domain.ErrKeyLimitReached
	}

	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		span.RecordError(err)
		return nil, "", fmt.Errorf("%w: generate api key: %w", domain.ErrInfrastructure, err)
	}
	hexBody := hex.EncodeToString(secretBytes)
	plaintext := "agk_" + hexBody

	prefix := hexBody[:8]

	h := sha256.Sum256([]byte(hexBody))
	keyHash := hex.EncodeToString(h[:])

	now := time.Now().UTC()
	key := &domain.APIKey{
		ID:        uuid.New(),
		ClientID:  clientID,
		KeyHash:   keyHash,
		KeyPrefix: prefix,
		Status:    domain.APIKeyStatusActive,
		CreatedAt: now,
		ExpiresAt: expiresAt,
	}

	if err := s.repo.Create(ctx, key); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "persist api key failed")
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "create"), attribute.String("result", "error"),
		))
		return nil, "", err
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "apikey.created",
		ActorType:  "system",
		ActorID:    clientID.String(),
		TargetID:   key.ID.String(),
		TargetType: "api_key",
		Result:     "success",
		Metadata: map[string]string{
			"client_id":  clientID.String(),
			"key_id":     key.ID.String(),
			"key_prefix": prefix,
		},
	})

	s.activeCount.Add(ctx, 1)
	s.opCount.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "create"), attribute.String("result", "success"),
	))
	span.SetAttributes(attribute.String("key_prefix", prefix))

	s.logger.Info("apikey.created",
		zap.String("key_id", key.ID.String()),
		zap.String("client_id", clientID.String()),
		zap.String("key_prefix", prefix),
	)

	return key, plaintext, nil
}

// List returns all API keys for the given client.
func (s *APIKeyServiceImpl) List(ctx context.Context, clientID uuid.UUID) ([]domain.APIKey, error) {
	ctx, span := s.tracer.Start(ctx, "apikey.list",
		trace.WithAttributes(attribute.String("client_id", clientID.String())),
	)
	defer span.End()

	keys, err := s.repo.ListByClientID(ctx, clientID)
	if err != nil {
		span.RecordError(err)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "list"), attribute.String("result", "error"),
		))
		return nil, err
	}

	s.opCount.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "list"), attribute.String("result", "success"),
	))
	return keys, nil
}

// Revoke invalidates an API key immediately.
func (s *APIKeyServiceImpl) Revoke(ctx context.Context, keyID uuid.UUID) error {
	ctx, span := s.tracer.Start(ctx, "apikey.revoke",
		trace.WithAttributes(attribute.String("key_id", keyID.String())),
	)
	defer span.End()

	now := time.Now().UTC()
	key, err := s.repo.Revoke(ctx, keyID, now)
	if err != nil {
		span.RecordError(err)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "revoke"), attribute.String("result", "error"),
		))
		return err
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "apikey.revoked",
		ActorType:  "system",
		ActorID:    key.ClientID.String(),
		TargetID:   keyID.String(),
		TargetType: "api_key",
		Result:     "success",
		Metadata: map[string]string{
			"key_id":     keyID.String(),
			"client_id":  key.ClientID.String(),
			"key_prefix": key.KeyPrefix,
		},
	})

	s.activeCount.Add(ctx, -1)
	s.opCount.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "revoke"), attribute.String("result", "success"),
	))
	span.SetAttributes(attribute.String("key_prefix", key.KeyPrefix))

	s.logger.Info("apikey.revoked",
		zap.String("key_id", keyID.String()),
		zap.String("client_id", key.ClientID.String()),
		zap.String("key_prefix", key.KeyPrefix),
	)

	return nil
}

// Resolve maps a raw API key to a client identity. Returns ErrKeyNotFound for
// not-found, revoked, and expired keys (FR-018 — identical error).
func (s *APIKeyServiceImpl) Resolve(ctx context.Context, rawKey string) (*domain.ResolvedIdentity, error) {
	start := time.Now()
	ctx, span := s.tracer.Start(ctx, "apikey.resolve")
	defer span.End()
	defer func() {
		s.resDur.Record(ctx, time.Since(start).Seconds())
	}()

	if len(rawKey) <= 4 || rawKey[:4] != "agk_" {
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "resolve"), attribute.String("result", "error"),
		))
		return nil, domain.ErrKeyNotFound
	}

	hexBody := rawKey[4:]
	h := sha256.Sum256([]byte(hexBody))
	keyHash := hex.EncodeToString(h[:])

	key, err := s.repo.GetByKeyHash(ctx, keyHash)
	if err != nil {
		span.RecordError(err)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "resolve"), attribute.String("result", "error"),
		))
		if errors.Is(err, domain.ErrKeyNotFound) {
			return nil, domain.ErrKeyNotFound
		}
		return nil, err
	}

	if key.Status != domain.APIKeyStatusActive {
		s.logger.Warn("apikey.resolve.failed",
			zap.String("key_prefix", key.KeyPrefix),
			zap.String("reason", "revoked"),
		)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "resolve"), attribute.String("result", "error"),
		))
		return nil, domain.ErrKeyNotFound
	}

	if key.ExpiresAt != nil && !key.ExpiresAt.After(time.Now().UTC()) {
		s.logger.Warn("apikey.resolve.failed",
			zap.String("key_prefix", key.KeyPrefix),
			zap.String("reason", "expired"),
		)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "resolve"), attribute.String("result", "error"),
		))
		return nil, domain.ErrKeyNotFound
	}

	client, err := s.registry.GetClient(ctx, key.ClientID)
	if err != nil {
		span.RecordError(err)
		s.opCount.Add(ctx, 1, metric.WithAttributes(
			attribute.String("operation", "resolve"), attribute.String("result", "error"),
		))
		return nil, err
	}

	if updateErr := s.repo.UpdateLastValidated(ctx, key.ID, time.Now().UTC()); updateErr != nil {
		s.logger.Warn("apikey.update_last_validated_failed",
			zap.String("key_id", key.ID.String()),
			zap.Error(updateErr),
		)
	}

	identity := &domain.ResolvedIdentity{
		ClientID:     key.ClientID,
		ClientStatus: client.Status,
		KeyID:        key.ID,
		KeyPrefix:    key.KeyPrefix,
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "apikey.resolve.success",
		ActorType:  "system",
		ActorID:    key.KeyPrefix,
		TargetID:   key.ID.String(),
		TargetType: "api_key",
		Result:     "success",
		Metadata: map[string]string{
			"client_id":  key.ClientID.String(),
			"key_id":     key.ID.String(),
			"key_prefix": key.KeyPrefix,
		},
	})

	s.opCount.Add(ctx, 1, metric.WithAttributes(
		attribute.String("operation", "resolve"), attribute.String("result", "success"),
	))
	span.SetAttributes(attribute.String("key_prefix", key.KeyPrefix))

	s.logger.Info("apikey.resolve.success",
		zap.String("key_prefix", key.KeyPrefix),
		zap.String("client_id", key.ClientID.String()),
	)

	return identity, nil
}
