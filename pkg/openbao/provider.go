package openbao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"

	api "github.com/openbao/openbao/api/v2"

	"github.com/bivas/agentkeeper/pkg/secret"
)

const (
	headerClientID      = "X-Agentkeeper-Client-ID"
	headerSessionID     = "X-Agentkeeper-Session-ID"
	headerCorrelationID = "X-Agentkeeper-Correlation-ID"
)

// Provider implements secret.SecretProvider backed by an OpenBao KV engine.
type Provider struct {
	client       *api.Client
	authMethod   AuthMethod
	lifecycle    *TokenLifecycleManager
	kvVersion    int
	mountPath    string
	pathPrefix   string
	logger       *zap.Logger
	otel         *otelInstrumentation
	providerName string
}

// NewProvider creates an Provider from the given configuration.
// It validates the config, creates the API client, authenticates, and
// returns a ready-to-use provider.
func NewProvider(cfg Config, opts ...Option) (*Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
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

	otelInstr := newOTelInstrumentation(o.meterProvider, o.tracerProvider)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	otelInstr.authTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("method", authMethod.Name()),
	))

	authSecret, err := authMethod.Login(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("openbao: initial login: %w", err)
	}
	client.SetToken(authSecret.Auth.ClientToken)

	lifecycle, err := NewTokenLifecycleManager(client, authMethod, authSecret, o.logger, otelInstr)
	if err != nil {
		return nil, fmt.Errorf("openbao: starting token lifecycle: %w", err)
	}

	o.logger.Info("openbao.provider.init",
		zap.String("address", cfg.Address),
		zap.Int("kv_version", cfg.KVVersion),
		zap.String("mount", cfg.KVMount),
		zap.String("auth_method", authMethod.Name()),
	)

	return &Provider{
		client:       client,
		authMethod:   authMethod,
		lifecycle:    lifecycle,
		kvVersion:    cfg.KVVersion,
		mountPath:    cfg.KVMount,
		pathPrefix:   cfg.PathPrefix,
		logger:       o.logger,
		otel:         otelInstr,
		providerName: "openbao",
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
		attribute.String("provider", p.providerName),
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
		return secret.SecretValue{}, fmt.Errorf("%w: marshaling secret data: %v", secret.ErrProviderInternal, err)
	}

	p.logger.Debug("openbao.get.success",
		zap.String("name", name),
		zap.Int("size", len(data)),
	)

	return secret.SecretValue{
		Data:     data,
		Metadata: map[string]string{"provider": p.providerName},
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

	hdrs := make(http.Header)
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
func (p *Provider) mapError(err error) error {
	if errors.Is(err, api.ErrSecretNotFound) {
		return fmt.Errorf("%w: %v", secret.ErrNotFound, err)
	}

	var respErr *api.ResponseError
	if errors.As(err, &respErr) {
		switch {
		case respErr.StatusCode == 403:
			return fmt.Errorf("%w: %v", secret.ErrProviderAccessDenied, err)
		case respErr.StatusCode == 404:
			return fmt.Errorf("%w: %v", secret.ErrNotFound, err)
		case respErr.StatusCode == 503:
			return fmt.Errorf("%w: %v", secret.ErrProviderUnavailable, err)
		case respErr.StatusCode >= 500:
			return fmt.Errorf("%w: %v", secret.ErrProviderInternal, err)
		}
	}

	var netErr *net.OpError
	if errors.As(err, &netErr) {
		return fmt.Errorf("%w: %v", secret.ErrProviderUnavailable, err)
	}

	return fmt.Errorf("%w: %v", secret.ErrProviderInternal, err)
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return p.providerName
}

// Health reports the provider's operational status by combining the OpenBao
// server's sys/health response with an auth/token/lookup-self check.
func (p *Provider) Health() secret.HealthStatus {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := p.client.Sys().HealthWithContext(ctx)
	if err != nil {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.server_check_failed", zap.Error(err))

		var respErr *api.ResponseError
		if errors.As(err, &respErr) && respErr.StatusCode == 503 {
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

// Close stops the token lifecycle manager and releases resources.
func (p *Provider) Close() error {
	if p.lifecycle != nil {
		return p.lifecycle.Close()
	}
	return nil
}
