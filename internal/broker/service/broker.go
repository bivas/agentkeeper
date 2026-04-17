package service

import (
	"context"
	"errors"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/secret"
)

const maxSecretSize = 1 << 20 // 1 MiB

type brokerService struct {
	validator     domain.SessionValidator
	checker       domain.AuthorizationChecker
	provider      secret.SecretProvider
	emitter       domain.AuditEmitter
	logger        *zap.Logger
	tracer        trace.Tracer
	accessDur     metric.Float64Histogram
	accessCnt     metric.Int64Counter
	sessionHealth domain.HealthChecker
	adminHealth   domain.HealthChecker
	auditHealth   domain.HealthChecker
	healthCnt     metric.Int64Counter
}

// BrokerOption is a functional option for NewBrokerService.
type BrokerOption func(*brokerService)

// WithSessionHealth sets the session-manager health checker.
func WithSessionHealth(h domain.HealthChecker) BrokerOption {
	return func(s *brokerService) { s.sessionHealth = h }
}

// WithAdminHealth sets the client-admin health checker.
func WithAdminHealth(h domain.HealthChecker) BrokerOption {
	return func(s *brokerService) { s.adminHealth = h }
}

// WithAuditHealth sets the audit subsystem health checker.
func WithAuditHealth(h domain.HealthChecker) BrokerOption {
	return func(s *brokerService) { s.auditHealth = h }
}

// NewBrokerService creates a BrokerService that orchestrates the access flow:
// validate → authorize → retrieve → audit.
func NewBrokerService(
	validator domain.SessionValidator,
	checker domain.AuthorizationChecker,
	provider secret.SecretProvider,
	emitter domain.AuditEmitter,
	logger *zap.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
	opts ...BrokerOption,
) domain.BrokerService {
	svc := &brokerService{
		validator: validator,
		checker:   checker,
		provider:  provider,
		emitter:   emitter,
		logger:    logger,
		tracer:    tracer,
	}
	for _, o := range opts {
		o(svc)
	}
	if meter != nil {
		if h, err := meter.Float64Histogram("broker_access_duration_seconds",
			metric.WithDescription("Duration of broker access operations"),
			metric.WithUnit("s"),
		); err != nil {
			logger.Warn("otel.metric.registration_failed", zap.String("metric", "broker_access_duration_seconds"), zap.Error(err))
		} else {
			svc.accessDur = h
		}
		if c, err := meter.Int64Counter("broker_access_total",
			metric.WithDescription("Total broker access attempts"),
		); err != nil {
			logger.Warn("otel.metric.registration_failed", zap.String("metric", "broker_access_total"), zap.Error(err))
		} else {
			svc.accessCnt = c
		}
		if c, err := meter.Int64Counter("broker_health_check_total",
			metric.WithDescription("Total broker health check invocations"),
		); err != nil {
			logger.Warn("otel.metric.registration_failed", zap.String("metric", "broker_health_check_total"), zap.Error(err))
		} else {
			svc.healthCnt = c
		}
	}
	return svc
}

func (s *brokerService) Access(ctx context.Context, req domain.AccessRequest) (*domain.AccessResponse, error) {
	start := time.Now()
	ctx, span := s.tracer.Start(ctx, "broker.access",
		trace.WithAttributes(
			attribute.String("correlation_id", req.CorrelationID),
			attribute.String("secret_path", req.SecretPath),
		),
	)
	defer span.End()
	defer func() {
		if s.accessDur != nil {
			s.accessDur.Record(ctx, time.Since(start).Seconds())
		}
	}()

	if err := req.Validate(); err != nil {
		s.emitEvent(ctx, "secret.access.unauthenticated", req.CorrelationID, "", req.SecretPath, "", "unauthenticated", err.Error())
		s.recordResult(ctx, "unauthenticated")
		span.SetStatus(codes.Error, "validation failed")
		return nil, domain.NewBrokerError(domain.ErrCategoryAuthentication, err)
	}

	var clientID string

	if req.IdentityMode {
		sc, ok := secret.SessionContextFromContext(ctx)
		if !ok || sc.ClientID == "" {
			s.emitEvent(ctx, "secret.access.unauthenticated", req.CorrelationID, "", req.SecretPath, "", "unauthenticated", "identity context missing")
			s.recordResult(ctx, "unauthenticated")
			span.SetStatus(codes.Error, "identity context missing")
			return nil, domain.NewBrokerError(domain.ErrCategoryIdentityInvalid, errors.New("no identity context in request"))
		}
		clientID = sc.ClientID
		span.SetAttributes(attribute.String("auth_method", "caller_identity"))

		logFields := []zap.Field{
			zap.String("correlation_id", req.CorrelationID),
			zap.String("client_id", sc.ClientID),
		}
		if im, ok := domain.IdentityMetadataFromContext(ctx); ok {
			logFields = append(logFields,
				zap.String("key_prefix", im.KeyPrefix),
				zap.String("session_id", im.SessionID),
			)
		}
		s.logger.Info("broker.access.caller_identity", logFields...)
	} else {
		sessionInfo, err := s.validator.Validate(ctx, req.SessionToken)
		if err != nil {
			if errors.Is(err, domain.ErrSessionManagerUnavailable) {
				s.logger.Error("broker.session.unavailable", zap.Error(err), zap.String("correlation_id", req.CorrelationID))
				s.emitEvent(ctx, "secret.access.unauthenticated", req.CorrelationID, "", req.SecretPath, "", "unauthenticated", "session-manager unavailable")
				s.recordResult(ctx, "unauthenticated")
				span.SetStatus(codes.Error, "session-manager unavailable")
				return nil, domain.NewBrokerError(domain.ErrCategoryDependencyUnavail, err)
			}
			s.emitEvent(ctx, "secret.access.unauthenticated", req.CorrelationID, "", req.SecretPath, "", "unauthenticated", err.Error())
			s.recordResult(ctx, "unauthenticated")
			span.SetStatus(codes.Error, "session validation error")
			return nil, domain.NewBrokerError(domain.ErrCategoryAuthentication, err)
		}
		if !sessionInfo.Valid {
			s.logger.Info("broker.access.unauthenticated",
				zap.String("correlation_id", req.CorrelationID),
				zap.String("reason", sessionInfo.Reason),
			)
			s.emitEvent(ctx, "secret.access.unauthenticated", req.CorrelationID, "", req.SecretPath, "", "unauthenticated", sessionInfo.Reason)
			s.recordResult(ctx, "unauthenticated")
			span.SetStatus(codes.Error, "invalid session")
			return nil, domain.NewBrokerError(domain.ErrCategoryAuthentication, errors.New(sessionInfo.Reason))
		}
		clientID = sessionInfo.ClientID
	}

	authzResult, err := s.checker.CheckAuthorization(ctx, clientID, req.SecretPath)
	if err != nil {
		if errors.Is(err, domain.ErrClientAdminUnavailable) {
			s.logger.Error("broker.authz.unavailable", zap.Error(err), zap.String("correlation_id", req.CorrelationID))
			s.emitEvent(ctx, "secret.access.denied", req.CorrelationID, clientID, req.SecretPath, "", "denied", "client-admin unavailable")
			s.recordResult(ctx, "denied")
			span.SetStatus(codes.Error, "client-admin unavailable")
			return nil, domain.NewBrokerError(domain.ErrCategoryDependencyUnavail, err)
		}
		s.emitEvent(ctx, "secret.access.denied", req.CorrelationID, clientID, req.SecretPath, "", "denied", err.Error())
		s.recordResult(ctx, "denied")
		span.SetStatus(codes.Error, "authorization error")
		return nil, domain.NewBrokerError(domain.ErrCategoryAuthorization, err)
	}
	if !authzResult.Allowed {
		s.logger.Info("broker.access.denied",
			zap.String("correlation_id", req.CorrelationID),
			zap.String("client_id", clientID),
			zap.String("path", req.SecretPath),
			zap.String("reason", authzResult.Reason),
		)
		s.emitEvent(ctx, "secret.access.denied", req.CorrelationID, clientID, req.SecretPath, "", "denied", authzResult.Reason)
		s.recordResult(ctx, "denied")
		span.SetStatus(codes.Error, "access denied")
		return nil, domain.NewBrokerError(domain.ErrCategoryAuthorization, errors.New(authzResult.Reason))
	}

	providerName := s.provider.Name()
	sv, err := s.provider.Get(ctx, req.SecretPath)
	if err != nil {
		if errors.Is(err, secret.ErrNotFound) {
			s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "secret not found")
			s.recordResult(ctx, "error")
			span.SetStatus(codes.Error, "secret not found")
			return nil, domain.NewBrokerError(domain.ErrCategoryNotFound, err)
		}
		if errors.Is(err, secret.ErrInvalidName) || errors.Is(err, secret.ErrPathTraversal) {
			s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "invalid secret path")
			s.recordResult(ctx, "error")
			span.SetStatus(codes.Error, "invalid secret path")
			return nil, domain.NewBrokerError(domain.ErrCategoryValidation, err)
		}
		if errors.Is(err, secret.ErrProviderUnavailable) {
			s.logger.Error("broker.access.provider_unavailable",
				zap.String("correlation_id", req.CorrelationID),
				zap.Error(err),
			)
			s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "provider unavailable")
			s.recordResult(ctx, "error")
			span.SetStatus(codes.Error, "provider unavailable")
			return nil, domain.NewBrokerError(domain.ErrCategoryDependencyUnavail, err)
		}
		if errors.Is(err, secret.ErrProviderAccessDenied) {
			s.logger.Error("broker.access.provider_access_denied",
				zap.String("correlation_id", req.CorrelationID),
				zap.Error(err),
			)
			s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "internal error")
			s.recordResult(ctx, "error")
			span.SetStatus(codes.Error, "provider access denied")
			return nil, domain.NewBrokerError(domain.ErrCategoryInternal, err)
		}
		if errors.Is(err, secret.ErrProviderInternal) {
			s.logger.Error("broker.access.provider_internal",
				zap.String("correlation_id", req.CorrelationID),
				zap.Error(err),
			)
			s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "internal error")
			s.recordResult(ctx, "error")
			span.SetStatus(codes.Error, "provider internal error")
			return nil, domain.NewBrokerError(domain.ErrCategoryInternal, err)
		}
		s.logger.Error("broker.access.error",
			zap.String("correlation_id", req.CorrelationID),
			zap.Error(err),
		)
		s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "internal error")
		s.recordResult(ctx, "error")
		span.SetStatus(codes.Error, "provider error")
		return nil, domain.NewBrokerError(domain.ErrCategoryInternal, err)
	}

	if len(sv.Data) > maxSecretSize {
		s.logger.Warn("broker.access.size_exceeded",
			zap.String("correlation_id", req.CorrelationID),
			zap.Int("size_bytes", len(sv.Data)),
		)
		s.emitEvent(ctx, "secret.access.error", req.CorrelationID, clientID, req.SecretPath, providerName, "error", "secret exceeds maximum size")
		s.recordResult(ctx, "size_exceeded")
		span.SetStatus(codes.Error, "size exceeded")
		return nil, domain.NewBrokerError(domain.ErrCategorySizeExceeded, errors.New("secret size exceeds 1 MiB"))
	}

	accessedAt := time.Now().UTC()
	s.emitEvent(ctx, "secret.access", req.CorrelationID, clientID, req.SecretPath, providerName, "success", "")
	s.recordResult(ctx, "success")
	s.logger.Info("broker.access.success",
		zap.String("correlation_id", req.CorrelationID),
		zap.String("client_id", clientID),
		zap.String("path", req.SecretPath),
	)
	span.SetAttributes(attribute.String("result", "success"))

	return &domain.AccessResponse{
		Value:         sv.Data,
		CorrelationID: req.CorrelationID,
		AccessedAt:    accessedAt,
	}, nil
}

const healthCheckTimeout = 2 * time.Second

// ctxAwareHealthProvider is the optional richer surface some secret
// providers implement so broker.Health can flow its bounded context
// into the provider's health probe (H2). Providers that do not
// implement it fall back to the ctx-less secret.SecretProvider.Health().
type ctxAwareHealthProvider interface {
	HealthWithContext(ctx context.Context) secret.HealthStatus
}

// Health concurrently checks all dependencies and returns an aggregate
// report. The aggregate is bounded by healthCheckTimeout (2s) via an
// explicit context deadline; if any dependency is still outstanding when
// the deadline fires, it is marked Unhealthy with reason
// "health aggregation timeout" and the overall report turns Unhealthy.
// This guarantees a slow/stuck dependency cannot delay the /health
// response beyond the configured budget (H2/H3).
func (s *brokerService) Health(ctx context.Context) domain.HealthReport {
	ctx, cancel := context.WithTimeout(ctx, healthCheckTimeout)
	defer cancel()

	if s.healthCnt != nil {
		s.healthCnt.Add(ctx, 1)
	}

	type result struct {
		key    string
		detail domain.HealthDetail
	}
	ch := make(chan result, 4)

	go func() {
		d := domain.HealthDetail{Healthy: true}
		if s.sessionHealth != nil {
			d = s.sessionHealth.HealthCheck(ctx)
		}
		ch <- result{"session", d}
	}()

	go func() {
		d := domain.HealthDetail{Healthy: true}
		if s.adminHealth != nil {
			d = s.adminHealth.HealthCheck(ctx)
		}
		ch <- result{"admin", d}
	}()

	go func() {
		var hs secret.HealthStatus
		if hp, ok := s.provider.(ctxAwareHealthProvider); ok {
			hs = hp.HealthWithContext(ctx)
		} else {
			hs = s.provider.Health()
		}
		ch <- result{"provider", domain.HealthDetail{Healthy: hs.Healthy, Reason: hs.Reason}}
	}()

	go func() {
		d := domain.HealthDetail{Healthy: true}
		if s.auditHealth != nil {
			d = s.auditHealth.HealthCheck(ctx)
		}
		ch <- result{"audit", d}
	}()

	report := domain.HealthReport{Healthy: true}
	received := map[string]bool{
		"session":  false,
		"admin":    false,
		"provider": false,
		"audit":    false,
	}
	timedOut := false
	for i := 0; i < 4; i++ {
		if timedOut {
			break
		}
		select {
		case r := <-ch:
			received[r.key] = true
			if !r.detail.Healthy {
				report.Healthy = false
			}
			switch r.key {
			case "session":
				report.SessionManager = r.detail
			case "admin":
				report.ClientAdmin = r.detail
			case "provider":
				report.Provider = r.detail
			case "audit":
				report.Audit = r.detail
			}
		case <-ctx.Done():
			timedOut = true
		}
	}
	if timedOut {
		report.Healthy = false
		stuck := domain.HealthDetail{Healthy: false, Reason: "health aggregation timeout"}
		if !received["session"] {
			report.SessionManager = stuck
		}
		if !received["admin"] {
			report.ClientAdmin = stuck
		}
		if !received["provider"] {
			report.Provider = stuck
		}
		if !received["audit"] {
			report.Audit = stuck
		}
	}
	return report
}

func (s *brokerService) emitEvent(ctx context.Context, eventType, correlationID, clientID, secretPath, providerType, result, reason string) {
	actorID := clientID
	actorType := "client"
	if actorID == "" {
		actorID = "unknown"
		actorType = "system"
	}

	metadata := make(map[string]string)
	if t := domain.TransportFromContext(ctx); t != "" {
		metadata["transport"] = t
	}
	if im, ok := domain.IdentityMetadataFromContext(ctx); ok {
		metadata["auth_method"] = im.AuthMethod
		metadata["key_prefix"] = im.KeyPrefix
		metadata["key_id"] = im.KeyID
		metadata["session_id"] = im.SessionID
	}

	event := domain.BrokerAuditEvent{
		EventType:     eventType,
		CorrelationID: correlationID,
		ClientID:      actorID,
		ActorType:     actorType,
		SecretPath:    secretPath,
		ProviderType:  providerType,
		Result:        result,
		Reason:        reason,
		Metadata:      metadata,
	}
	s.emitter.Emit(ctx, event)
}

func (s *brokerService) recordResult(ctx context.Context, result string) {
	if s.accessCnt != nil {
		s.accessCnt.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	}
}
