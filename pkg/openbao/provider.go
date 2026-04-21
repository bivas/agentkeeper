package openbao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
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
	client     *api.Client
	authMethod AuthMethod
	lifecycle  lifecycleHandle
	kvVersion  int
	mountPath  string
	pathPrefix string
	logger     *zap.Logger
	otel       *otelInstrumentation
}

// NewProvider creates an Provider from the given configuration.
// It validates the config, creates the API client, authenticates, and
// returns a ready-to-use provider.
func NewProvider(cfg Config, opts ...Option) (_ *Provider, err error) {
	if err = cfg.Validate(); err != nil {
		return nil, fmt.Errorf("openbao: %w", err)
	}

	o := &providerOptions{
		logger:            zap.NewNop(),
		authMethodFactory: NewAuthMethod,
	}
	for _, opt := range opts {
		opt(o)
	}

	// L5: surface any diagnostic-but-valid TLS config combinations
	// (currently: `skip_verify=true` + `tls.ca.file` set) as one-shot
	// startup INFO logs. Validate() has already gated fatal cases.
	cfg.TLS.LogStartupAdvisories(o.logger)

	apiCfg := api.DefaultConfig()
	apiCfg.Address = cfg.Address
	// FR-090 removes the public `timeout` key; the request-timeout
	// budget is now the unexported defaultRequestTimeout package
	// constant so operators cannot inadvertently mask latency
	// regressions at the transport layer.
	apiCfg.Timeout = defaultRequestTimeout

	if strings.HasPrefix(strings.ToLower(cfg.Address), "http://") &&
		(cfg.TLS.CA.File != "" || cfg.TLS.Client.CertFile != "" || cfg.TLS.Client.KeyFile != "") {
		return nil, fmt.Errorf(
			"openbao: address %q must use \"https://\" scheme when any TLS material is configured",
			cfg.Address,
		)
	}

	if err := apiCfg.ConfigureTLS(&api.TLSConfig{
		CACert:     cfg.TLS.CA.File,
		ClientCert: cfg.TLS.Client.CertFile,
		ClientKey:  cfg.TLS.Client.KeyFile,
		Insecure:   cfg.TLS.SkipVerify,
	}); err != nil {
		return nil, fmt.Errorf("openbao: configuring TLS: %w", err)
	}

	if o.httpClient != nil {
		apiCfg.HttpClient = o.httpClient
	}

	client, err := api.NewClient(apiCfg)
	if err != nil {
		return nil, fmt.Errorf("openbao: creating client: %w", err)
	}

	// FR-090 namespace pass-through: when the operator opts into a
	// multi-tenant OpenBao namespace via the top-level `namespace` key,
	// propagate it to every subsequent API call before auth bootstrap
	// so the initial login lands in the right namespace.
	if cfg.Namespace != "" {
		client.SetNamespace(cfg.Namespace)
	}

	authMethod, err := o.authMethodFactory(cfg.Auth)
	if err != nil {
		return nil, fmt.Errorf("openbao: creating auth method: %w", err)
	}

	// Phase 19k / M5 (FR-019 memory hygiene, AGE-379): if NewProvider
	// fails after authMethod is constructed, close it here so any
	// credential material it holds — specifically the HS256 hmacKey
	// buffer inside *jwtissuer.Issuer (zeroed by jwtAuth.Close ->
	// issuer.Close -> zeroBytes) — is wiped deterministically before
	// we return. On the success path, ownership passes to the
	// returned *Provider and Provider.Close (line ~745) handles the
	// same io.Closer type assertion. Non-JWT auth methods do not
	// implement io.Closer, so this is a no-op for them.
	defer func() {
		if err != nil {
			if closer, ok := authMethod.(io.Closer); ok {
				_ = closer.Close()
			}
		}
	}()

	otelInstr := newOTelInstrumentationWithLogger(o.meterProvider, o.tracerProvider, o.logger)

	ctx, cancel := context.WithTimeout(context.Background(), defaultRequestTimeout)
	defer cancel()

	otelInstr.authTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("method", authMethod.Name()),
		attribute.String("reason", "initial"),
	))

	authSecret, err := authMethod.Login(ctx, client)
	if err != nil {
		return nil, fmt.Errorf("openbao: initial login: %w", err)
	}
	if authSecret == nil || authSecret.Auth == nil {
		return nil, fmt.Errorf("openbao: initial login returned nil auth secret")
	}
	// R1-new / Phase 15 / plan.md Theme 43 point 3: never hand an empty
	// ClientToken to api.Client.SetToken — that would silently downgrade
	// every subsequent request to unauthenticated. Fail the startup path
	// with a typed sentinel so callers (and tests) can assert on it via
	// errors.Is.
	if authSecret.Auth.ClientToken == "" {
		return nil, fmt.Errorf("openbao: initial login: %w: method=%q", errEmptyClientToken, authMethod.Name())
	}
	client.SetToken(authSecret.Auth.ClientToken)

	lifecycle := NewTokenLifecycleManager(client, authMethod, authSecret, o.logger, otelInstr)
	if o.reauthInitialBackoff > 0 {
		lifecycle.initialBackoff = o.reauthInitialBackoff
	}
	if o.reauthMaxBackoff > 0 {
		lifecycle.maxBackoff = o.reauthMaxBackoff
	}

	kvVersion := kvVersionInt(cfg.KV.Version)
	o.logger.Info("openbao.provider.init",
		zap.String("address", cfg.Address),
		zap.String("namespace", cfg.Namespace),
		zap.Int("kv_version", kvVersion),
		zap.String("mount", cfg.KV.Mount),
		zap.String("auth_method", authMethod.Name()),
	)

	return &Provider{
		client:     client,
		authMethod: authMethod,
		lifecycle:  lifecycle,
		kvVersion:  kvVersion,
		mountPath:  cfg.KV.Mount,
		pathPrefix: cfg.KV.PathPrefix,
		logger:     o.logger,
		otel:       otelInstr,
	}, nil
}

// kvVersionInt converts the nested-schema string form ("v1"/"v2") to
// the int form used throughout the KV-facing call-sites. Config.Validate
// guarantees only those two values ever reach here; any other input
// signals a programming error and falls back to v2 so misuse fails
// closed with a missing-mount response rather than a panic.
func kvVersionInt(version string) int {
	switch version {
	case "v1":
		return 1
	case "v2":
		return 2
	default:
		return 2
	}
}

// isOperational reports whether the provider is in a serviceable state or
// whether callers should short-circuit without issuing any network I/O.
//
// A (false, reason) result means the token lifecycle manager has given up
// retrying reauthentication (see TokenLifecycleManager.IsDegraded) and every
// outbound call MUST fail fast with secret.ErrProviderUnavailable. Callers
// SHOULD surface the returned reason through their observability signals so
// operators can distinguish a wedged lifecycle from downstream auth or
// network failures.
//
// This predicate is the single source of truth shared between Get() and
// HealthWithContext() and closes the F6 split-brain finding documented in
// specs/008-openbao-provider/tasks.md (R5-v3 remediation / Theme 49.3).
func (p *Provider) isOperational() (ok bool, reason string) {
	if p.lifecycle != nil && p.lifecycle.IsDegraded() {
		return false, "lifecycle degraded"
	}
	return true, ""
}

// Get retrieves a secret by logical name from the OpenBao KV engine.
//
// The OTel span is opened BEFORE the degraded-state short-circuit (R2-M1)
// so the primary failure mode remains observable via the standard
// `openbao.get` span and the `openbao_get_total` / `openbao_get_duration_
// seconds` instruments. Degraded-state paths emit `result="degraded"` on
// the counter so dashboards can distinguish them from terminal errors.
func (p *Provider) Get(ctx context.Context, name string) (secret.SecretValue, error) {
	start := time.Now()
	ctx, span := p.otel.startSpan(ctx, "openbao.get",
		attribute.String("logical_name", name),
		attribute.String("provider", providerName),
	)
	defer span.End()

	// Phase 19j / M4 (AGE-379): ResolvePath MUST run before the
	// isOperational() check so invalid-name errors surface regardless of
	// lifecycle state. spec.md:135-138,165-166 promises
	// "Invalid OpenBao path format (…): Invalid-name error returned"
	// unconditionally — a degraded provider must not mask argument
	// validation behind ErrProviderUnavailable.
	resolved, err := ResolvePath(name, p.pathPrefix)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		span.SetAttributes(attribute.String("result", "error"))
		p.otel.getDuration.Record(ctx, time.Since(start).Seconds())
		p.otel.getTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("error")))
		return secret.SecretValue{}, err
	}

	if ok, _ := p.isOperational(); !ok {
		err := fmt.Errorf("%w: token lifecycle degraded", secret.ErrProviderUnavailable)
		span.SetAttributes(
			attribute.Bool("openbao.degraded", true),
			attribute.String("result", "degraded"),
		)
		span.RecordError(err)
		span.SetStatus(codes.Error, "token lifecycle degraded")
		p.otel.getDuration.Record(ctx, time.Since(start).Seconds())
		p.otel.getTotal.Add(ctx, 1, metric.WithAttributes(resultAttr("degraded")))
		return secret.SecretValue{}, err
	}

	sv, err := p.get(ctx, name, resolved)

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

// get performs the actual KV fetch against OpenBao. The resolved path
// is computed in the caller (Get) — Phase 19j / M4 moved ResolvePath
// ahead of the isOperational() check so invalid-name errors surface
// even in the Degraded lifecycle state. `name` is retained here for
// error wrapping (ErrNotFound surfaces the original logical name to
// callers, not the prefix-qualified path).
func (p *Provider) get(ctx context.Context, name, resolved string) (secret.SecretValue, error) {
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
		case respErr.StatusCode == http.StatusForbidden,
			respErr.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("%w: %w", secret.ErrProviderAccessDenied, err)
		case respErr.StatusCode == http.StatusNotFound:
			// R2-H5: a 404 whose body contains either OpenBao's raw
			// "no handler for route" signature or the KV helper's
			// "preflight capability check returned 404" text indicates the
			// KV mount itself is missing. Operators see this as an
			// availability problem (misconfiguration), NOT a missing
			// secret key. Regular 404s for absent keys still map to
			// ErrNotFound below.
			if isMountNotFoundResponse(respErr) {
				return fmt.Errorf("%w: openbao: mount %q does not exist on server",
					secret.ErrProviderUnavailable, p.mountPath)
			}
			return fmt.Errorf("%w: %w", secret.ErrNotFound, err)
		case respErr.StatusCode >= 500:
			// All server-side 5xx (500, 501, 502, 503, 504, 521 / sealed,
			// etc.) are availability problems per FR-011.
			return fmt.Errorf("%w: %w", secret.ErrProviderUnavailable, err)
		case respErr.StatusCode >= 400:
			return fmt.Errorf("%w: %w", secret.ErrProviderInternal, err)
		}
	}

	// The SDK's KVv2 helper sometimes surfaces the mount-mismatch as a
	// plain error whose text is "preflight capability check returned 404".
	// Detect that string before falling through to ErrProviderInternal.
	if looksLikeMountNotFound(err.Error()) {
		return fmt.Errorf("%w: openbao: mount %q does not exist on server",
			secret.ErrProviderUnavailable, p.mountPath)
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

// isMountNotFoundResponse inspects a 404 ResponseError's body for the
// OpenBao signatures that mean "KV mount not enabled at this path" rather
// than "secret key not found".
func isMountNotFoundResponse(respErr *api.ResponseError) bool {
	if respErr == nil {
		return false
	}
	for _, msg := range respErr.Errors {
		if looksLikeMountNotFound(msg) {
			return true
		}
	}
	return false
}

// looksLikeMountNotFound returns true when the supplied error text matches
// an OpenBao/SDK mount-mismatch signature. The match is case-insensitive to
// cover minor variations across OpenBao versions.
func looksLikeMountNotFound(msg string) bool {
	if msg == "" {
		return false
	}
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "no handler for route ") ||
		strings.Contains(lower, "preflight capability check returned 404")
}

// Name returns the provider identifier.
func (p *Provider) Name() string {
	return providerName
}

// Health reports the provider's operational status with no caller context.
// It is a thin wrapper around HealthWithContext so the richer context-aware
// surface (H2) is the single source of truth while preserving the ctx-less
// secret.SecretProvider interface unchanged.
func (p *Provider) Health() secret.HealthStatus {
	return p.HealthWithContext(context.Background())
}

// HealthWithContext reports the provider's operational status, respecting
// the caller's deadline. The effective probe budget is the smaller of the
// caller's remaining deadline and the package-private defaultHealthTimeout
// constant (FR-090 removes the public `health_timeout` key). A ctx that is
// already cancelled on entry short-circuits to an unhealthy status with no
// outbound call, preserving the broker's aggregate health-check budget
// (H2/H3/M1).
//
// Two short-circuit branches emit FR-060 tokens directly, before the
// sys/health probe fires, so upstream failures are classified against
// the closed enum even when we skip the outbound call (Q-R8-M1 /
// AGE-422):
//
//   - ctx.Err() != nil on entry returns Reason="server unreachable"
//     (the caller's deadline has already expired or the broker root
//     ctx was cancelled; no connectivity attempt is worthwhile).
//   - p.isOperational() == false returns Reason="auth token invalid"
//     (the in-process token lifecycle has landed the provider in a
//     degraded state — lookup-self proof failed, credentials expired,
//     or re-auth has exhausted its retry budget — so FR-060 Table B's
//     canonical auth-invalid token is emitted without re-probing the
//     server).
//
// FR-060: the sys/health outcome is mapped to one of the canonical
// Reason strings via mapHealthReason ("server uninitialized" / "server
// standby" / "server sealed" / "server unreachable" / ""). When the
// sys/health half is healthy, HealthWithContext composes it with the
// Table B auth/token/lookup-self outcome: a failing lookup-self
// downgrades the result to Healthy=false + Reason="auth token invalid".
// An unhealthy Table A reason wins over a failing lookup-self so
// operators see the root cause (plan §FR-060 / contracts
// /provider-interface.md §Health Table B).
func (p *Provider) HealthWithContext(ctx context.Context) secret.HealthStatus {
	if err := ctx.Err(); err != nil {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.ctx_cancelled", zap.Error(err))
		return secret.HealthStatus{Healthy: false, Reason: "server unreachable"}
	}

	if ok, reason := p.isOperational(); !ok {
		p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.lifecycle_degraded", zap.String("lifecycle_state", reason))
		return secret.HealthStatus{Healthy: false, Reason: "auth token invalid"}
	}

	effective := effectiveHealthBudget(ctx, defaultHealthTimeout)
	subCtx, cancel := context.WithTimeout(ctx, effective)
	defer cancel()

	resp, err := p.client.Sys().HealthWithContext(subCtx)
	if reason := mapHealthReason(err, resp); reason != "" {
		p.otel.healthCheck.Add(subCtx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.sys_health_unhealthy",
			zap.String("reason", reason),
			zap.Error(err),
		)
		return secret.HealthStatus{Healthy: false, Reason: reason}
	}

	if hs, ok := p.checkKVMount(subCtx); !ok {
		return hs
	}

	_, err = p.client.Auth().Token().LookupSelfWithContext(subCtx)
	if err != nil {
		p.otel.healthCheck.Add(subCtx, 1, metric.WithAttributes(resultAttr("unhealthy")))
		p.logger.Warn("openbao.health.token_lookup_failed", zap.Error(err))
		return secret.HealthStatus{Healthy: false, Reason: "auth token invalid"}
	}

	p.otel.healthCheck.Add(subCtx, 1, metric.WithAttributes(resultAttr("healthy")))
	return secret.HealthStatus{Healthy: true}
}

// mapHealthReason maps an OpenBao sys/health probe outcome to the
// canonical FR-060 Reason taxonomy (plan §FR-060 Table A,
// contracts/provider-interface.md §Health Table A). It is deliberately
// decoupled from the subsequent auth/token/lookup-self composition
// (Table B), which is handled by HealthWithContext itself.
//
// Inputs:
//   - err is the error surface returned by client.Sys().HealthWithContext
//     (or nil when the probe succeeded).
//   - resp is the parsed *api.HealthResponse returned by the SDK on the
//     success path; it may be nil when err != nil or when the SDK fails
//     to decode the response body.
//
// Output: the bare Reason token per the six-row FR-060 table, or "" for
// a fully-healthy sys/health response. A "" return signals to callers
// that they should proceed with the Table B composition.
//
// Mapping (binding; see the exact row numbering in
// contracts/provider-interface.md §Health Table A):
//
//	err with *api.ResponseError.StatusCode == 501         → "server uninitialized"
//	err with *api.ResponseError.StatusCode ∈ {429, 473}   → "server standby"
//	err with *api.ResponseError.StatusCode == 503         → "server unreachable"
//	err other (network/DNS/context/wrapped non-ResponseError) → "server unreachable"
//	err unmapped *api.ResponseError.StatusCode            → "server unreachable"
//	nil err + nil resp                                    → "server unreachable"
//	nil err + !resp.Initialized                           → "server uninitialized"
//	nil err + resp.Sealed                                 → "server sealed"
//	nil err + resp.Standby                                → "server standby"
//	nil err + healthy body                                → ""
//
// Note: the body-inspection branch checks !Initialized BEFORE Sealed so
// that an uninitialized OpenBao — which the SDK reports via the default
// ?uninitcode=200 override as HTTP 200 with both Initialized=false AND
// Sealed=true — surfaces the more specific root-cause reason ("server
// uninitialized") rather than the ambiguous downstream symptom
// ("server sealed"). This keeps the body-flag precedence aligned with the
// error-path row numbering (501 wins over 503 in Table A rows 1 & 3).
//
// Dependencies are intentionally capped to stdlib `errors` plus the
// existing `github.com/openbao/openbao/api/v2` types so the closure
// scope introduces no new transitive dependencies (AGE-341 / AGE-350).
func mapHealthReason(err error, resp *api.HealthResponse) string {
	if err != nil {
		var respErr *api.ResponseError
		if errors.As(err, &respErr) {
			switch respErr.StatusCode {
			case http.StatusNotImplemented:
				return "server uninitialized"
			case http.StatusTooManyRequests, 473:
				return "server standby"
			}
			// H3 (Codex 19:38): a raw 503 reaching the *api.ResponseError
			// arm is the upstream/proxy-unavailable case (LB, istio-envoy,
			// kube-proxy) and MUST fall through to "server unreachable"
			// per FR-060 Table A "Any other non-200 → server unreachable".
			// OpenBao normalizes real Sealed=true / Initialized=false /
			// Standby=true into the decoded HEALTH BODY on HTTP 200, which
			// is handled by the body-flag branches below.
		}
		return "server unreachable"
	}
	if resp == nil {
		return "server unreachable"
	}
	if !resp.Initialized {
		return "server uninitialized"
	}
	if resp.Sealed {
		return "server sealed"
	}
	if resp.Standby {
		return "server standby"
	}
	return ""
}

// effectiveHealthBudget returns the smaller of the caller's remaining
// deadline and the provider-configured HealthTimeout. If the caller has no
// deadline, the configured HealthTimeout is used as-is. If the caller's
// remaining budget is non-positive, a tiny positive duration is returned so
// the subsequent context.WithTimeout still produces a cancellable sub-ctx
// that the outbound call can observe (the already-expired outer ctx will
// short-circuit it immediately).
func effectiveHealthBudget(ctx context.Context, configured time.Duration) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return configured
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return time.Millisecond
	}
	if configured > 0 && configured < remaining {
		return configured
	}
	return remaining
}

// checkKVMount probes the configured KV mount by issuing a GET against a
// deterministically-non-existent key underneath it. We rely on two OpenBao
// invariants to distinguish mount-missing from key-missing (R2-H5):
//
//   - If the mount does not exist, OpenBao returns HTTP 404 with the body
//     signature `"no handler for route ..."` (route-table miss, before
//     any mount-specific logic runs). Our mapError already treats this
//     signature as ErrProviderUnavailable on the Get-path; Health must
//     surface the same classification so /healthz reports an actionable
//     misconfiguration.
//   - If the mount exists but the probed key does not, OpenBao returns
//     HTTP 404 with an empty `errors` array (or `api.ErrSecretNotFound`
//     via the SDK). That is the healthy case: we just proved the mount
//     is wired and accepts requests from our authenticated token.
//
// The probe path is built from the configured KV version so the same logic
// works on both v1 (`<mount>/<key>`) and v2 (`<mount>/data/<key>`) backends.
// `.agentkeeper-health-probe` is a reserved key no production workflow
// writes to; if it ever does, it would simply succeed and still prove mount
// existence, which keeps the probe safe.
//
// Returns (status, true) when the mount exists or the probe is
// inconclusive (so the outer Health() keeps its existing classification
// for auth errors); (unhealthyStatus, false) when the mount is missing.
func (p *Provider) checkKVMount(ctx context.Context) (secret.HealthStatus, bool) {
	if p.mountPath == "" {
		return secret.HealthStatus{}, true
	}
	probeKey := ".agentkeeper-health-probe"
	var mountProbePath string
	switch p.kvVersion {
	case 2:
		mountProbePath = fmt.Sprintf("%s/data/%s", p.mountPath, probeKey)
	default:
		mountProbePath = fmt.Sprintf("%s/%s", p.mountPath, probeKey)
	}

	resp, err := p.client.Logical().ReadRawWithContext(ctx, mountProbePath)
	if resp != nil {
		defer func() { _ = resp.Body.Close() }()
	}
	if err == nil && resp != nil && resp.StatusCode == http.StatusNotFound {
		if bodyLooksLikeMountNotFound(resp) {
			return p.kvMountMissingStatus(ctx), false
		}
		return secret.HealthStatus{}, true
	}
	if err != nil {
		if errors.Is(err, api.ErrSecretNotFound) {
			return secret.HealthStatus{}, true
		}
		var respErr *api.ResponseError
		if errors.As(err, &respErr) && respErr.StatusCode == http.StatusNotFound {
			if isMountNotFoundResponse(respErr) {
				return p.kvMountMissingStatus(ctx), false
			}
			return secret.HealthStatus{}, true
		}
		if looksLikeMountNotFound(err.Error()) {
			return p.kvMountMissingStatus(ctx), false
		}
		return secret.HealthStatus{}, true
	}
	return secret.HealthStatus{}, true
}

// bodyLooksLikeMountNotFound peeks at a non-streamed 404 response body
// to detect the raw "no handler for route" signature. The caller is
// responsible for closing resp.Body; we only read a bounded prefix so we
// don't exhaust memory on a misbehaving server response.
func bodyLooksLikeMountNotFound(resp *api.Response) bool {
	if resp == nil || resp.Body == nil {
		return false
	}
	const maxProbeBodyRead = 4 * 1024
	buf, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyRead))
	if err != nil {
		return false
	}
	return looksLikeMountNotFound(string(buf))
}

// kvMountMissingStatus records the unhealthy outcome in OTel and returns
// the FR-060-compliant HealthStatus for a missing KV mount.
//
// Operator detail (the configured mount path) rides on the zap
// "openbao.health.kv_mount_missing" log record's `mount` field and on
// the OTel health-check counter's `reason="kv_mount_missing"`
// attribute; it is NOT surfaced on HealthStatus.Reason, which is
// pinned to the FR-060 closed-enum token "server unreachable" so the
// /healthz boundary remains within the documented Table A taxonomy
// (Q-R8-L1 / AGE-422).
func (p *Provider) kvMountMissingStatus(ctx context.Context) secret.HealthStatus {
	p.otel.healthCheck.Add(ctx, 1, metric.WithAttributes(
		resultAttr("unhealthy"),
		attribute.String("reason", "kv_mount_missing"),
	))
	reason := "server unreachable"
	p.logger.Warn("openbao.health.kv_mount_missing", zap.String("mount", p.mountPath))
	return secret.HealthStatus{Healthy: false, Reason: reason}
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
