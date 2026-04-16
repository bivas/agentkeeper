package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"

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

	meter := otelResult.Meter
	tracer := otelResult.Tracer

	auditor, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
	if err != nil {
		return fmt.Errorf("creating auditor: %w", err)
	}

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
		op, opErr := openbao.NewProvider(cfg.Provider.OpenBao,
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
	if closer, ok := provider.(io.Closer); ok {
		defer func() {
			if cErr := closer.Close(); cErr != nil {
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

	switch mode {
	case "http":
		return runHTTP(cfg, brokerSvc, auditEmitter, auditor, otelResult, logger)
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

		return runMCP(cfg, brokerSvc, identitySource, auditEmitter, auditor, otelResult, logger)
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

func runHTTP(cfg *AppConfig, svc domain.BrokerService, emitter *service.AuditEmitter, auditor audit.Auditor, otelResult *OTelResult, logger *zap.Logger) error {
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

	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down", zap.String("signal", sig.String()))
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("server error: %w", err)
		}
	}

	// T071: aggregate every shutdown-phase error via errors.Join so operators
	// see the full picture, not only the last failure.
	var shutdownErrs []error

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("http server shutdown: %w", err))
	}

	emitter.Stop()

	drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer drainCancel()
	if err := auditor.Close(drainCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("auditor close: %w", err))
	}

	otelShutdownCtx, otelShutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer otelShutdownCancel()
	if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
		logger.Error("OTel shutdown error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("otel shutdown: %w", err))
	}

	logger.Info("shutdown complete")
	return errors.Join(shutdownErrs...)
}

func runMCP(cfg *AppConfig, svc domain.BrokerService, ids domain.IdentitySource, emitter *service.AuditEmitter, auditor audit.Auditor, otelResult *OTelResult, logger *zap.Logger) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- transportmcp.RunStdio(ctx, svc, ids, logger)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down MCP server", zap.String("signal", sig.String()))
		cancel()
		if err := <-errCh; err != nil {
			logger.Warn("MCP server exit error after signal", zap.Error(err))
		}
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("MCP server error: %w", err)
		}
	}

	// T071: aggregate every shutdown-phase error via errors.Join so operators
	// see the full picture, not only the last failure.
	var shutdownErrs []error

	emitter.Stop()

	drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer drainCancel()
	if err := auditor.Close(drainCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("auditor close: %w", err))
	}

	otelShutdownCtx, otelShutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer otelShutdownCancel()
	if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
		logger.Error("OTel shutdown error", zap.Error(err))
		shutdownErrs = append(shutdownErrs, fmt.Errorf("otel shutdown: %w", err))
	}

	logger.Info("MCP shutdown complete")
	return errors.Join(shutdownErrs...)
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
