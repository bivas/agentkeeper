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

	"github.com/go-chi/chi/v5"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
	dashboardidentity "github.com/bivas/agentkeeper/internal/dashboard/identity"
	dashboardservice "github.com/bivas/agentkeeper/internal/dashboard/service"
	dashboardsessions "github.com/bivas/agentkeeper/internal/dashboard/sessions"
	dashboardhttp "github.com/bivas/agentkeeper/internal/dashboard/transport/http"
	httpaudit "github.com/bivas/agentkeeper/internal/dashboard/transport/http/audit"
	dashboardadmin "github.com/bivas/agentkeeper/internal/dashboard/upstream/admin"
	dashboardsession "github.com/bivas/agentkeeper/internal/dashboard/upstream/session"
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

	downstreamHeaders := dashboardidentity.DownstreamHeaders{
		NameHeader:  cfg.Operator.Downstream.NameHeader,
		EmailHeader: cfg.Operator.Downstream.EmailHeader,
	}

	adminClient := dashboardadmin.NewClient(
		cfg.Upstream.ClientAdmin.BaseURL,
		cfg.Upstream.ClientAdmin.Timeout,
		downstreamHeaders,
		logger,
		otelResult.Tracer,
		otelResult.Meter,
	)

	sessionClient := dashboardsession.NewClient(
		cfg.Upstream.SessionManager.BaseURL,
		cfg.Upstream.SessionManager.Timeout,
		dashboardsession.CountConfig{
			Lookback: cfg.BFF.ActiveSessionCountLookback,
			Window:   cfg.BFF.ActiveSessionCountWindow,
			MaxPages: cfg.BFF.ActiveSessionCountMaxPages,
		},
		downstreamHeaders,
		logger,
		otelResult.Tracer,
		otelResult.Meter,
	)

	auditor, err := newAuditor(cfg, logger)
	if err != nil {
		return fmt.Errorf("creating auditor: %w", err)
	}
	auditEmitter := newAuditorEmitter(auditor, logger)

	usersSvc := dashboardservice.NewUsersService(
		adminClient,
		sessionClient,
		auditEmitter,
		dashboardservice.UsersServiceConfig{
			ActiveSessionCountLookback: cfg.BFF.ActiveSessionCountLookback,
			ActiveSessionCountWindow:   cfg.BFF.ActiveSessionCountWindow,
			ActiveSessionCountMaxPages: cfg.BFF.ActiveSessionCountMaxPages,
		},
		otelResult.Meter,
	)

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

	auditObs, err := httpaudit.NewObservability(otelResult.Meter, logger)
	if err != nil {
		return fmt.Errorf("audit observability: %w", err)
	}

	auditBackend := dashboardaudit.NewHTTPBackend(
		cfg.Downstreams.Auditor.BaseURL,
		cfg.Downstreams.Auditor.Timeout,
		dashboardidentity.DownstreamHeaders{
			NameHeader:  cfg.Operator.Downstream.NameHeader,
			EmailHeader: cfg.Operator.Downstream.EmailHeader,
		},
	)
	auditQueryHandler := httpaudit.NewQueryHandler(auditBackend, auditObs)
	auditExportHandler := httpaudit.NewExportHandler(auditBackend, auditObs)

	router := dashboardhttp.NewRouter(dashboardhttp.RouterDeps{
		Logger:             logger,
		IdentityMiddleware: dashboardidentity.Mw(identityCfg, logger, identityMetrics),
		MeHandler:          dashboardhttp.MeHandler(),
		RolesHandler:       dashboardhttp.RolesHandler(adminClient),
		UsersHandler:       dashboardhttp.NewUsersHandler(usersSvc),
		Readiness:          adminClient,
		APIRouteRegistrar: func(r chi.Router) {
			dashboardsessions.RegisterRoutes(r, sessionsSvc)
		},
		AuditQueryHandler:  auditQueryHandler,
		AuditExportHandler: auditExportHandler,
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
