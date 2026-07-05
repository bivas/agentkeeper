// Package service implements business logic for the session-manager domain.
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

	sessioncache "github.com/bivas/agentkeeper/internal/session/cache"
	"github.com/bivas/agentkeeper/internal/session/domain"
	"github.com/bivas/agentkeeper/pkg/operator"
)

// SessionServiceImpl implements domain.SessionService.
type SessionServiceImpl struct {
	sessions domain.SessionRepository
	creds    domain.CredentialRepository
	auth     domain.Authenticator
	registry domain.ClientRegistryClient
	cache    domain.SessionCache
	audit    domain.AuditEmitter
	ttl      time.Duration

	logSuccessfulValidations bool

	logger           *zap.Logger
	meter            metric.Meter
	tracer           trace.Tracer
	createCounter    metric.Int64Counter
	validateCounter  metric.Int64Counter
	validateDuration metric.Float64Histogram
	refreshCounter   metric.Int64Counter
	revokeCounter    metric.Int64Counter
	sweepCounter     metric.Int64Counter
	listCounter      metric.Int64Counter
	listDuration     metric.Float64Histogram
}

// NewSessionService creates a SessionService with all dependencies.
func NewSessionService(
	sessions domain.SessionRepository,
	creds domain.CredentialRepository,
	auth domain.Authenticator,
	registry domain.ClientRegistryClient,
	cache domain.SessionCache,
	audit domain.AuditEmitter,
	logger *zap.Logger,
	meter metric.Meter,
	tracer trace.Tracer,
	ttl time.Duration,
	opts ...Option,
) (domain.SessionService, error) {
	if cache == nil {
		cache = sessioncache.Noop()
	}

	createCounter, err := meter.Int64Counter("session_create_total",
		metric.WithDescription("Total session create attempts"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_create_total counter: %w", err)
	}
	validateCounter, err := meter.Int64Counter("session_validate_total",
		metric.WithDescription("Total session validate outcomes"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_validate_total counter: %w", err)
	}
	validateDuration, err := meter.Float64Histogram("session_validate_duration_seconds",
		metric.WithDescription("Session validate duration in seconds"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_validate_duration_seconds histogram: %w", err)
	}
	refreshCounter, err := meter.Int64Counter("session_refresh_total",
		metric.WithDescription("Total session refresh outcomes"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_refresh_total counter: %w", err)
	}
	revokeCounter, err := meter.Int64Counter("session_revoke_total",
		metric.WithDescription("Total session revoke operations"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_revoke_total counter: %w", err)
	}
	sweepCounter, err := meter.Int64Counter("session_sweep_expired_total",
		metric.WithDescription("Total sessions marked expired by sweep"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_sweep_expired_total counter: %w", err)
	}
	listCounter, err := meter.Int64Counter("session_list_total",
		metric.WithDescription("Total session list outcomes"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_list_total counter: %w", err)
	}
	listDuration, err := meter.Float64Histogram("session_list_duration_seconds",
		metric.WithDescription("Session list duration in seconds"),
	)
	if err != nil {
		return nil, fmt.Errorf("create session_list_duration_seconds histogram: %w", err)
	}

	svc := &SessionServiceImpl{
		sessions:         sessions,
		creds:            creds,
		auth:             auth,
		registry:         registry,
		cache:            cache,
		audit:            audit,
		ttl:              ttl,
		logger:           logger,
		meter:            meter,
		tracer:           tracer,
		createCounter:    createCounter,
		validateCounter:  validateCounter,
		validateDuration: validateDuration,
		refreshCounter:   refreshCounter,
		revokeCounter:    revokeCounter,
		sweepCounter:     sweepCounter,
		listCounter:      listCounter,
		listDuration:     listDuration,
	}
	for _, o := range opts {
		o(svc)
	}
	return svc, nil
}

// Option configures optional SessionService behaviour.
type Option func(*SessionServiceImpl)

// WithLogSuccessfulValidations enables audit emission for successful validations.
func WithLogSuccessfulValidations(enabled bool) Option {
	return func(s *SessionServiceImpl) {
		s.logSuccessfulValidations = enabled
	}
}

// Create authenticates the client, issues a new session, persists it, and returns the raw bearer token.
// A zero ttl means "use server default". When rotatesFrom is non-nil, the create is treated as a rotation
// successor only if the referenced session exists and belongs to the same authenticated client.
func (s *SessionServiceImpl) Create(ctx context.Context, clientID uuid.UUID, secret string, ttl time.Duration, rotatesFrom uuid.UUID) (*domain.Session, string, error) {
	ctx, span := s.tracer.Start(ctx, "session.create", trace.WithAttributes(attribute.String("client_id", clientID.String())))
	defer span.End()

	if err := s.auth.Authenticate(ctx, clientID, secret); err != nil {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.create-denied",
			ActorID:    clientID.String(),
			ActorType:  "client",
			TargetID:   clientID.String(),
			TargetType: "client",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "authentication_failed"},
		})
		s.createCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "denied")))
		s.logger.Warn("session.create.denied",
			zap.String("client_id", clientID.String()),
			zap.String("reason", "authentication_failed"),
			zap.Error(err),
		)
		return nil, "", err
	}

	rc, err := s.registry.GetClient(ctx, clientID)
	if err != nil {
		if !errors.Is(err, domain.ErrInfrastructure) {
			s.audit.Emit(ctx, domain.AuditEvent{
				Action:     "session.create-denied",
				ActorID:    clientID.String(),
				ActorType:  "client",
				TargetID:   clientID.String(),
				TargetType: "client",
				Result:     "denied",
				Metadata:   map[string]string{"reason": "client_not_active"},
			})
			s.createCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "denied")))
			s.logger.Warn("session.create.denied",
				zap.String("client_id", clientID.String()),
				zap.String("reason", "client_not_active"),
				zap.Error(err),
			)
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, "registry lookup failed")
		}
		return nil, "", err
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "token generation failed")
		return nil, "", fmt.Errorf("%w: generate token: %w", domain.ErrInfrastructure, err)
	}
	rawToken := hex.EncodeToString(tokenBytes)

	hash := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(hash[:])

	effectiveTTL := s.ttl
	if ttl > 0 && ttl < s.ttl {
		effectiveTTL = ttl
	}

	now := time.Now().UTC()
	session := &domain.Session{
		ID:             uuid.New(),
		ClientID:       clientID,
		TokenHash:      tokenHash,
		Status:         domain.SessionStatusActive,
		CreatedAt:      now,
		ExpiresAt:      now.Add(effectiveTTL),
		LastActivityAt: now,
	}

	rotationHonored := false
	if rotatesFrom != uuid.Nil {
		prior, err := s.sessions.GetByID(ctx, rotatesFrom)
		switch {
		case err == nil && prior.ClientID == clientID:
			session.RotatedAt = &now
			rotationHonored = true
		case err == nil:
			// Cross-client reference: never stamp another client's rotation
			// (R5), but this is distinguishable from "unknown session" and
			// worth a signal in case it indicates a misbehaving caller.
			s.logger.Warn("session.create.rotation_client_mismatch",
				zap.String("client_id", clientID.String()),
				zap.String("rotates_from", rotatesFrom.String()),
			)
		case errors.Is(err, domain.ErrNotFound):
			// Benign: the referenced session no longer exists or was never
			// created; the new session is simply not treated as a rotation.
		default:
			// An infra-class lookup failure must not be silently conflated
			// with "not found" — record it so a DB blip during rotation
			// lookups is observable rather than degrading rotatedAt tracking
			// with no signal.
			span.RecordError(err)
			s.logger.Warn("session.create.rotation_lookup_failed",
				zap.String("client_id", clientID.String()),
				zap.String("rotates_from", rotatesFrom.String()),
				zap.Error(err),
			)
		}
	}

	if err := session.Validate(); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session validation failed")
		return nil, "", err
	}

	if err := s.sessions.Create(ctx, session); err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session persist failed")
		return nil, "", err
	}

	metadata := map[string]string{
		"client_id": clientID.String(),
		"roles":     fmt.Sprintf("%v", rc.Roles),
	}
	if rotationHonored {
		metadata["rotated_from_session_id"] = rotatesFrom.String()
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "session.create",
		ActorID:    clientID.String(),
		ActorType:  "client",
		TargetID:   session.ID.String(),
		TargetType: "session",
		Result:     "success",
		Metadata:   metadata,
	})

	logFields := []zap.Field{
		zap.String("client_id", clientID.String()),
		zap.String("session_id", session.ID.String()),
	}
	if rotationHonored {
		logFields = append(logFields, zap.String("rotated_from", rotatesFrom.String()))
	}
	s.logger.Info("session.create.success", logFields...)

	createAttrs := []attribute.KeyValue{attribute.String("status", "success")}
	if rotationHonored {
		createAttrs = append(createAttrs, attribute.String("rotation", "true"))
	}
	s.createCounter.Add(ctx, 1, metric.WithAttributes(createAttrs...))

	return session, rawToken, nil
}

func validateMetricResult(denialReason string) string {
	switch denialReason {
	case "session not found":
		return "not_found"
	case "session revoked":
		return "revoked"
	case "session expired":
		return "expired"
	default:
		return "unknown"
	}
}

func (s *SessionServiceImpl) recordValidateOutcome(ctx context.Context, res *domain.ValidationResult) {
	if res.Valid {
		s.validateCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "valid")))
		s.logger.Debug("session.validate.success",
			zap.String("session_id", res.SessionID.String()),
			zap.String("client_id", res.ClientID.String()),
		)
		if s.logSuccessfulValidations {
			s.audit.Emit(ctx, domain.AuditEvent{
				Action:     "session.validate",
				ActorID:    res.ClientID.String(),
				ActorType:  "client",
				TargetID:   res.SessionID.String(),
				TargetType: "session",
				Result:     "success",
			})
		}
		return
	}
	result := validateMetricResult(res.DenialReason)
	s.validateCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	s.logger.Info("session.validate.denied",
		zap.String("result", result),
		zap.String("denial_reason", res.DenialReason),
	)
}

// Validate checks the bearer token against cache or storage and returns a validation outcome.
func (s *SessionServiceImpl) Validate(ctx context.Context, token string) (*domain.ValidationResult, error) {
	ctx, span := s.tracer.Start(ctx, "session.validate")
	defer span.End()

	start := time.Now()
	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	recordDuration := func(source string) {
		s.validateDuration.Record(ctx, time.Since(start).Seconds(),
			metric.WithAttributes(attribute.String("source", source)))
	}

	if entry, ok := s.cache.Get(tokenHash); ok {
		span.SetAttributes(attribute.String("source", "cache"))
		res, err := s.evaluateCacheEntry(ctx, entry)
		recordDuration("cache")
		if err != nil {
			return nil, err
		}
		s.recordValidateOutcome(ctx, res)
		return res, nil
	}

	span.SetAttributes(attribute.String("source", "db"))
	session, err := s.sessions.GetByTokenHash(ctx, tokenHash)
	if err != nil {
		recordDuration("db")
		if errors.Is(err, domain.ErrNotFound) {
			s.validateCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "not_found")))
			s.logger.Info("session.validate.denied",
				zap.String("result", "not_found"),
				zap.String("denial_reason", "session not found"),
			)
			s.audit.Emit(ctx, domain.AuditEvent{
				Action:     "session.validate-denied",
				ActorID:    "unknown",
				ActorType:  "system",
				TargetID:   "unknown",
				TargetType: "session",
				Result:     "denied",
				Metadata:   map[string]string{"reason": "session not found"},
			})
			return &domain.ValidationResult{Valid: false, DenialReason: "session not found"}, nil
		}
		span.RecordError(err)
		span.SetStatus(codes.Error, "token lookup failed")
		return nil, err
	}

	res, err := s.evaluateSession(ctx, session, tokenHash)
	recordDuration("db")
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "session evaluation failed")
		return nil, err
	}
	s.recordValidateOutcome(ctx, res)
	return res, nil
}

func (s *SessionServiceImpl) evaluateCacheEntry(ctx context.Context, entry *domain.CacheEntry) (*domain.ValidationResult, error) {
	now := time.Now().UTC()

	if entry.Status == domain.SessionStatusRevoked {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    entry.ClientID.String(),
			ActorType:  "client",
			TargetID:   entry.SessionID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session revoked"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session revoked"}, nil
	}

	if now.After(entry.ExpiresAt) {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    entry.ClientID.String(),
			ActorType:  "client",
			TargetID:   entry.SessionID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session expired"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session expired"}, nil
	}

	if err := s.sessions.UpdateLastActivity(ctx, entry.SessionID, now); err != nil {
		s.logger.Warn("session.update_last_activity.failed",
			zap.String("session_id", entry.SessionID.String()),
			zap.Error(err),
		)
	}

	return &domain.ValidationResult{
		Valid:        true,
		SessionID:    entry.SessionID,
		ClientID:     entry.ClientID,
		Roles:        entry.Roles,
		Status:       entry.Status,
		ExpiresAt:    entry.ExpiresAt,
		RemainingTTL: time.Until(entry.ExpiresAt),
	}, nil
}

func (s *SessionServiceImpl) evaluateSession(ctx context.Context, session *domain.Session, tokenHash string) (*domain.ValidationResult, error) {
	now := time.Now().UTC()

	if session.Status == domain.SessionStatusRevoked {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    session.ClientID.String(),
			ActorType:  "client",
			TargetID:   session.ID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session revoked"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session revoked"}, nil
	}

	if now.After(session.ExpiresAt) {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.validate-denied",
			ActorID:    session.ClientID.String(),
			ActorType:  "client",
			TargetID:   session.ID.String(),
			TargetType: "session",
			Result:     "denied",
			Metadata:   map[string]string{"reason": "session expired"},
		})
		return &domain.ValidationResult{Valid: false, DenialReason: "session expired"}, nil
	}

	rc, err := s.registry.GetClient(ctx, session.ClientID)
	if err != nil {
		if errors.Is(err, domain.ErrInfrastructure) {
			return nil, err
		}
		rc = &domain.RegistryClient{ID: session.ClientID, Roles: nil}
	}

	if err := s.sessions.UpdateLastActivity(ctx, session.ID, now); err != nil {
		s.logger.Warn("session.update_last_activity.failed",
			zap.String("session_id", session.ID.String()),
			zap.Error(err),
		)
	}

	s.cache.Store(&domain.CacheEntry{
		TokenHash: tokenHash,
		SessionID: session.ID,
		ClientID:  session.ClientID,
		Roles:     rc.Roles,
		Status:    session.Status,
		ExpiresAt: session.ExpiresAt,
		LoadedAt:  now,
	})

	return &domain.ValidationResult{
		Valid:        true,
		SessionID:    session.ID,
		ClientID:     session.ClientID,
		Roles:        rc.Roles,
		Status:       session.Status,
		ExpiresAt:    session.ExpiresAt,
		RemainingTTL: time.Until(session.ExpiresAt),
	}, nil
}

// Refresh extends expiry for an active, non-expired session and invalidates that client's cache entries.
func (s *SessionServiceImpl) Refresh(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	ctx, span := s.tracer.Start(ctx, "session.refresh", trace.WithAttributes(attribute.String("session_id", sessionID.String())))
	defer span.End()

	session, err := s.sessions.GetByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if session.Status == domain.SessionStatusRevoked {
		s.refreshCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "rejected")))
		return nil, domain.ErrSessionRevoked
	}

	now := time.Now().UTC()
	if now.After(session.ExpiresAt) {
		s.refreshCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "rejected")))
		return nil, domain.ErrSessionExpired
	}

	newExpiresAt := now.Add(s.ttl)
	if err := s.sessions.RefreshExpiry(ctx, sessionID, newExpiresAt); err != nil {
		return nil, err
	}

	session.ExpiresAt = newExpiresAt
	s.cache.InvalidateByClient(session.ClientID)

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "session.refresh",
		ActorID:    session.ClientID.String(),
		ActorType:  "client",
		TargetID:   sessionID.String(),
		TargetType: "session",
		Result:     "success",
	})

	s.logger.Info("session.refresh.success",
		zap.String("session_id", sessionID.String()),
		zap.String("client_id", session.ClientID.String()),
	)
	s.refreshCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "success")))

	return session, nil
}

// RevokeByClient revokes all sessions for the client and clears their cache entries.
func (s *SessionServiceImpl) RevokeByClient(ctx context.Context, clientID uuid.UUID) (int, error) {
	ctx, span := s.tracer.Start(ctx, "session.revoke", trace.WithAttributes(attribute.String("client_id", clientID.String())))
	defer span.End()

	ids, err := s.sessions.RevokeByClient(ctx, clientID)
	if err != nil {
		return 0, err
	}

	s.cache.InvalidateByClient(clientID)

	for _, id := range ids {
		actorType, actorID, actorName := auditActorFromContext(ctx)
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.revoke",
			ActorID:    actorID,
			ActorType:  actorType,
			ActorName:  actorName,
			TargetID:   id.String(),
			TargetType: "session",
			Result:     "success",
			Metadata: map[string]string{
				"client_id": clientID.String(),
			},
		})
	}

	count := len(ids)
	span.SetAttributes(attribute.Int("revoked_count", count))
	s.logger.Info("session.revoke.success",
		zap.String("client_id", clientID.String()),
		zap.Int("revoked_count", count),
	)
	s.revokeCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("scope", "client"),
		attribute.String("result", "success"),
	))

	return count, nil
}

// Revoke revokes a single session by ID.
func (s *SessionServiceImpl) Revoke(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	ctx, span := s.tracer.Start(ctx, "session.revoke_by_id", trace.WithAttributes(attribute.String("session_id", sessionID.String())))
	defer span.End()

	session, alreadyRevoked, err := s.sessions.RevokeByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			s.revokeCounter.Add(ctx, 1, metric.WithAttributes(
				attribute.String("scope", "session"),
				attribute.String("result", "not_found"),
			))
			s.logger.Info("session.revoke.not_found",
				zap.String("session_id", sessionID.String()),
			)
			return nil, domain.ErrNotFound
		}
		s.revokeCounter.Add(ctx, 1, metric.WithAttributes(
			attribute.String("scope", "session"),
			attribute.String("result", "error"),
		))
		span.RecordError(err)
		span.SetStatus(codes.Error, "session revoke failed")
		return nil, err
	}

	s.cache.InvalidateByClient(session.ClientID)

	actorType, actorID, actorName := auditActorFromContext(ctx)
	metadata := map[string]string{
		"client_id": session.ClientID.String(),
	}
	// Same-session revokes are serialized in RevokeByID via pg_advisory_xact_lock;
	// alreadyRevoked is determined atomically within that transaction.
	if alreadyRevoked {
		metadata["idempotent"] = "true"
	}

	s.audit.Emit(ctx, domain.AuditEvent{
		Action:     "session.revoke",
		ActorID:    actorID,
		ActorType:  actorType,
		ActorName:  actorName,
		TargetID:   sessionID.String(),
		TargetType: "session",
		Result:     "success",
		Metadata:   metadata,
	})

	s.logger.Info("session.revoke.success",
		zap.String("session_id", sessionID.String()),
		zap.String("client_id", session.ClientID.String()),
		zap.Bool("idempotent", alreadyRevoked),
	)
	s.revokeCounter.Add(ctx, 1, metric.WithAttributes(
		attribute.String("scope", "session"),
		attribute.String("result", "success"),
	))

	return session, nil
}

// Get loads a session by ID from persistent storage.
func (s *SessionServiceImpl) Get(ctx context.Context, sessionID uuid.UUID) (*domain.Session, error) {
	return s.sessions.GetByID(ctx, sessionID)
}

// SweepExpired marks expired sessions and emits audit events for each affected session.
func (s *SessionServiceImpl) SweepExpired(ctx context.Context) (int, error) {
	ctx, span := s.tracer.Start(ctx, "session.sweep")
	defer span.End()

	ids, err := s.sessions.SweepExpired(ctx)
	if err != nil {
		return 0, err
	}

	for _, id := range ids {
		s.audit.Emit(ctx, domain.AuditEvent{
			Action:     "session.expire",
			ActorID:    "system",
			ActorType:  "system",
			TargetID:   id.String(),
			TargetType: "session",
			Result:     "success",
		})
	}

	n := len(ids)
	span.SetAttributes(attribute.Int("expired_count", n))
	s.sweepCounter.Add(ctx, int64(n))

	return n, nil
}

// List returns a paginated slice of sessions matching the filter.
func (s *SessionServiceImpl) List(ctx context.Context, filter domain.SessionFilter) (*domain.SessionPage, error) {
	pageSize := filter.Limit
	if pageSize == 0 {
		pageSize = domain.DefaultPageSize
	}

	ctx, span := s.tracer.Start(ctx, "session.list", trace.WithAttributes(
		attribute.Bool("has_client_filter", filter.ClientID != nil),
		attribute.Int("status_filter_count", len(filter.Statuses)),
		attribute.Int("page_size", pageSize),
	))
	defer span.End()

	start := time.Now()
	page, err := s.sessions.List(ctx, filter)
	s.listDuration.Record(ctx, time.Since(start).Seconds())

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "list failed")
		s.listCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "error")))
		s.logger.Error("session.list.failed", zap.Error(err))
		return nil, err
	}

	returned := len(page.Sessions)
	span.SetAttributes(attribute.Int("returned", returned))
	s.listCounter.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "success")))
	s.logger.Debug("session.list.success", zap.Int("returned", returned))

	return page, nil
}

func auditActorFromContext(ctx context.Context) (actorType, actorID, actorName string) {
	identity, _ := operator.FromContext(ctx)
	return identity.Attribution()
}
