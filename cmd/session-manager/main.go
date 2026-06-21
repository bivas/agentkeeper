package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	sessioncache "github.com/bivas/agentkeeper/internal/session/cache"
	"github.com/bivas/agentkeeper/internal/session/domain"
	"github.com/bivas/agentkeeper/internal/session/postgres"
	"github.com/bivas/agentkeeper/internal/session/registry"
	"github.com/bivas/agentkeeper/internal/session/service"
	transporthttp "github.com/bivas/agentkeeper/internal/session/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

var cfgFile string

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "session-manager",
		Short:        "Agentkeeper session lifecycle management service",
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

	logger, err := buildLogger(cfg.Log)
	if err != nil {
		return fmt.Errorf("building logger: %w", err)
	}
	defer func() { _ = logger.Sync() }()

	logger.Info("starting session-manager",
		zap.String("address", cfg.Server.Address),
		zap.String("database", sanitizeDSN(cfg.Database.URL)),
	)

	ctx := context.Background()

	otelResult, err := setupOTel(ctx, cfg.OTel)
	if err != nil {
		return fmt.Errorf("setting up OTel: %w", err)
	}
	logger.Info("OTel providers initialised",
		zap.Bool("enabled", cfg.OTel.Enabled),
		zap.String("metric_exporter", cfg.OTel.MetricExporter),
		zap.String("trace_exporter", cfg.OTel.TraceExporter),
	)

	meter := otelResult.Meter
	tracer := otelResult.Tracer

	pool, err := connectDB(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	if cfg.Database.MigrateOnStart {
		logger.Info("running database migrations")
		if err := postgres.RunMigrations(cfg.Database.URL); err != nil {
			return fmt.Errorf("running migrations: %w", err)
		}
		logger.Info("database migrations complete")
	}

	sessionRepo, err := postgres.NewSessionRepository(pool, meter, tracer)
	if err != nil {
		return fmt.Errorf("creating session repository: %w", err)
	}
	credRepo, err := postgres.NewCredentialRepository(pool, meter, tracer)
	if err != nil {
		return fmt.Errorf("creating credential repository: %w", err)
	}

	auditor, err := newAuditor(cfg, logger)
	if err != nil {
		return fmt.Errorf("creating auditor: %w", err)
	}
	auditEmitter, err := service.NewAuditEmitter(auditor, "session-manager", logger, meter, tracer)
	if err != nil {
		return fmt.Errorf("creating audit emitter: %w", err)
	}

	var cache domain.SessionCache
	if cfg.Cache.Enabled {
		cache = sessioncache.New(cfg.Cache.TTL, false, meter)
		logger.Info("validation cache enabled", zap.Duration("ttl", cfg.Cache.TTL))
	}

	auth := service.NewAuthenticator(credRepo, logger)

	registryClient := registry.NewClient(
		cfg.ClientRegistry.BaseURL,
		cfg.ClientRegistry.Timeout,
		logger,
		tracer,
		meter,
	)

	sessionSvc, err := service.NewSessionService(
		sessionRepo,
		credRepo,
		auth,
		registryClient,
		cache,
		auditEmitter,
		logger,
		meter,
		tracer,
		cfg.Session.TTL,
		service.WithLogSuccessfulValidations(cfg.Audit.LogSuccessfulValidations),
	)
	if err != nil {
		return fmt.Errorf("creating session service: %w", err)
	}

	credSvc := service.NewCredentialService(credRepo)

	apiKeyRepo, err := postgres.NewAPIKeyRepository(pool, meter, tracer)
	if err != nil {
		return fmt.Errorf("creating api key repository: %w", err)
	}
	apiKeySvc, err := service.NewAPIKeyService(
		apiKeyRepo, registryClient, auditEmitter,
		cfg.APIKeys.MaxPerClient,
		logger, meter, tracer,
	)
	if err != nil {
		return fmt.Errorf("creating api key service: %w", err)
	}

	handler := transporthttp.NewHandler(sessionSvc, credSvc, apiKeySvc, logger)
	healthHandler := transporthttp.NewHealthHandler(pool, cfg.Cache.Enabled)
	router := transporthttp.NewRouter(handler, healthHandler, logger, cfg.Operator.NameHeader, cfg.Operator.EmailHeader)

	srv := &http.Server{
		Addr:         cfg.Server.Address,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	// Start background sweep goroutine
	sweepCtx, sweepCancel := context.WithCancel(context.Background())
	sweepDone := make(chan struct{})
	go func() {
		defer close(sweepDone)
		ticker := time.NewTicker(cfg.Session.SweepInterval)
		defer ticker.Stop()
		logger.Info("background sweep started", zap.Duration("interval", cfg.Session.SweepInterval))
		for {
			select {
			case <-sweepCtx.Done():
				logger.Info("background sweep stopped")
				return
			case <-ticker.C:
				count, err := sessionSvc.SweepExpired(sweepCtx)
				if err != nil {
					logger.Error("session.sweep.failed",
						zap.Error(err),
					)
				} else {
					logger.Info("session.sweep.completed",
						zap.Int("expired_count", count),
					)
				}
			}
		}
	}()

	// Start HTTP server
	errCh := make(chan error, 1)
	go func() {
		logger.Info("HTTP server listening", zap.String("addr", cfg.Server.Address))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	// Wait for shutdown signal or server error
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("received signal, shutting down", zap.String("signal", sig.String()))
	case err := <-errCh:
		if err != nil {
			sweepCancel()
			<-sweepDone
			return fmt.Errorf("server error: %w", err)
		}
	}

	var shutdownErr error

	// Graceful shutdown: stop sweep first
	sweepCancel()
	<-sweepDone

	// Stop HTTP server
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
		shutdownErr = err
	}

	// Close audit subsystem
	drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer drainCancel()

	if err := auditor.Close(drainCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		shutdownErr = err
	}

	// Close OTel providers
	otelShutdownCtx, otelShutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer otelShutdownCancel()

	if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
		logger.Error("OTel shutdown error", zap.Error(err))
		shutdownErr = err
	}

	logger.Info("shutdown complete")
	return shutdownErr
}

func connectDB(ctx context.Context, cfg DatabaseConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxOpenConns
	poolCfg.MinConns = cfg.MaxIdleConns
	poolCfg.MaxConnLifetime = cfg.ConnMaxLifetime

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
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

// startupAuditorCloseTimeout bounds the file-sink Close on the early
// HTTP-sink failure path in newAuditor so a wedged fsync doesn't stall
// startup. Mirrors the same constant in cmd/secret-broker/main.go.
const startupAuditorCloseTimeout = 5 * time.Second

// newAuditor constructs the runtime auditor per audit-http-sink.md §5
// (010-kind-up-dev / Phase 4 / T067). Returns the file auditor alone when
// `auditor.base_url` is empty (FR-061 — file-only mode preserved); when
// non-empty wraps `[file, http]` in a MultiAuditor so writes are durably
// persisted by the file sink AND best-effort emitted to the central
// auditor. On HTTP-sink construction failure the file sink is closed
// before the error is returned so no file handle leaks.
func newAuditor(cfg *AppConfig, logger *zap.Logger) (audit.Auditor, error) {
	file, err := audit.NewFileAuditor(cfg.Audit.Config, logger)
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
		Service:     "session-manager",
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

// sanitizeDSN strips credentials from a DSN for safe logging.
func sanitizeDSN(dsn string) string {
	if dsn == "" {
		return ""
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "[redacted]"
	}
	return u.Redacted()
}
