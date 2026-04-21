package openbao

import (
	"context"
	"errors"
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

// 6-bucket FR-041 reason taxonomy for the
// `openbao_token_renewal_errors_total` counter. These strings are a
// stable contract — any free-form string here is plan-drift and will
// fail review. The counter is incremented exclusively from
// `retryReauth`; see `pkg/openbao/otel.go` tokenRenewalErrors field.
const (
	// renewalErrorRenewSelfFailed: client.Auth().Token().RenewSelf(...)
	// returned an error before falling through to re-auth.
	renewalErrorRenewSelfFailed = "renew_self_failed"

	// renewalErrorReauthLoginFailed: fallback authMethod.Login(...)
	// returned an error (network, denied, file not readable, JWT sign
	// failure, etc.).
	renewalErrorReauthLoginFailed = "reauth_login_failed"

	// renewalErrorEmptyClientToken: Login returned a *api.Secret with
	// an empty ClientToken (or a nil Auth envelope that yields no
	// usable token).
	renewalErrorEmptyClientToken = "empty_client_token"

	// renewalErrorLookupSelfFailed: tokenAuth.Login lookup-self
	// validation failed (errLookupSelfEmpty / errLookupSelfTokenMismatch
	// / errLookupSelfMissingAccessor in the error chain).
	renewalErrorLookupSelfFailed = "lookup_self_failed"

	// renewalErrorContextCancelled: parent context cancelled while the
	// retry loop was in flight. Recorded at most ONCE per cancel, not
	// per retry attempt.
	renewalErrorContextCancelled = "context_cancelled"

	// renewalErrorBackoffExhausted: exponential-backoff loop exhausted
	// all configured attempts without a successful renewal/re-auth.
	// Recorded ONCE at the final give-up point.
	renewalErrorBackoffExhausted = "backoff_exhausted"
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

	// maxAttempts caps the retryReauth inner loop so the FR-041
	// `backoff_exhausted` reason is emitted at give-up. Zero (the
	// production default) means unbounded, preserving the pre-closure
	// behaviour where retryReauth only returns on context cancel or
	// re-auth success. Tests set this to a small positive value to
	// exercise the give-up branch deterministically.
	maxAttempts int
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
//
// Each iteration first attempts `client.Auth().Token().RenewSelf(...)`
// as a best-effort renewal; on failure it falls through to
// `authMethod.Login(...)` for a full re-auth. Every distinct failure
// point records one increment on the
// `openbao_token_renewal_errors_total` counter with a `reason`
// attribute drawn from the binding 6-bucket FR-041 taxonomy (plan.md
// §Per-FR Decisions — FR-041). A single retry attempt that fails
// RenewSelf *and* Login emits two increments (one per failure point),
// never a single generic one. Successful paths MUST NOT touch the
// counter — the T245 zero-spam guarantee enforces this.
func (m *TokenLifecycleManager) retryReauth(ctx context.Context) *api.Secret {
	attempt := 0
	backoff, maxBackoff := effectiveReauthBounds(m.initialBackoff, m.maxBackoff)
	for {
		if err := ctx.Err(); err != nil {
			m.recordRenewalError(ctx, renewalErrorContextCancelled)
			return nil
		}
		attempt++
		if m.maxAttempts > 0 && attempt > m.maxAttempts {
			m.recordRenewalError(ctx, renewalErrorBackoffExhausted)
			m.logger.Error("openbao.lifecycle.reauth_backoff_exhausted",
				zap.Int("attempts", attempt-1),
				zap.String("method", m.authMethod.Name()),
			)
			return nil
		}

		if renewed := m.tryRenewSelf(ctx, attempt); renewed != nil {
			return renewed
		}

		if authSecret := m.tryReauthLogin(ctx, attempt, backoff); authSecret != nil {
			return authSecret
		}

		wait := m.nextBackoff(backoff)

		select {
		case <-ctx.Done():
			m.recordRenewalError(ctx, renewalErrorContextCancelled)
			return nil
		case <-time.After(wait):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

// tryRenewSelf issues a single best-effort `RenewSelfWithContext` call
// as the first step of each retryReauth iteration. On success it sets
// the new token on the shared client, clears degraded state, and
// returns the renewed secret so the outer run loop can start a fresh
// LifetimeWatcher. On failure it records a
// `reason="renew_self_failed"` increment on
// `openbao_token_renewal_errors_total` and returns nil so the caller
// falls through to the full re-auth path.
func (m *TokenLifecycleManager) tryRenewSelf(ctx context.Context, attempt int) *api.Secret {
	renewCtx, cancel := context.WithTimeout(ctx, defaultReauthTimeout)
	defer cancel()
	renewed, err := m.client.Auth().Token().RenewSelfWithContext(renewCtx, 0)
	if err == nil && renewed != nil && renewed.Auth != nil && renewed.Auth.ClientToken != "" {
		m.client.SetToken(renewed.Auth.ClientToken)
		m.otel.renewalTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("success")))
		m.logger.Info("openbao.lifecycle.renew_self_success",
			zap.Int("attempt", attempt),
			zap.Int("ttl", renewed.Auth.LeaseDuration),
		)
		if m.degraded.CompareAndSwap(true, false) {
			m.otel.degradedTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("recovered")))
			m.logger.Info("openbao.lifecycle.recovered")
		}
		return renewed
	}

	m.recordRenewalError(ctx, renewalErrorRenewSelfFailed)
	m.logger.Warn("openbao.lifecycle.renew_self_failed",
		zap.Int("attempt", attempt),
		zap.Error(err),
	)
	return nil
}

// tryReauthLogin performs the full re-authentication step via the
// configured AuthMethod and classifies any failure onto the FR-041
// 6-bucket taxonomy. On success it sets the new token and returns the
// auth secret. On failure it records exactly one counter increment
// with one of `reauth_login_failed`, `empty_client_token`, or
// `lookup_self_failed` per the error shape, logs the failure, and
// returns nil so retryReauth continues into backoff.
func (m *TokenLifecycleManager) tryReauthLogin(ctx context.Context, attempt int, backoff time.Duration) *api.Secret {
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

	// Classify the failure onto exactly one FR-041 bucket. The counter
	// emission site is load-bearing: every branch below records
	// exactly one increment with a canonical bucket name, so the
	// plan-drift guard (no free-form reason strings) is enforced at
	// the type system via the renewalError* constants.
	// L7 flatten: the original shape was an outer `if err == nil { switch { ... } }`
	// wrapping a nested empty-token classification. A top-level switch with
	// composite cases collapses both layers into one flat dispatch — same
	// behaviour, no nesting, no duplicate `reason = renewalErrorEmptyClientToken`
	// assignment. `if / else if / else` was considered but gocritic rewrites
	// those back into a switch, so the switch form is canonical here.
	reason := renewalErrorReauthLoginFailed
	switch {
	case err == nil && (authSecret == nil || authSecret.Auth == nil):
		reason = renewalErrorEmptyClientToken
		err = errEmptyAuthResponse
	case err == nil:
		reason = renewalErrorEmptyClientToken
		err = fmt.Errorf("openbao: reauth: %w: method=%q", errEmptyClientToken, m.authMethod.Name())
	case errors.Is(err, errLookupSelfEmpty),
		errors.Is(err, errLookupSelfTokenMismatch),
		errors.Is(err, errLookupSelfMissingAccessor),
		errors.Is(err, errLookupSelfMissingTTL):
		reason = renewalErrorLookupSelfFailed
	}
	m.recordRenewalError(ctx, reason)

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
	return nil
}

// recordRenewalError emits one datapoint on the
// `openbao_token_renewal_errors_total` counter with the supplied
// reason. Centralised so every increment site shares the same
// attribute shape and we can grep the single call site to audit the
// taxonomy. Call this only from retryReauth (and its helpers) — per
// plan §FR-041 Increment sites, Login, Renew, and HealthWithContext
// MUST NOT invoke it.
func (m *TokenLifecycleManager) recordRenewalError(ctx context.Context, reason string) {
	m.otel.tokenRenewalErrors.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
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
