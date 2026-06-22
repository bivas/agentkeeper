// Package main is the entrypoint for the dashboard-api BFF service.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	dashboardidentity "github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardsessions "github.com/bivas/agentkeeper/internal/dashboard/sessions"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	"github.com/bivas/agentkeeper/pkg/audit"
)

var cfgFile string

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "dashboard-api",
		Short:        "Agentkeeper operator dashboard BFF",
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runServer(cfgFile)
		},
	}
	cmd.Flags().StringVar(&cfgFile, "config", "", "path to config file")
	return cmd
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func runServer(configPath string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validating config: %w", err)
	}

	devCfg := dashboardidentity.DevConfig{
		Enabled: cfg.Operator.Dev.Enabled,
		Name:    cfg.Operator.Dev.Name,
		Email:   cfg.Operator.Dev.Email,
	}

	logger, err := buildLogger(cfg.Log)
	if err != nil {
		return fmt.Errorf("building logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	dashboardidentity.AnnounceDevOperator(logger, devCfg)

	logger.Info("starting dashboard-api",
		zap.String("address", cfg.Server.Address),
		zap.String("upstream_client_admin", cfg.Upstream.ClientAdmin.BaseURL),
		zap.String("upstream_session_manager", cfg.Upstream.SessionManager.BaseURL),
	)

	ctx := context.Background()

	otelResult, err := setupOTel(ctx, cfg.OTel)
	if err != nil {
		logger.Error("setting up OTel", zap.Error(err))
		return fmt.Errorf("setting up OTel: %w", err)
	}
	logger.Info("OTel providers initialised",
		zap.Bool("enabled", cfg.OTel.Enabled),
		zap.String("metric_exporter", cfg.OTel.MetricExporter),
		zap.String("trace_exporter", cfg.OTel.TraceExporter),
	)

	identityMetrics, err := dashboardidentity.NewMetrics(otelResult.Meter)
	if err != nil {
		return fmt.Errorf("identity metrics: %w", err)
	}

	identityCfg := dashboardidentity.Config{
		NameHeader:  cfg.Operator.NameHeader,
		EmailHeader: cfg.Operator.EmailHeader,
		Dev:         devCfg,
	}

	adminClient := dashboardadmin.NewClient(
		cfg.Upstream.ClientAdmin.BaseURL,
		cfg.Upstream.ClientAdmin.Timeout,
		dashboardidentity.DownstreamHeaders{
			NameHeader:  cfg.Operator.Downstream.NameHeader,
			EmailHeader: cfg.Operator.Downstream.EmailHeader,
		},
		logger,
		otelResult.Tracer,
		otelResult.Meter,
	)

	auditor, err := newAuditor(cfg, logger)
	if err != nil {
		return fmt.Errorf("creating auditor: %w", err)
	}

	downstreamHeaders := dashboardidentity.DownstreamHeaders{
		NameHeader:  cfg.Operator.Downstream.NameHeader,
		EmailHeader: cfg.Operator.Downstream.EmailHeader,
	}
	sessionsSvc := dashboardsessions.NewService(dashboardsessions.ServiceDeps{
		Lister: dashboardsessions.NewSessionListerClient(dashboardsessions.NewDownstreamClientConfig(
			cfg.Upstream.SessionManager.BaseURL,
			cfg.Upstream.SessionManager.Timeout,
			logger,
			otelResult.Tracer,
			otelResult.Meter,
			downstreamHeaders,
		)),
		Revoker: dashboardsessions.NewSessionRevokerClient(dashboardsessions.NewDownstreamClientConfig(
			cfg.Upstream.SessionManager.BaseURL,
			cfg.Upstream.SessionManager.Timeout,
			logger,
			otelResult.Tracer,
			otelResult.Meter,
			downstreamHeaders,
		)),
		Namer: dashboardsessions.NewClientNamerClient(dashboardsessions.NewDownstreamClientConfig(
			cfg.Upstream.ClientAdmin.BaseURL,
			cfg.Dashboard.Sessions.NameResolutionTimeout,
			logger,
			otelResult.Tracer,
			otelResult.Meter,
			downstreamHeaders,
		)),
		Auditor: auditor,
		Logger:  logger,
		Config: dashboardsessions.ServiceConfig{
			DefaultWindow:       cfg.Dashboard.Sessions.DefaultWindow,
			DefaultGroupLimit:   cfg.Dashboard.Sessions.DefaultGroupLimit,
			MaxGroupLimit:       cfg.Dashboard.Sessions.MaxGroupLimit,
			DownstreamPageLimit: cfg.Dashboard.Sessions.MaxGroupLimit,
		},
	})

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: dashboardidentity.Mw(identityCfg, logger, identityMetrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		Readiness:          adminClient,
		APIRouteRegistrar: func(r chi.Router) {
			dashboardsessions.RegisterRoutes(r, sessionsSvc)
		},
	})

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
			logger.Error("server error", zap.Error(err))
			return fmt.Errorf("server error: %w", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	var shutdownErr error

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
		shutdownErr = err
	}

	drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer drainCancel()

	if err := auditor.Close(drainCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		shutdownErr = err
	}

	otelShutdownCtx, otelShutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer otelShutdownCancel()

	if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
		logger.Error("OTel shutdown error", zap.Error(err))
		shutdownErr = err
	}

	logger.Info("shutdown complete")
	return shutdownErr
}

func buildLogger(cfg LogConfig) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		level = zapcore.InfoLevel
	}

	encoding := cfg.Encoding
	if encoding == "" {
		encoding = "json"
	}

	zapCfg := zap.Config{
		Level:            zap.NewAtomicLevelAt(level),
		Encoding:         encoding,
		OutputPaths:      []string{"stdout"},
		ErrorOutputPaths: []string{"stderr"},
		EncoderConfig:    zap.NewProductionEncoderConfig(),
	}

	return zapCfg.Build()
}

// startupAuditorCloseTimeout bounds Close on the file auditor during the
// HTTP-sink failure path in newAuditor so a wedged fsync doesn't stall
// startup. Mirrors cmd/client-admin/main.go.
const startupAuditorCloseTimeout = 5 * time.Second

// newAuditor constructs the runtime auditor per operator-intent-audit.md §Delivery
// and audit-http-sink.md §5. Returns the file auditor alone when
// `auditor.base_url` is empty; when non-empty wraps `[file, http]` in a
// MultiAuditor so operator-intent events are durably persisted and
// best-effort emitted to client-auditor.
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
	file, err := audit.NewFileAuditor(cfg.Audit, logger)
	if err != nil {
		return nil, fmt.Errorf("audit file sink: %w", err)
	}
	if cfg.Auditor.BaseURL == "" {
		return file, nil
	}
	httpAud, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     cfg.Auditor.BaseURL,
		Timeout:     cfg.Auditor.Timeout,
		MaxAttempts: cfg.Auditor.MaxAttempts,
		Service:     "dashboard-api",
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
