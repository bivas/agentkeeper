// Package main is the entrypoint for the client-auditor service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/bivas/agentkeeper/internal/auditor/config"
	"github.com/bivas/agentkeeper/internal/auditor/query"
	transporthttp "github.com/bivas/agentkeeper/internal/auditor/transport/http"
	"github.com/bivas/agentkeeper/pkg/audit"
)

func main() {
	os.Exit(run())
}

func run() int {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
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

	logger.Info("starting client-auditor",
		zap.String("output_dir", cfg.Audit.OutputDir),
		zap.String("address", cfg.Server.Address),
	)

	auditor, err := audit.NewFileAuditor(cfg.Audit, logger)
	if err != nil {
		logger.Error("creating auditor", zap.Error(err))
		return 1
	}

	querier, err := audit.NewFileScanQuerier(cfg.Audit.OutputDir, cfg.Query.MaxWindow, logger)
	if err != nil {
		logger.Error("creating querier", zap.Error(err))
		return 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var cleaner *audit.Cleaner
	if cfg.Retention.Enabled {
		fw, ok := auditor.(*audit.FileWriter)
		if !ok {
			logger.Error("retention enabled but auditor is not a FileWriter")
			return 1
		}
		cleaner, err = audit.NewCleaner(cfg.Audit.OutputDir, cfg.Retention, fw, logger)
		if err != nil {
			logger.Error("creating retention cleaner", zap.Error(err))
			return 1
		}
		cleaner.Start(ctx)
	}

	handler := transporthttp.NewHandler(auditor, querier, cfg.Query.MaxWindow, logger)
	fileReader := query.NewFileReader(cfg.Audit.OutputDir, logger)
	exportHandler := transporthttp.NewExportHandler(fileReader, cfg.Query.MaxWindow, logger)
	router := transporthttp.NewRouter(handler, exportHandler, logger)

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
			return 1
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", zap.Error(err))
	}

	if cleaner != nil {
		cleaner.Stop()
	}

	closeCtx, closeCancel := context.WithTimeout(context.Background(), cfg.Audit.DrainTimeout)
	defer closeCancel()

	if err := auditor.Close(closeCtx); err != nil {
		logger.Error("auditor close error", zap.Error(err))
		return 1
	}

	logger.Info("shutdown complete")
	return 0
}

func buildLogger(cfg config.LogConfig) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		level = zapcore.InfoLevel
	}

	zapCfg := zap.Config{
		Level:            zap.NewAtomicLevelAt(level),
		Encoding:         cfg.Encoding,
		OutputPaths:      cfg.OutputPaths,
		ErrorOutputPaths: cfg.ErrorOutputPaths,
		EncoderConfig:    zap.NewProductionEncoderConfig(),
	}

	if cfg.Encoding == "" {
		zapCfg.Encoding = "json"
	}
	if len(zapCfg.OutputPaths) == 0 {
		zapCfg.OutputPaths = []string{"stdout"}
	}
	if len(zapCfg.ErrorOutputPaths) == 0 {
		zapCfg.ErrorOutputPaths = []string{"stderr"}
	}

	return zapCfg.Build()
}
