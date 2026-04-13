package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/bivas/agentkeeper/internal/admin/cache"
	"github.com/bivas/agentkeeper/internal/admin/postgres"
	"github.com/bivas/agentkeeper/internal/admin/service"
	transporthttp "github.com/bivas/agentkeeper/internal/admin/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := loadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "loading config: %v\n", err)
		return 1
	}

	logger, err := buildLogger(cfg.Log)
	if err != nil {
		fmt.Fprintf(os.Stderr, "building logger: %v\n", err)
		return 1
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
		return 1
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
		return 1
	}
	defer pool.Close()

	if cfg.Database.MigrateOnStart {
		logger.Info("running database migrations")
		if err := postgres.RunMigrations(cfg.Database.URL); err != nil {
			logger.Error("running migrations", zap.Error(err))
			return 1
		}
		logger.Info("database migrations complete")
	}

	// Build repositories
	clientRepo, err := postgres.NewClientRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating client repository", zap.Error(err))
		return 1
	}
	roleRepo, err := postgres.NewRoleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating role repository", zap.Error(err))
		return 1
	}
	clientRoleRepo, err := postgres.NewClientRoleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating client role repository", zap.Error(err))
		return 1
	}
	pathRuleRepo, err := postgres.NewPathRuleRepository(pool, meter, tracer)
	if err != nil {
		logger.Error("creating path rule repository", zap.Error(err))
		return 1
	}

	// Build audit emitter
	auditor, err := audit.NewFileAuditor(cfg.Audit, logger)
	if err != nil {
		logger.Error("creating auditor", zap.Error(err))
		return 1
	}
	auditEmitter, err := service.NewAuditEmitter(auditor, "client-admin", logger, meter, tracer)
	if err != nil {
		logger.Error("creating audit emitter", zap.Error(err))
		return 1
	}

	// Build cache
	authzCache, err := cache.New(cfg.Cache.AuthorizationTTL, cfg.Cache.MaxSize, meter)
	if err != nil {
		logger.Error("creating authorization cache", zap.Error(err))
		return 1
	}

	// Build services
	clientSvc, err := service.NewClientService(clientRepo, clientRoleRepo, pathRuleRepo, auditEmitter, authzCache, logger, meter)
	if err != nil {
		logger.Error("creating client service", zap.Error(err))
		return 1
	}
	roleSvc := service.NewRoleService(roleRepo, logger)
	authzSvc, err := service.NewAuthorizationService(clientRepo, pathRuleRepo, authzCache, logger, meter, tracer)
	if err != nil {
		logger.Error("creating authorization service", zap.Error(err))
		return 1
	}

	// Build HTTP layer
	handler := transporthttp.NewHandler(clientSvc, roleSvc, authzSvc, logger)
	healthHandler := transporthttp.NewHealthHandler(pool)
	router := transporthttp.NewRouter(handler, healthHandler, logger)

	srv := &http.Server{
		Addr:         cfg.Server.Address,
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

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
			logger.Error("server error", zap.Error(err))
			return 1
		}
	}

	// Graceful shutdown: stop HTTP server
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	exitCode := 0

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
		exitCode = 1
	}

	// Close audit subsystem
	drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer drainCancel()

	if err := auditor.Close(drainCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		exitCode = 1
	}

	otelShutdownCtx, otelShutdownCancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer otelShutdownCancel()

	if err := otelResult.Shutdown(otelShutdownCtx); err != nil {
		logger.Error("OTel shutdown error", zap.Error(err))
		exitCode = 1
	}

	// pool.Close() is deferred above — closes DB connections last
	logger.Info("shutdown complete")
	return exitCode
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
