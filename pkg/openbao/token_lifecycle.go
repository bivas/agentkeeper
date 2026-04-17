package openbao

import (
	"context"
	"fmt"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	api "github.com/openbao/openbao/api/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

const (
	// defaultReauthTimeout caps each re-auth attempt to a bounded budget so
	// a stuck auth server cannot block the lifecycle loop indefinitely.
	defaultReauthTimeout = 10 * time.Second

	// reauthInitialBackoff is the starting delay between failed re-auth
	// attempts. It doubles up to reauthMaxBackoff with full jitter so that
	// multiple brokers recovering simultaneously do not thundering-herd the
	// auth mount.
	reauthInitialBackoff = 2 * time.Second
	reauthMaxBackoff     = 60 * time.Second
)

// lifetimeWatcher is the minimal surface TokenLifecycleManager needs from a
// watcher. It mirrors *api.LifetimeWatcher so the production path uses the
// SDK directly while unit tests can inject a fake that drives RenewCh/DoneCh
// deterministically (T089).
type lifetimeWatcher interface {
	Start()
	Stop()
	RenewCh() <-chan *api.RenewOutput
	DoneCh() <-chan error
}

// sdkLifetimeWatcher adapts *api.LifetimeWatcher to our internal interface.
type sdkLifetimeWatcher struct{ w *api.LifetimeWatcher }

func (s sdkLifetimeWatcher) Start()                           { s.w.Start() }
func (s sdkLifetimeWatcher) Stop()                            { s.w.Stop() }
func (s sdkLifetimeWatcher) RenewCh() <-chan *api.RenewOutput { return s.w.RenewCh() }
func (s sdkLifetimeWatcher) DoneCh() <-chan error             { return s.w.DoneCh() }

// TokenLifecycleManager monitors the auth token's TTL, triggers automatic
// renewal via the SDK's LifetimeWatcher, and manages degraded-state
// transitions with re-authentication when renewal fails.
type TokenLifecycleManager struct {
	client     *api.Client
	authMethod AuthMethod
	degraded   atomic.Bool
	logger     *zap.Logger
	otel       *otelInstrumentation
	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	// watchers tracks every goroutine we start for watcher.Start so that
	// Close() can observe their exit before returning. Without this the
	// goroutine lives on past Close(), leaking into the next test or
	// process shutdown path.
	watchers sync.WaitGroup

	// newWatcher is the factory used to create per-iteration LifetimeWatchers.
	// The production default wraps api.Client.NewLifetimeWatcher; tests swap
	// it for a fake that surfaces RenewCh / DoneCh deterministically (T089).
	newWatcher func(*api.Secret) (lifetimeWatcher, error)

	// initialBackoff overrides reauthInitialBackoff for deterministic tests;
	// when zero the package default is used. maxBackoff analogously.
	initialBackoff time.Duration
	maxBackoff     time.Duration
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
) *TokenLifecycleManager {
	m := newLifecycleManager(client, authMethod, logger, otel)
	m.start(authSecret)
	return m
}

// newLifecycleManager constructs a manager with production seams but does
// not start the goroutine. Tests call this directly to override seams
// (newWatcher, initialBackoff, maxBackoff) before calling start().
func newLifecycleManager(
	client *api.Client,
	authMethod AuthMethod,
	logger *zap.Logger,
	otel *otelInstrumentation,
) *TokenLifecycleManager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &TokenLifecycleManager{
		client:     client,
		authMethod: authMethod,
		logger:     logger,
		otel:       otel,
		cancel:     cancel,
		done:       make(chan struct{}),
	}
	m.ctx = ctx
	m.newWatcher = func(secret *api.Secret) (lifetimeWatcher, error) {
		w, err := client.NewLifetimeWatcher(&api.LifetimeWatcherInput{Secret: secret})
		if err != nil {
			return nil, err
		}
		return sdkLifetimeWatcher{w: w}, nil
	}
	return m
}

// start launches the background lifecycle loop. For non-renewable tokens
// the done channel is closed immediately so Close() is a no-op.
func (m *TokenLifecycleManager) start(authSecret *api.Secret) {
	if authSecret.Auth != nil && authSecret.Auth.Renewable && authSecret.Auth.LeaseDuration > 0 {
		go m.run(m.ctx, authSecret)
	} else {
		m.logger.Info("openbao.lifecycle.token_not_renewable")
		close(m.done)
	}
}

// IsDegraded returns true when the token has expired and re-authentication
// has not yet succeeded.
func (m *TokenLifecycleManager) IsDegraded() bool {
	return m.degraded.Load()
}

// Close stops the lifecycle goroutine and waits for it to exit.
// It also waits for every watcher.Start goroutine we spawned so that no
// background work outlives the provider shutdown path.
func (m *TokenLifecycleManager) Close() error {
	m.cancel()
	<-m.done
	m.watchers.Wait()
	return nil
}

func (m *TokenLifecycleManager) run(ctx context.Context, initialSecret *api.Secret) {
	defer close(m.done)

	currentSecret := initialSecret
	for {
		if ctx.Err() != nil {
			return
		}

		watcher, err := m.newWatcher(currentSecret)
		if err != nil {
			m.logger.Error("openbao.lifecycle.watcher_failed", zap.Error(err))
			newSecret := m.retryReauth(ctx)
			if newSecret == nil {
				return
			}
			currentSecret = newSecret
			continue
		}

		m.watchers.Add(1)
		go func() {
			defer m.watchers.Done()
			watcher.Start()
		}()

		contextCancelled := m.watchLoop(ctx, watcher)
		watcher.Stop()
		m.watchers.Wait()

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
func (m *TokenLifecycleManager) watchLoop(ctx context.Context, watcher lifetimeWatcher) (contextCancelled bool) {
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

// retryReauth attempts re-authentication in a loop with exponential
// backoff + full jitter (2s → 4s → 8s → ... capped at 60s) until it
// succeeds or the context is cancelled (returns nil).
func (m *TokenLifecycleManager) retryReauth(ctx context.Context) *api.Secret {
	attempt := 0
	backoff, maxBackoff := effectiveReauthBounds(m.initialBackoff, m.maxBackoff)
	for {
		attempt++
		authCtx, cancel := context.WithTimeout(ctx, defaultReauthTimeout)
		authSecret, err := m.authMethod.Login(authCtx, m.client)
		cancel()

		if err == nil && authSecret != nil && authSecret.Auth != nil && authSecret.Auth.ClientToken != "" {
			m.client.SetToken(authSecret.Auth.ClientToken)
			m.otel.authTotal.Add(ctx, 1, metric.WithAttributes(
				attribute.String("method", m.authMethod.Name()),
				attribute.String("reason", "reauth"),
			))
			m.logger.Info("openbao.lifecycle.reauth_success",
				zap.String("method", m.authMethod.Name()),
				zap.Int("attempt", attempt),
			)

			if m.degraded.CompareAndSwap(true, false) {
				m.otel.degradedTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("recovered")))
				m.logger.Info("openbao.lifecycle.recovered")
			}
			return authSecret
		}

		// Capture the reason we will retry so operators can distinguish a
		// transport error from a structurally-empty auth response vs. an
		// empty ClientToken (R1-new / Phase 15 / plan.md Theme 43 point 4).
		// An empty ClientToken is NOT transient — the upstream auth method
		// answered but refused to issue a usable token — but the lifecycle
		// manager still routes it through the same backoff ladder so the
		// degraded-state + audit surface stays uniform; operators see the
		// typed sentinel in the log and reason="empty_client_token" on
		// metrics.
		reason := "login_error"
		if err == nil {
			switch {
			case authSecret == nil || authSecret.Auth == nil:
				reason = "empty_auth_response"
				err = errEmptyAuthResponse
			default:
				reason = "empty_client_token"
				err = fmt.Errorf("openbao: reauth: %w: method=%q", errEmptyClientToken, m.authMethod.Name())
			}
		}

		m.logger.Error("openbao.lifecycle.reauth_failed",
			zap.Int("attempt", attempt),
			zap.String("reason", reason),
			zap.Duration("next_backoff", backoff),
			zap.String("method", m.authMethod.Name()),
			zap.Error(err),
		)
		if !m.degraded.Load() {
			m.degraded.Store(true)
			m.otel.degradedTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("degraded")))
			m.logger.Error("openbao.lifecycle.degraded")
		}

		wait := m.nextBackoff(backoff)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// nextBackoff returns the caller's backoff value with full jitter applied —
// a duration drawn uniformly from the closed-open window [0, backoff+1).
// math/rand/v2 top-level functions are safe for concurrent use, so no
// per-manager mutex is needed (L2 — R5 Code Reviewer AGE-322).
func (m *TokenLifecycleManager) nextBackoff(backoff time.Duration) time.Duration {
	if backoff <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(backoff) + 1))
}

// effectiveReauthBounds resolves the (initial, max) backoff pair used by
// retryReauth. Zero or negative values fall back to the package defaults
// (reauthInitialBackoff / reauthMaxBackoff). If the resolved maxBackoff
// is smaller than the resolved initial we clamp maxBackoff up to initial
// so the sequence is non-decreasing and honours WithReauthBackoff's
// documented contract (R4-L2); callers must not otherwise depend on the
// clamp, which exists purely to prevent a pathological caller from
// collapsing every retry wait to near-zero.
func effectiveReauthBounds(initial, maxBackoff time.Duration) (time.Duration, time.Duration) {
	if initial <= 0 {
		initial = reauthInitialBackoff
	}
	if maxBackoff <= 0 {
		maxBackoff = reauthMaxBackoff
	}
	if maxBackoff < initial {
		maxBackoff = initial
	}
	return initial, maxBackoff
}

// errEmptyAuthResponse is logged when the auth method returns no error but
// also no usable auth payload — a protocol-level bug we still need to
// surface explicitly rather than as a nil error.
var errEmptyAuthResponse = errEmptyAuth{}

type errEmptyAuth struct{}

func (errEmptyAuth) Error() string {
	return "openbao: auth method returned nil error with no auth secret"
}
