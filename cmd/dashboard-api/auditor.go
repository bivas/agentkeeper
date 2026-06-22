package main

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// startupAuditorCloseTimeout bounds the file-sink Close on the early
// HTTP-sink failure path in newAuditor so a wedged fsync doesn't stall
// startup. Mirrors cmd/session-manager/main.go and cmd/client-admin/main.go.
const startupAuditorCloseTimeout = 5 * time.Second

// newAuditor constructs the runtime auditor per audit-http-sink.md §5
// (010-kind-up-dev). Returns the file auditor alone when auditor.base_url
// is empty (FR-061 — file-only mode preserved); when non-empty wraps
// [file, http] in a MultiAuditor.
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
