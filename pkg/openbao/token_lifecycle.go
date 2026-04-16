package openbao

import (
	"context"
	"sync/atomic"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

const reauthRetryInterval = 2 * time.Second

// TokenLifecycleManager monitors the auth token's TTL, triggers automatic
// renewal via the SDK's LifetimeWatcher, and manages degraded-state
// transitions with re-authentication when renewal fails.
type TokenLifecycleManager struct {
	client     *api.Client
	authMethod AuthMethod
	degraded   atomic.Bool
	logger     *zap.Logger
	otel       *otelInstrumentation
	cancel     context.CancelFunc
	done       chan struct{}
}

// NewTokenLifecycleManager creates a lifecycle manager and starts a
// background goroutine if the auth token is renewable. For non-renewable
// tokens (e.g., dev root tokens), no goroutine is started.
func NewTokenLifecycleManager(
	client *api.Client,
	authMethod AuthMethod,
	authSecret *api.Secret,
	logger *zap.Logger,
	otel *otelInstrumentation,
) (*TokenLifecycleManager, error) {
	ctx, cancel := context.WithCancel(context.Background())

	m := &TokenLifecycleManager{
		client:     client,
		authMethod: authMethod,
		logger:     logger,
		otel:       otel,
		cancel:     cancel,
		done:       make(chan struct{}),
	}

	if authSecret.Auth != nil && authSecret.Auth.Renewable && authSecret.Auth.LeaseDuration > 0 {
		go m.run(ctx, authSecret)
	} else {
		logger.Info("openbao.lifecycle.token_not_renewable")
		close(m.done)
	}

	return m, nil
}

// IsDegraded returns true when the token has expired and re-authentication
// has not yet succeeded.
func (m *TokenLifecycleManager) IsDegraded() bool {
	return m.degraded.Load()
}

// Close stops the lifecycle goroutine and waits for it to exit.
func (m *TokenLifecycleManager) Close() error {
	m.cancel()
	<-m.done
	return nil
}

func (m *TokenLifecycleManager) run(ctx context.Context, initialSecret *api.Secret) {
	defer close(m.done)

	currentSecret := initialSecret
	for {
		if ctx.Err() != nil {
			return
		}

		watcher, err := m.client.NewLifetimeWatcher(&api.LifetimeWatcherInput{
			Secret: currentSecret,
		})
		if err != nil {
			m.logger.Error("openbao.lifecycle.watcher_failed", zap.Error(err))
			newSecret := m.retryReauth(ctx)
			if newSecret == nil {
				return
			}
			currentSecret = newSecret
			continue
		}

		go watcher.Start()
		contextCancelled := m.watchLoop(ctx, watcher)
		watcher.Stop()

		if contextCancelled {
			return
		}

		newSecret := m.retryReauth(ctx)
		if newSecret == nil {
			return
		}
		currentSecret = newSecret
	}
}

// watchLoop listens on the watcher's channels until either the context is
// cancelled (returns true) or the watcher signals done (returns false).
func (m *TokenLifecycleManager) watchLoop(ctx context.Context, watcher *api.LifetimeWatcher) (contextCancelled bool) {
	for {
		select {
		case <-ctx.Done():
			return true

		case err := <-watcher.DoneCh():
			m.otel.renewalTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("expired")))
			m.logger.Warn("openbao.lifecycle.watcher_done", zap.Error(err))
			return false

		case renewal := <-watcher.RenewCh():
			m.otel.renewalTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("success")))
			if renewal.Secret != nil && renewal.Secret.Auth != nil {
				m.logger.Debug("openbao.lifecycle.renewed",
					zap.Int("ttl", renewal.Secret.Auth.LeaseDuration))
			}
		}
	}
}

// retryReauth attempts re-authentication in a loop with backoff until it
// succeeds or the context is cancelled (returns nil).
func (m *TokenLifecycleManager) retryReauth(ctx context.Context) *api.Secret {
	for {
		authCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		authSecret, err := m.authMethod.Login(authCtx, m.client)
		cancel()

		if err == nil && authSecret != nil && authSecret.Auth != nil {
			m.client.SetToken(authSecret.Auth.ClientToken)
			m.otel.authTotal.Add(ctx, 1, metric.WithAttributes(
				attribute.String("method", m.authMethod.Name()),
				attribute.String("reason", "reauth"),
			))
			m.logger.Info("openbao.lifecycle.reauth_success",
				zap.String("method", m.authMethod.Name()))

			if m.degraded.CompareAndSwap(true, false) {
				m.otel.degradedTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("recovered")))
				m.logger.Info("openbao.lifecycle.recovered")
			}
			return authSecret
		}

		m.logger.Error("openbao.lifecycle.reauth_failed", zap.Error(err))
		if !m.degraded.Load() {
			m.degraded.Store(true)
			m.otel.degradedTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("degraded")))
			m.logger.Error("openbao.lifecycle.degraded")
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(reauthRetryInterval):
		}
	}
}
