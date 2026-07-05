package identity

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
	"github.com/bivas/agentkeeper/pkg/secret"
)

// CallerIdentitySource implements domain.IdentitySource by resolving an API key
// at startup, caching the caller identity, and managing ephemeral session
// rotation with periodic key re-validation.
type CallerIdentitySource struct {
	rawKey           string
	client           SessionClient
	credentialSecret string
	cfg              Config
	logger           *zap.Logger
	tracer           trace.Tracer
	audit            domain.AuditEmitter

	identity domain.CallerIdentity
	rotator  *sessionRotator

	mu       sync.RWMutex
	degraded bool

	cancel context.CancelFunc
	wg     sync.WaitGroup

	revalidationTotal metric.Int64Counter
	degradedGauge     metric.Int64UpDownCounter
}

// NewCallerIdentitySource resolves the given API key, creates an initial
// ephemeral session, and starts background goroutines for key re-validation
// and session rotation.
func NewCallerIdentitySource(
	rawKey string,
	client SessionClient,
	credentialSecret string,
	cfg Config,
	logger *zap.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
	audit domain.AuditEmitter,
) (*CallerIdentitySource, error) {
	if cfg.RevalidationInterval <= 0 {
		return nil, fmt.Errorf("identity: RevalidationInterval must be positive, got %s", cfg.RevalidationInterval)
	}
	if cfg.RotationThreshold <= 0 || cfg.RotationThreshold > 1 {
		return nil, fmt.Errorf("identity: RotationThreshold must be in (0, 1], got %f", cfg.RotationThreshold)
	}

	ctx := context.Background()

	resolved, err := client.ResolveKey(ctx, rawKey)
	if err != nil {
		logger.Error("identity.startup.failed",
			zap.String("key_prefix", redactKey(rawKey)),
			zap.Error(err),
		)
		if audit != nil {
			audit.Emit(ctx, domain.BrokerAuditEvent{
				EventType: "mcp.identity.failed",
				ActorType: "system",
				Result:    "failed",
				Reason:    err.Error(),
				Metadata: map[string]string{
					"key_prefix": redactKey(rawKey),
				},
			})
		}
		return nil, err
	}

	sess, err := client.CreateSession(ctx, resolved.ClientID, credentialSecret, cfg.SessionTTL, "")
	if err != nil {
		logger.Error("identity.session.create.failed",
			zap.String("client_id", resolved.ClientID),
			zap.Error(err),
		)
		return nil, err
	}

	logger.Info("identity.session.created",
		zap.String("client_id", resolved.ClientID),
		zap.String("session_id", sess.SessionID),
	)

	now := time.Now()
	src := &CallerIdentitySource{
		rawKey:           rawKey,
		client:           client,
		credentialSecret: credentialSecret,
		cfg:              cfg,
		logger:           logger,
		tracer:           tracer,
		audit:            audit,
		identity: domain.CallerIdentity{
			ClientID:   resolved.ClientID,
			KeyID:      resolved.KeyID,
			KeyPrefix:  resolved.KeyPrefix,
			ResolvedAt: now,
		},
	}

	src.rotator = newSessionRotator(
		client, resolved.ClientID, credentialSecret, sess,
		cfg, logger, tracer, meter,
	)

	if meter != nil {
		var metricErr error
		src.revalidationTotal, metricErr = meter.Int64Counter("identity_revalidation_total",
			metric.WithDescription("Total identity re-validation attempts"),
		)
		if metricErr != nil {
			logger.Warn("identity.metric.registration_failed",
				zap.String("metric", "identity_revalidation_total"),
				zap.Error(metricErr),
			)
		}
		src.degradedGauge, metricErr = meter.Int64UpDownCounter("identity_degraded_state",
			metric.WithDescription("1 when identity is degraded, 0 when healthy"),
		)
		if metricErr != nil {
			logger.Warn("identity.metric.registration_failed",
				zap.String("metric", "identity_degraded_state"),
				zap.Error(metricErr),
			)
		}
	}

	bgCtx, cancel := context.WithCancel(context.Background())
	src.cancel = cancel

	src.wg.Add(1)
	go src.revalidationLoop(bgCtx)

	src.rotator.start(bgCtx)

	logger.Info("identity.startup.resolved",
		zap.String("key_prefix", resolved.KeyPrefix),
		zap.String("client_id", resolved.ClientID),
		zap.String("key_id", resolved.KeyID),
		zap.String("session_id", sess.SessionID),
	)

	if audit != nil {
		audit.Emit(ctx, domain.BrokerAuditEvent{
			EventType: "mcp.identity.resolved",
			ClientID:  resolved.ClientID,
			ActorType: "system",
			Result:    "success",
			Metadata: map[string]string{
				"key_prefix": resolved.KeyPrefix,
				"client_id":  resolved.ClientID,
				"key_id":     resolved.KeyID,
			},
		})
	}

	return src, nil
}

// CurrentSession returns the current ephemeral session context.
// Returns an identity_invalid error if the identity source is in degraded state
// (key revalidation failed) or the session rotator is degraded (session expired).
func (s *CallerIdentitySource) CurrentSession() (secret.SessionContext, error) {
	s.mu.RLock()
	keyDegraded := s.degraded
	s.mu.RUnlock()

	if keyDegraded {
		return secret.SessionContext{}, domain.NewBrokerError(
			domain.ErrCategoryIdentityInvalid,
			errDegraded,
		)
	}

	sess, err := s.rotator.currentSession()
	if err != nil {
		return secret.SessionContext{}, err
	}

	return secret.SessionContext{
		ClientID:      s.identity.ClientID,
		SessionID:     sess.SessionID,
		CorrelationID: uuid.NewString(),
	}, nil
}

// CallerIdentity returns the cached, immutable caller identity established at startup.
func (s *CallerIdentitySource) CallerIdentity() domain.CallerIdentity {
	return s.identity
}

// Close cancels background goroutines and waits for them to exit.
func (s *CallerIdentitySource) Close() error {
	s.cancel()
	s.rotator.stop()
	s.wg.Wait()
	return nil
}

func (s *CallerIdentitySource) revalidationLoop(ctx context.Context) {
	defer s.wg.Done()
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("identity.revalidation.panic",
				zap.Any("recovered", r),
				zap.String("key_prefix", s.identity.KeyPrefix),
			)
			s.mu.Lock()
			s.degraded = true
			s.mu.Unlock()
		}
	}()
	ticker := time.NewTicker(s.cfg.RevalidationInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.revalidate(ctx)
		}
	}
}

func (s *CallerIdentitySource) revalidate(ctx context.Context) {
	ctx, span := s.tracer.Start(ctx, "identity.revalidate",
		trace.WithAttributes(attribute.String("key.prefix", s.identity.KeyPrefix)),
	)
	defer span.End()

	_, err := s.client.ResolveKey(ctx, s.rawKey)

	if s.revalidationTotal != nil {
		result := "success"
		if err != nil {
			result = "failed"
		}
		s.revalidationTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		if !s.degraded {
			s.degraded = true
			if s.degradedGauge != nil {
				s.degradedGauge.Add(ctx, 1)
			}
			s.logger.Warn("identity.revalidation.failed",
				zap.String("key_prefix", s.identity.KeyPrefix),
				zap.Error(err),
			)
			if s.audit != nil {
				evt := domain.BrokerAuditEvent{
					ClientID:  s.identity.ClientID,
					ActorType: "system",
					Reason:    err.Error(),
					Metadata: map[string]string{
						"key_prefix": s.identity.KeyPrefix,
						"client_id":  s.identity.ClientID,
						"key_id":     s.identity.KeyID,
					},
				}
				if errors.Is(err, domain.ErrKeyRejected) {
					evt.EventType = "mcp.identity.revoked"
					evt.Result = "revoked"
				} else {
					evt.EventType = "mcp.identity.revalidation_failed"
					evt.Result = "transient_error"
				}
				s.audit.Emit(ctx, evt)
			}
		}
		return
	}

	if s.degraded {
		s.degraded = false
		if s.degradedGauge != nil {
			s.degradedGauge.Add(ctx, -1)
		}
		s.logger.Info("identity.revalidation.recovered",
			zap.String("key_prefix", s.identity.KeyPrefix),
		)
	} else {
		s.logger.Debug("identity.revalidation.success",
			zap.String("key_prefix", s.identity.KeyPrefix),
		)
	}
}

// redactKey returns only the prefix portion for logging, never the full key.
func redactKey(rawKey string) string {
	if len(rawKey) > 12 {
		return rawKey[4:12] + "****"
	}
	return "****"
}

var errDegraded = errors.New("caller identity is in degraded state")
