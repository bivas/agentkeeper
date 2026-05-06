package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	adminclient "github.com/bivas/agentkeeper/internal/broker/client/admin"
	sessionclient "github.com/bivas/agentkeeper/internal/broker/client/session"
	"github.com/bivas/agentkeeper/internal/broker/domain"
	brokeridentity "github.com/bivas/agentkeeper/internal/broker/identity"
	"github.com/bivas/agentkeeper/internal/broker/service"
	transporthttp "github.com/bivas/agentkeeper/internal/broker/transport/http"
	transportmcp "github.com/bivas/agentkeeper/internal/broker/transport/mcp"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/openbao"
	"github.com/bivas/agentkeeper/pkg/secret"
)

var (
	cfgFile        string
	mode           string
	callerIdentity string
)

// newFileAuditor and openbaoNewProvider are package-level injection
// seams for cmd/secret-broker unit tests. Production code keeps the
// default bindings; tests may swap either (see main_test.go) to
// simulate early-startup failure paths and assert the startupClosers
// deferred unwind cleans up previously-constructed resources exactly
// once. (L1 / R5 / T165-T166)
//
// newHTTPAuditor is the parallel injection seam for the central-auditor
// HTTP sink (010-kind-up-dev / Phase 4 / T065). Tests may override it to
// simulate HTTPSink construction failure and assert that newAuditor
// closes the file sink before propagating the error (FR-200; Constitution
// Principle V).
var (
	newFileAuditor     = audit.NewFileAuditor
	newHTTPAuditor     = audit.NewHTTPAuditor
	openbaoNewProvider = openbao.NewProvider
)

// startupAuditorCloseTimeout bounds the context handed to the
// auditor's Close during the early-startup unwind below, since the
// deferred cleanup has no live request context and must still not
// block forever if the filesystem flush wedges. The same budget is
// reused for the OTel shutdown step since both are best-effort
// drain-and-close operations from the same deferred scope.
const startupAuditorCloseTimeout = 5 * time.Second

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "secret-broker",
		Short:        "Agentkeeper secret brokering service",
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			return run(cfgFile, mode, callerIdentity)
		},
	}
	cmd.Flags().StringVar(&cfgFile, "config", "", "path to config file")
	cmd.Flags().StringVar(&mode, "mode", "http", "transport mode: http or mcp")
	cmd.Flags().StringVar(&callerIdentity, "caller-identity", "", "opaque API key for pre-bound client identity (MCP mode)")
	return cmd
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func run(configPath, mode, callerIdentityFlag string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	logger, levelWarning, err := buildLogger(cfg.Log, mode)
	if err != nil {
		return fmt.Errorf("building logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	// startupClosers captures resources constructed during run()'s
	// early-startup phase so every failure return path unwinds them
	// uniformly. Entries are registered *immediately after* each
	// resource is successfully constructed; the deferred block below
	// iterates them in reverse (LIFO) and joins their errors so
	// operators see the complete close-failure picture, not just the
	// last one. On the happy path — just before `return runHTTP(...)`
	// and `return runMCP(...)` — the slice is reassigned to nil so the
	// transport functions' shutdownAll call becomes the authoritative
	// cleanup owner. Transport functions and their existing defers
	// already cover post-handoff cleanup, so the slice is intentionally
	// scoped to the early-startup window. (L1 / R5 / T165)
	var startupClosers []io.Closer
	defer func() {
		if len(startupClosers) == 0 {
			return
		}
		var errs []error
		for i := len(startupClosers) - 1; i >= 0; i-- {
			c := startupClosers[i]
			if c == nil {
				continue
			}
			if cErr := c.Close(); cErr != nil {
				errs = append(errs, cErr)
			}
		}
		if joined := errors.Join(errs...); joined != nil {
			logger.Warn("startup cleanup reported errors",
				zap.Bool("startup_cleanup", true),
				zap.Error(joined),
			)
		}
	}()

	if levelWarning != "" {
		// T070: surface invalid log level values so operators can catch typos.
		logger.Warn("log_level.invalid_downgraded_to_info",
			zap.String("configured_level", levelWarning),
		)
	}

	logger.Info("starting secret-broker",
		zap.String("address", cfg.Server.Address),
		zap.String("mode", mode),
	)

	ctx := context.Background()
	otelCfg := cfg.OTel
	if mode == "mcp" {
		if otelCfg.MetricExporter == "stdout" || otelCfg.MetricExporter == "" {
			otelCfg.MetricExporter = "none"
		}
		if otelCfg.TraceExporter == "stdout" || otelCfg.TraceExporter == "" {
			otelCfg.TraceExporter = "none"
		}
	}
	otelResult, err := setupOTel(ctx, otelCfg)
	if err != nil {
		return fmt.Errorf("setting up OTel: %w", err)
	}
	// Register the OTel shutdown in startupClosers so that a later
	// failure (auditor or provider construction) still drains OTel
	// before returning. On the happy path startupClosers is nilled
	// out before the runHTTP/runMCP handoff and shutdownAll owns
	// the OTel shutdown instead.
	if otelResult.Shutdown != nil {
		shutdown := otelResult.Shutdown
		startupClosers = append(startupClosers, closerFunc(func() error {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), startupAuditorCloseTimeout)
			defer cancel()
			return shutdown(cleanupCtx)
		}))
	}

	meter := otelResult.Meter
	tracer := otelResult.Tracer

	auditor, err := newAuditor(cfg, logger)
	if err != nil {
		return fmt.Errorf("creating auditor: %w", err)
	}
	// Register the auditor in startupClosers so any subsequent
	// early-startup failure (provider construction, etc.) unwinds
	// it with the same bounded-timeout semantics used by
	// shutdownAll on the happy path.
	startupClosers = append(startupClosers, closerFunc(func() error {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), startupAuditorCloseTimeout)
		defer cancel()
		return auditor.Close(cleanupCtx)
	}))

	var provider secret.SecretProvider
	switch cfg.Provider.Type {
	case "file":
		providerOpts := []secret.Option{
			secret.WithLogger(logger),
		}
		if cfg.Provider.EncryptionKeyFile != "" {
			providerOpts = append(providerOpts, secret.WithEncryptionKeyFile(cfg.Provider.EncryptionKeyFile))
		}
		fp, fpErr := secret.NewFileProvider(cfg.Provider.BaseDir, providerOpts...)
		if fpErr != nil {
			return fmt.Errorf("creating secret provider: %w", fpErr)
		}
		provider = fp

	case "openbao":
		op, opErr := openbaoNewProvider(cfg.Provider.OpenBao,
			openbao.WithLogger(logger),
			openbao.WithMeterProvider(otelResult.MeterProvider),
			openbao.WithTracerProvider(otelResult.TracerProvider),
		)
		if opErr != nil {
			return fmt.Errorf("creating openbao provider: %w", opErr)
		}
		provider = op

	default:
		return fmt.Errorf("unsupported provider type: %q (supported: file, openbao)", cfg.Provider.Type)
	}

	// Any provider that holds background resources (token lifecycle, file
	// watchers, etc.) can opt in via io.Closer; handle it uniformly here
	// so we do not special-case providers in the switch above (L3 / V2).
	//
	// The provider Close is wired through sync.Once because it must be
	// drivable from two paths that may both fire:
	//   1. The startupClosers unwind, when a later init step (session
	//      validator, admin client, HTTP bind, etc.) fails before
	//      startupClosers is nilled out.
	//   2. The persistent deferred call below, which stays live on the
	//      happy path (runHTTP / runMCP own the provider's full lifetime
	//      and shutdownAll does not touch it).
	if closer, ok := provider.(io.Closer); ok {
		var closeOnce sync.Once
		var closeErr error
		closeProvider := func() error {
			closeOnce.Do(func() {
				closeErr = closer.Close()
			})
			return closeErr
		}
		startupClosers = append(startupClosers, closerFunc(closeProvider))
		defer func() {
			if cErr := closeProvider(); cErr != nil {
				logger.Error("provider close error",
					zap.String("provider", provider.Name()),
					zap.Error(cErr),
				)
			}
		}()
	}

	sessionValidator := sessionclient.NewClient(
		cfg.SessionManager.BaseURL,
		cfg.SessionManager.Timeout,
		logger,
		tracer,
		meter,
	)

	authzChecker := adminclient.NewClient(
		cfg.ClientAdmin.BaseURL,
		cfg.ClientAdmin.Timeout,
		logger,
		tracer,
		meter,
	)

	auditEmitter := service.NewAuditEmitter(auditor, logger, meter)

	brokerSvc := service.NewBrokerService(
		sessionValidator,
		authzChecker,
		provider,
		auditEmitter,
		logger,
		tracer,
		meter,
		service.WithSessionHealth(sessionValidator),
		service.WithAdminHealth(authzChecker),
		service.WithAuditHealth(auditEmitter),
	)

	emitterStopper := adaptEmitter(auditEmitter)

	switch mode {
	case "http":
		// Hand off ownership: runHTTP + shutdownAll + the persistent
		// provider defer own every startup resource from here on, so
		// disarm the early-startup unwind to avoid double-closing.
		startupClosers = nil
		return runHTTP(cfg, brokerSvc, emitterStopper, auditor, otelResult, logger)
	case "mcp":
		rawKey := resolveCallerIdentity(callerIdentityFlag, logger)
		if rawKey == "" {
			return fmt.Errorf("--caller-identity is required in MCP mode (set AGENTKEEPER_CALLER_IDENTITY env var or --caller-identity flag)")
		}
		if cfg.Identity.CredentialSecret == "" {
			return fmt.Errorf("identity.credential_secret is required in MCP mode (set AGENTKEEPER_IDENTITY_CREDENTIAL_SECRET env var or identity.credential_secret config key)")
		}

		identityCfg := brokeridentity.Config{
			RevalidationInterval: cfg.Identity.RevalidationInterval,
			SessionTTL:           cfg.Identity.SessionTTL,
			RotationThreshold:    cfg.Identity.RotationThreshold,
		}

		identitySource, err := brokeridentity.NewCallerIdentitySource(
			rawKey,
			sessionValidator,
			cfg.Identity.CredentialSecret,
			identityCfg,
			logger,
			tracer,
			meter,
			auditEmitter,
		)
		if err != nil {
			return fmt.Errorf("resolving caller identity: %w", err)
		}
		defer func() {
			if cErr := identitySource.Close(); cErr != nil {
				logger.Error("identity source close error", zap.Error(cErr))
			}
		}()

		// Hand off ownership: runMCP + shutdownAll + the persistent
		// provider defer own every startup resource from here on, so
		// disarm the early-startup unwind to avoid double-closing.
		startupClosers = nil
		return runMCP(cfg, brokerSvc, identitySource, emitterStopper, auditor, otelResult, logger)
	default:
		return fmt.Errorf("unsupported mode: %q (supported: http, mcp)", mode)
	}
}

// resolveCallerIdentity returns the API key from environment variable or CLI flag.
// Environment variable takes precedence per FR-002. Logs a warning when the
// CLI flag is used (not the env var) about /proc argument visibility.
func resolveCallerIdentity(flagValue string, logger *zap.Logger) string {
	if envVal := os.Getenv("AGENTKEEPER_CALLER_IDENTITY"); envVal != "" {
		return envVal
	}
	if flagValue != "" {
		logger.Warn("identity.cli_flag_warning",
			zap.String("suggestion", "Use AGENTKEEPER_CALLER_IDENTITY environment variable instead of --caller-identity flag to avoid exposing the API key in /proc/*/cmdline"),
		)
		return flagValue
	}
	return ""
}

func runHTTP(cfg *AppConfig, svc domain.BrokerService, emitter EmitterStopper, auditor AuditorCloser, otelResult *OTelResult, logger *zap.Logger) error {
	healthHandler := transporthttp.NewHealthHandler(svc, logger)
	router := transporthttp.NewRouterWithHealth(svc, healthHandler, logger)

	srv := &http.Server{
		Addr:         cfg.Server.Address,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", zap.String("addr", cfg.Server.Address))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	var serverErr error
	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down", zap.String("signal", sig.String()))
	case err := <-errCh:
		if err != nil {
			serverErr = fmt.Errorf("server error: %w", err)
		}
	}

	// T131: every exit path (signal OR server error) routes through the
	// centralized shutdownAll helper against a single bounded context so
	// the three-step cleanup runs the same way regardless of how we got
	// here. The HTTP server's own graceful Shutdown is colocated because
	// it shares the same budget.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	var shutdownErrs []error
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("http server shutdown: %w", err))
	}
	if err := shutdownAll(shutdownCtx, auditor, emitter, otelResult); err != nil {
		shutdownErrs = append(shutdownErrs, err)
	}

	shutdownErr := errors.Join(shutdownErrs...)
	logShutdownResult(logger, "HTTP", serverErr, shutdownErr)
	return errors.Join(serverErr, shutdownErr)
}

func runMCP(cfg *AppConfig, svc domain.BrokerService, ids domain.IdentitySource, emitter EmitterStopper, auditor AuditorCloser, otelResult *OTelResult, logger *zap.Logger) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- transportmcp.RunStdio(ctx, svc, ids, logger)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	var serverErr error
	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down MCP server", zap.String("signal", sig.String()))
		cancel()
		if err := <-errCh; err != nil {
			logger.Warn("MCP server exit error after signal", zap.Error(err))
		}
	case err := <-errCh:
		if err != nil {
			serverErr = fmt.Errorf("MCP server error: %w", err)
		}
	}

	// T132: mirror runHTTP — every exit path routes through shutdownAll
	// against a single bounded context, and the originating server error
	// (if any) is joined with the cleanup error so the caller sees both.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer shutdownCancel()

	shutdownErr := shutdownAll(shutdownCtx, auditor, emitter, otelResult)
	logShutdownResult(logger, "MCP", serverErr, shutdownErr)
	return errors.Join(serverErr, shutdownErr)
}

// newAuditor constructs the runtime auditor per audit-http-sink.md §5
// (010-kind-up-dev / Phase 4 / T065). Returns the file auditor alone when
// `auditor.base_url` is empty (FR-061 — file-only mode preserved); when
// non-empty wraps `[file, http]` in a MultiAuditor so writes are durably
// persisted by the file sink AND best-effort emitted to the central
// auditor. On HTTP-sink construction failure the file sink is closed
// before the error is returned so no file handle leaks (Constitution
// Principle V — explicit error handling).
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
	file, err := newFileAuditor(cfg.Audit.Config, logger)
	if err != nil {
		return nil, fmt.Errorf("audit file sink: %w", err)
	}
	if cfg.Auditor.BaseURL == "" {
		return file, nil
	}
	httpAud, err := newHTTPAuditor(audit.HTTPConfig{
		BaseURL:     cfg.Auditor.BaseURL,
		Timeout:     cfg.Auditor.Timeout,
		MaxAttempts: cfg.Auditor.MaxAttempts,
		Service:     "secret-broker",
	}, logger)
	if err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), startupAuditorCloseTimeout)
		defer cancel()
		_ = file.Close(closeCtx)
		return nil, fmt.Errorf("audit http sink: %w", err)
	}
	multi, err := audit.NewMultiAuditor(logger, file, httpAud)
	if err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), startupAuditorCloseTimeout)
		defer cancel()
		_ = httpAud.Close(closeCtx)
		_ = file.Close(closeCtx)
		return nil, fmt.Errorf("audit multi auditor: %w", err)
	}
	return multi, nil
}

// buildLogger constructs the application's zap logger from config. When the
// configured level cannot be parsed it is silently downgraded to Info but the
// offending value is returned as `levelWarning` so the caller can surface a
// warning once the logger is live (T070).
func buildLogger(cfg LogConfig, mode string) (*zap.Logger, string, error) {
	var levelWarning string
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		level = zapcore.InfoLevel
		if cfg.Level != "" {
			levelWarning = cfg.Level
		}
	}

	encoding := cfg.Encoding
	if encoding == "" {
		encoding = "json"
	}

	outputPath := "stdout"
	if mode == "mcp" {
		outputPath = "stderr"
	}

	zapCfg := zap.Config{
		Level:            zap.NewAtomicLevelAt(level),
		Encoding:         encoding,
		OutputPaths:      []string{outputPath},
		ErrorOutputPaths: []string{"stderr"},
		EncoderConfig:    zap.NewProductionEncoderConfig(),
	}

	logger, err := zapCfg.Build()
	if err != nil {
		return nil, "", err
	}
	return logger, levelWarning, nil
}
