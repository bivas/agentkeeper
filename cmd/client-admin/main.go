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

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/postgres"
	"github.com/bivas/agentkeeper/internal/admin/service"
	transporthttp "github.com/bivas/agentkeeper/internal/admin/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

var cfgFile string

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "client-admin",
		Short:        "Agentkeeper client administration service",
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

	logger.Info("starting client-admin",
		zap.String("address", cfg.Server.Address),
		zap.String("database", sanitizeDSN(cfg.Database.URL)),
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

	meter := otelResult.Meter
	tracer := otelResult.Tracer

	pool, err := connectDB(ctx, cfg.Database)
	if err != nil {
		logger.Error("connecting to database", zap.Error(err))
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	if cfg.Database.MigrateOnStart {
		logger.Info("running database migrations")
		if err := postgres.RunMigrations(cfg.Database.URL); err != nil {
			logger.Error("running migrations", zap.Error(err))
			return fmt.Errorf("running migrations: %w", err)
		}
		logger.Info("database migrations complete")
	}

	clientRepo, err := postgres.NewClientRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating client repository", zap.Error(err))
		return fmt.Errorf("creating client repository: %w", err)
	}
	roleRepo, err := postgres.NewRoleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating role repository", zap.Error(err))
		return fmt.Errorf("creating role repository: %w", err)
	}
	clientRoleRepo, err := postgres.NewClientRoleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating client role repository", zap.Error(err))
		return fmt.Errorf("creating client role repository: %w", err)
	}
	pathRuleRepo, err := postgres.NewPathRuleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating path rule repository", zap.Error(err))
		return fmt.Errorf("creating path rule repository: %w", err)
	}

	auditor, err := newAuditor(cfg, logger)
	if err != nil {
		logger.Error("creating auditor", zap.Error(err))
		return fmt.Errorf("creating auditor: %w", err)
	}
	auditEmitter, err := service.NewAuditEmitter(auditor, "client-admin", logger, meter, tracer)
	if err != nil {
		logger.Error("creating audit emitter", zap.Error(err))
		return fmt.Errorf("creating audit emitter: %w", err)
	}

	authzCache, err := cache.New(cfg.Cache.AuthorizationTTL, cfg.Cache.MaxSize, meter)
	if err != nil {
		logger.Error("creating authorization cache", zap.Error(err))
		return fmt.Errorf("creating authorization cache: %w", err)
	}

	clientSvc, err := service.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, auditEmitter, authzCache, logger, meter)
	if err != nil {
		logger.Error("creating client service", zap.Error(err))
		return fmt.Errorf("creating client service: %w", err)
	}
	roleSvc := service.NewRoleService(roleRepo, logger)
	authzSvc, err := service.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	if err != nil {
		logger.Error("creating authorization service", zap.Error(err))
		return fmt.Errorf("creating authorization service: %w", err)
	}

	handler := transporthttp.NewHandler(clientSvc, roleSvc, authzSvc, pool, logger)
	router := transporthttp.NewRouter(handler, logger, cfg.Operator.NameHeader, cfg.Operator.EmailHeader)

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

func connectDB(ctx context.Context, cfg DatabaseConfig) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxOpenConns
	poolCfg.MinConns = cfg.MinConns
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
// (010-kind-up-dev / Phase 4 / T066). Returns the file auditor alone when
// `auditor.base_url` is empty (FR-061 — file-only mode preserved); when
// non-empty wraps `[file, http]` in a MultiAuditor so writes are durably
// persisted by the file sink AND best-effort emitted to the central
// auditor. On HTTP-sink construction failure the file sink is closed
// before the error is returned so no file handle leaks.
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
		Service:     "client-admin",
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
// URL-format DSNs use url.Redacted(); non-URL formats are fully redacted.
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
