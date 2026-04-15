package identity

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/domain"
)

// sessionRotator manages ephemeral session rotation at a configurable threshold
// of the session TTL. It creates new sessions via the session client and
// atomically swaps the current session under a write lock.
type sessionRotator struct {
	client           SessionClient
	clientID         string
	credentialSecret string
	cfg              Config
	logger           *zap.Logger
	tracer           trace.Tracer

	mu       sync.RWMutex
	session  *SessionResult
	degraded bool

	cancel context.CancelFunc
	wg     sync.WaitGroup

	rotationTotal metric.Int64Counter
}

func newSessionRotator(
	client SessionClient,
	clientID string,
	credentialSecret string,
	initialSession *SessionResult,
	cfg Config,
	logger *zap.Logger,
	tracer trace.Tracer,
	meter metric.Meter,
) *sessionRotator {
	r := &sessionRotator{
		client:           client,
		clientID:         clientID,
		credentialSecret: credentialSecret,
		cfg:              cfg,
		logger:           logger,
		tracer:           tracer,
		session:          initialSession,
	}

	if meter != nil {
		var metricErr error
		r.rotationTotal, metricErr = meter.Int64Counter("identity_session_rotation_total",
			metric.WithDescription("Total session rotation attempts"),
		)
		if metricErr != nil {
			logger.Warn("identity.metric.registration_failed",
				zap.String("metric", "identity_session_rotation_total"),
				zap.Error(metricErr),
			)
		}
	}

	return r
}

func (r *sessionRotator) start(ctx context.Context) {
	bgCtx, cancel := context.WithCancel(ctx)
	r.cancel = cancel

	interval := time.Duration(float64(r.cfg.SessionTTL) * r.cfg.RotationThreshold)
	if interval <= 0 {
		interval = r.cfg.SessionTTL
	}

	r.wg.Add(1)
	go r.rotationLoop(bgCtx, interval)
}

func (r *sessionRotator) stop() {
	if r.cancel != nil {
		r.cancel()
	}
	r.wg.Wait()
}

func (r *sessionRotator) currentSession() (*SessionResult, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.degraded {
		return nil, domain.NewBrokerError(
			domain.ErrCategoryIdentityInvalid,
			errSessionExpired,
		)
	}

	return r.session, nil
}

func (r *sessionRotator) rotationLoop(ctx context.Context, interval time.Duration) {
	defer r.wg.Done()
	defer func() {
		if rec := recover(); rec != nil {
			r.logger.Error("identity.rotation.panic",
				zap.Any("recovered", rec),
				zap.String("client_id", r.clientID),
			)
			r.mu.Lock()
			r.degraded = true
			r.mu.Unlock()
		}
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.rotate(ctx)
		}
	}
}

func (r *sessionRotator) rotate(ctx context.Context) {
	ctx, span := r.tracer.Start(ctx, "identity.session.rotate",
		trace.WithAttributes(attribute.String("client.id", r.clientID)),
	)
	defer span.End()

	newSess, err := r.client.CreateSession(ctx, r.clientID, r.credentialSecret)

	if r.rotationTotal != nil {
		result := "success"
		if err != nil {
			result = "failed"
		}
		r.rotationTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if err != nil {
		r.logger.Warn("identity.session.rotation_failed",
			zap.String("client_id", r.clientID),
			zap.String("session_id", r.session.SessionID),
			zap.Error(err),
		)

		if time.Now().After(r.session.ExpiresAt) {
			if !r.degraded {
				r.degraded = true
				r.logger.Error("identity.session.expired",
					zap.String("client_id", r.clientID),
					zap.String("session_id", r.session.SessionID),
				)
			}
		}
		return
	}

	oldID := r.session.SessionID
	r.session = newSess

	if r.degraded {
		r.degraded = false
		r.logger.Info("identity.session.recovered",
			zap.String("client_id", r.clientID),
			zap.String("new_session_id", newSess.SessionID),
		)
	}

	r.logger.Info("identity.session.rotated",
		zap.String("client_id", r.clientID),
		zap.String("old_session_id", oldID),
		zap.String("new_session_id", newSess.SessionID),
	)
}

var errSessionExpired = errors.New("ephemeral session expired without successful rotation")
