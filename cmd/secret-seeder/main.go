// Package main implements the secret-seeder CLI, which writes secrets
// directly to the file-provider store on disk (via pkg/secret.FileProvider).
//
// LIMITATION (COMPLETE_REVIEW.md §7c item 4 / data-model.md §E2): this binary
// is file-provider-only by construction — it has no provider-selection flag
// and cannot target an OpenBao-backed secret-broker. A custom overlay that
// reuses seed-job.yaml alongside an OpenBao-configured broker would exit 0
// while silently writing to a store the broker never reads. The shipped
// deploy/kustomize/e2e/openbao overlay does not reference this Job at all;
// the openbao/base/init-job.yaml seeds its own demo secret via `bao kv put`
// instead. See docs/kind.md's `Job/secret-seeder` troubleshooting entry.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/bivas/agentkeeper/pkg/secret"
)

// Exit codes per contracts/seeder-cli.md (sysexits.h conventions).
const (
	exitOK         = 0
	exitUsage      = 64 // invalid usage / config
	exitDataError  = 65 // seeds file invalid
	exitSoftware   = 70 // write failure (I/O, codec)
	exitCantCreate = 78 // encryption key file unreadable
)

func main() {
	os.Exit(run())
}

// run executes the seeder and returns the process exit code.
// Separated from main so deferred cleanup (logger.Sync) always runs.
func run() int {
	cfg := loadConfig()

	// Bootstrap logger early so config validation errors are structured.
	logger, err := buildLogger(cfg.LogLevel, cfg.LogEncoding)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "failed to build logger: %v\n", err)
		return exitUsage
	}
	defer func() { _ = logger.Sync() }()

	if err := validateConfig(cfg); err != nil {
		logger.Error("seed.config.invalid", zap.String("error", err.Error()))
		return exitUsage
	}

	spec, err := LoadSeeds(cfg.SeedsFile)
	if err != nil {
		logger.Error("seed.load.failed", zap.String("error", err.Error()))
		return exitDataError
	}

	provider, err := secret.NewFileProvider(cfg.BaseDir,
		secret.WithEncryptionKeyFile(cfg.EncryptionKeyFile),
		secret.WithLogger(logger),
	)
	if err != nil {
		logger.Error("seed.provider.init.failed", zap.String("error", err.Error()))
		if errors.Is(err, secret.ErrKeyFileInvalid) {
			return exitCantCreate
		}
		return exitUsage
	}

	ctx := context.Background()
	if err := runSeeder(ctx, logger, provider, spec); err != nil {
		return exitSoftware
	}
	return exitOK
}

// runSeeder drives the core seed-write loop. It is separated from main()
// so unit tests can call it directly without spawning a subprocess.
func runSeeder(ctx context.Context, logger *zap.Logger, provider *secret.FileProvider, spec *SeedSpec) error {
	start := time.Now()
	logger.Info("seed.start",
		zap.Int("seeds_count", len(spec.Seeds)),
	)

	for _, entry := range spec.Seeds {
		value, err := entry.ResolvedValue()
		if err != nil {
			logger.Error("seed.write.failure",
				zap.String("path", entry.Path),
				zap.String("error", err.Error()),
			)
			return fmt.Errorf("resolving value for %q: %w", entry.Path, err)
		}

		if err := provider.Put(ctx, entry.Path, value); err != nil {
			logger.Error("seed.write.failure",
				zap.String("path", entry.Path),
				zap.String("error", err.Error()),
			)
			return fmt.Errorf("writing secret %q: %w", entry.Path, err)
		}

		logger.Info("seed.write.success",
			zap.String("path", entry.Path),
			zap.Int("size_bytes", len(value)),
		)
	}

	logger.Info("seed.complete",
		zap.Int("entries_written", len(spec.Seeds)),
		zap.Float64("duration_ms", float64(time.Since(start).Milliseconds())),
	)
	return nil
}

// buildLogger constructs a zap production logger with the given level and encoding.
func buildLogger(level, encoding string) (*zap.Logger, error) {
	var zapLevel zapcore.Level
	if err := zapLevel.UnmarshalText([]byte(level)); err != nil {
		return nil, fmt.Errorf("invalid log level %q: %w", level, err)
	}

	cfg := zap.NewProductionConfig()
	cfg.Level = zap.NewAtomicLevelAt(zapLevel)
	cfg.Encoding = encoding

	return cfg.Build()
}
