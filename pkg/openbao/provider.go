package openbao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"

	"github.com/bivas/agentkeeper/pkg/secret"
)

const (
	headerClientID      = "X-Agentkeeper-Client-ID"
	headerSessionID     = "X-Agentkeeper-Session-ID"
	headerCorrelationID = "X-Agentkeeper-Correlation-ID"

	// providerName is the canonical identifier surfaced via Name() and
	// provider metadata so every callsite reads from a single constant.
	providerName = "openbao"

	// defaultHealthCheckTimeout is the aggregate budget the broker's
	// /health handler grants this provider when no overriding
	// HealthTimeout is configured. Scoped down from the 5s used in R1 so
	// we fit inside the broker's 2s aggregate health-check budget (H3/M1).
	defaultHealthCheckTimeout = 2 * time.Second
)

// lifecycleHandle exposes the minimal surface Provider needs from a token
// lifecycle manager. Extracted to an interface so unit tests (T058) can
// substitute a fake degraded/healthy lifecycle without touching the real
// OpenBao SDK lifecycle goroutines.
type lifecycleHandle interface {
	IsDegraded() bool
	Close() error
}

// Provider implements secret.SecretProvider backed by an OpenBao KV engine.
type Provider struct {
	client        *api.Client
	authMethod    AuthMethod
	lifecycle     lifecycleHandle
	kvVersion     int
	mountPath     string
	pathPrefix    string
	logger        *zap.Logger
	otel          *otelInstrumentation
	healthTimeout time.Duration
}

// NewProvider creates an Provider from the given configuration.
// It validates the config, creates the API client, authenticates, and
// returns a ready-to-use provider.
func NewProvider(cfg Config, opts ...Option) (*Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("openbao: %w", err)
	}

	o := &providerOptions{
		logger: zap.NewNop(),
	}
	for _, opt := range opts {
		opt(o)
	}

	apiCfg := api.DefaultConfig()
	apiCfg.Address = cfg.Address
	apiCfg.Timeout = cfg.Timeout

	if err := apiCfg.ConfigureTLS(&api.TLSConfig{
		CACert:     cfg.TLS.CACertFile,
		ClientCert: cfg.TLS.ClientCertFile,
		ClientKey:  cfg.TLS.ClientKeyFile,
		Insecure:   cfg.TLS.SkipVerify,
	}); err != nil {
		return nil, fmt.Errorf("openbao: configuring TLS: %w", err)
	}

	client, err := api.NewClient(apiCfg)
	if err != nil {
		return nil, fmt.Errorf("openbao: creating client: %w", err)
	}

	authMethod, err := NewAuthMethod(cfg.Auth)
	if err != nil {
		return nil, fmt.Errorf("openbao: creating auth method: %w", err)
	}

	otelInstr := newOTelInstrumentationWithLogger(o.meterProvider, o.tracerProvider, o.logger)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	otelInstr.authTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("method", authMethod.Name()),
	))

	authSecret, err := authMethod.Login(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("openbao: initial login: %w", err)
	}
	if authSecret == nil || authSecret.Auth == nil {
		return nil, fmt.Errorf("openbao: initial login returned nil auth secret")
	}
	client.SetToken(authSecret.Auth.ClientToken)

	lifecycle := NewTokenLifecycleManager(client, authMethod, authSecret, o.logger, otelInstr)

	o.logger.Info("openbao.provider.init",
		zap.String("address", cfg.Address),
		zap.Int("kv_version", cfg.KVVersion),
		zap.String("mount", cfg.KVMount),
		zap.String("auth_method", authMethod.Name()),
	)

	healthTimeout := cfg.HealthTimeout
	if healthTimeout <= 0 {
		healthTimeout = defaultHealthCheckTimeout
	}

	return &Provider{
		client:        client,
		authMethod:    authMethod,
		lifecycle:     lifecycle,
		kvVersion:     cfg.KVVersion,
		mountPath:     cfg.KVMount,
		pathPrefix:    cfg.PathPrefix,
		logger:        o.logger,
		otel:          otelInstr,
		healthTimeout: healthTimeout,
	}, nil
}

// Get retrieves a secret by logical name from the OpenBao KV engine.
func (p *Provider) Get(ctx context.Context, name string) (secret.SecretValue, error) {
	if p.lifecycle != nil && p.lifecycle.IsDegraded() {
		return secret.SecretValue{}, fmt.Errorf("%w: token lifecycle degraded", secret.ErrProviderUnavailable)
	}

	start := time.Now()
	ctx, span := p.otel.startSpan(ctx, "openbao.get",
		attribute.String("logical_name", name),
		attribute.String("provider", providerName),
	)
	defer span.End()

	sv, err := p.get(ctx, name)

	duration := time.Since(start).Seconds()
	p.otel.getDuration.Record(ctx, duration)

	result := "success"
	if err != nil {
		result = "error"
		if errors.Is(err, secret.ErrNotFound) {
			result = "not_found"
		} else {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
	}
	span.SetAttributes(attribute.String("result", result))
	p.otel.getTotal.Add(ctx, 1, metric.WithAttributes(resultAttr(result)))

	return sv, err
}

func (p *Provider) get(ctx context.Context, name string) (secret.SecretValue, error) {
	resolved, err := ResolvePath(name, p.pathPrefix)
	if err != nil {
		return secret.SecretValue{}, err
	}

	client, err := p.clientForContext(ctx)
	if err != nil {
		return secret.SecretValue{}, fmt.Errorf("openbao: cloning client for session context: %w", err)
	}

	var kvData map[string]interface{}

	switch p.kvVersion {
	case 2:
		kvSecret, err := client.KVv2(p.mountPath).Get(ctx, resolved)
		if err != nil {
			return secret.SecretValue{}, p.mapError(err)
		}
		if kvSecret == nil || kvSecret.Data == nil {
			return secret.SecretValue{}, fmt.Errorf("%w: %s", secret.ErrNotFound, name)
		}
		kvData = kvSecret.Data

	case 1:
		kvSecret, err := client.KVv1(p.mountPath).Get(ctx, resolved)
		if err != nil {
			return secret.SecretValue{}, p.mapError(err)
		}
		if kvSecret == nil || kvSecret.Data == nil {
			return secret.SecretValue{}, fmt.Errorf("%w: %s", secret.ErrNotFound, name)
		}
		kvData = kvSecret.Data

	default:
		return secret.SecretValue{}, fmt.Errorf("openbao: unsupported kv_version %d", p.kvVersion)
	}

	data, err := json.Marshal(kvData)
	if err != nil {
		return secret.SecretValue{}, fmt.Errorf("%w: marshaling secret data: %w", secret.ErrProviderInternal, err)
	}

	p.logger.Debug("openbao.get.success",
		zap.String("name", name),
		zap.Int("size", len(data)),
	)

	return secret.SecretValue{
		Data:     data,
		Metadata: map[string]string{"provider": providerName},
	}, nil
}

// clientForContext returns a client with SessionContext headers set when
// SessionContext is present in ctx. When absent, the base client is returned
// directly (zero allocation path for non-MCP requests).
func (p *Provider) clientForContext(ctx context.Context) (*api.Client, error) {
	sc, ok := secret.SessionContextFromContext(ctx)
	if !ok {
		return p.client, nil
	}

	cloned, err := p.client.Clone()
	if err != nil {
		return nil, err
	}
	cloned.SetToken(p.client.Token())

	hdrs := p.client.Headers().Clone()
	if hdrs == nil {
		hdrs = make(http.Header)
	}
	if sc.ClientID != "" {
		hdrs.Set(headerClientID, sc.ClientID)
	}
	if sc.SessionID != "" {
		hdrs.Set(headerSessionID, sc.SessionID)
	}
	if sc.CorrelationID != "" {
		hdrs.Set(headerCorrelationID, sc.CorrelationID)
	}

	cloned.SetHeaders(hdrs)
	return cloned, nil
}

// mapError translates OpenBao SDK errors to pkg/secret sentinel errors.
//
// Per FR-011 every 5xx / sealed / timeout condition maps to
// ErrProviderUnavailable so the broker returns 503; per FR-013 auth
// failures (4xx) map to ErrProviderAccessDenied, and structurally valid
// but semantically broken 4xx responses map to ErrProviderInternal.
//
// Upstream errors are wrapped with %w so callers can still inspect them
// via errors.Is/errors.As — the HTTP transport layer is responsible for
// scrubbing the underlying text before it reaches clients.
func (p *Provider) mapError(err error) error {
	if errors.Is(err, api.ErrSecretNotFound) {
		return fmt.Errorf("%w: %w", secret.ErrNotFound, err)
	}

	// Treat context deadlines and cancellations as availability problems so
	// the broker emits a retryable 503 rather than a terminal 500.
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %w", secret.ErrProviderUnavailable, err)
	}

	var respErr *api.ResponseError
	if errors.As(err, &respErr) {
		switch {
		case respErr.StatusCode == http.StatusForbidden:
			return fmt.Errorf("%w: %w", secret.ErrProviderAccessDenied, err)
		case respErr.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("%w: %w", secret.ErrProviderAccessDenied, err)
		case respErr.StatusCode == http.StatusNotFound:
			return fmt.Errorf("%w: %w", secret.ErrNotFound, err)
		case respErr.StatusCode >= 500:
			// All server-side 5xx (500, 501, 502, 503, 504, 521 / sealed,
			// etc.) are availability problems per FR-011.
			return fmt.Errorf("%w: %w", secret.ErrProviderUnavailable, err)
		case respErr.StatusCode >= 400:
			return fmt.Errorf("%w: %w", secret.ErrProviderInternal, err)
		}
	}

	var netErr *net.OpError
	if errors.As(err, &netErr) {
		return fmt.Errorf("%w: %w", secret.ErrProviderUnavailable, err)
	}

	// Timeouts bubbling up as net.Error without a wrapping OpError.
	var timeoutErr interface{ Timeout() bool }
	if errors.As(err, &timeoutErr) && timeoutErr.Timeout() {
		return fmt.Errorf("%w: %w", secret.ErrProviderUnavailable, err)
	}

	return fmt.Errorf("%w: %w", secret.ErrProviderInternal, err)
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return providerName
}

// Health reports the provider's operational status by combining the OpenBao
// server's sys/health response with an auth/token/lookup-self check. The
// call is bounded by the configured HealthTimeout (defaults to
// defaultHealthCheckTimeout) so it cannot exceed the broker's aggregate
// health budget (M1/H3).
func (p *Provider) Health() secret.HealthStatus {
	ctx, cancel := context.WithTimeout(context.Background(), p.healthTimeout)
	defer cancel()

	resp, err := p.client.Sys().HealthWithContext(ctx)
	if err != nil {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.server_check_failed", zap.Error(err))

		var respErr *api.ResponseError
		if errors.As(err, &respErr) && respErr.StatusCode == http.StatusServiceUnavailable {
			return secret.HealthStatus{Healthy: false, Reason: "server sealed"}
		}
		return secret.HealthStatus{Healthy: false, Reason: fmt.Sprintf("server unreachable: %v", err)}
	}

	if resp != nil && resp.Sealed {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.server_sealed")
		return secret.HealthStatus{Healthy: false, Reason: "server sealed"}
	}

	_, err = p.client.Auth().Token().LookupSelfWithContext(ctx)
	if err != nil {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.token_lookup_failed", zap.Error(err))
		return secret.HealthStatus{Healthy: false, Reason: "auth token invalid"}
	}

	p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("healthy")))
	return secret.HealthStatus{Healthy: true}
}

// Close stops the token lifecycle manager and releases provider-owned
// resources (auth-method material, background goroutines). Errors from each
// step are aggregated so no single failure masks the others.
func (p *Provider) Close() error {
	var errs []error
	if p.lifecycle != nil {
		if err := p.lifecycle.Close(); err != nil {
			errs = append(errs, fmt.Errorf("lifecycle close: %w", err))
		}
	}
	if closer, ok := p.authMethod.(io.Closer); ok {
		if err := closer.Close(); err != nil {
			errs = append(errs, fmt.Errorf("auth method close: %w", err))
		}
	}
	return errors.Join(errs...)
}
