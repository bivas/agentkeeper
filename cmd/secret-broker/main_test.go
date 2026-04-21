package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/openbao"
)

// fakeFullAuditor is a minimal audit.Auditor that counts Close calls.
// It lives alongside shutdown_test.go's fakeAuditor (which only exposes
// Close and is used to exercise shutdownAll) because tests in this file
// need to be a drop-in for audit.NewFileAuditor's return value, so they
// must satisfy the full audit.Auditor interface (Write, WriteBatch,
// Close, Health). Close uses atomic increments so a misbehaving
// double-close in main.go is caught deterministically even if parallel
// goroutines ever share the auditor.
type fakeFullAuditor struct {
	closeCalls int32
	closeErr   error
}

func (f *fakeFullAuditor) Write(_ context.Context, _ audit.Event) (audit.WriteResult, error) {
	return audit.WriteResult{}, nil
}

func (f *fakeFullAuditor) WriteBatch(_ context.Context, _ []audit.Event) ([]audit.BatchResult, error) {
	return nil, nil
}

func (f *fakeFullAuditor) Close(_ context.Context) error {
	atomic.AddInt32(&f.closeCalls, 1)
	return f.closeErr
}

func (f *fakeFullAuditor) Health() audit.HealthStatus {
	return audit.HealthStatus{}
}

// writeOpenBaoProviderConfig writes a minimal YAML config that selects
// the openbao provider and disables OTel + MCP-only fields so loadConfig
// and setupOTel both return cleanly and run() reaches the provider
// switch. The audit.output_dir is pointed at a tmp directory even
// though the auditor is injected, because setDefaults() still writes
// the production path otherwise.
func writeOpenBaoProviderConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	yaml := "provider:\n" +
		"  type: openbao\n" +
		"otel:\n" +
		"  enabled: false\n" +
		"audit:\n" +
		"  output_dir: " + filepath.Join(dir, "audit") + "\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(yaml), 0o644))
	return cfgPath
}

// TestRun_OpenBaoProviderError_ClosesAuditorExactlyOnce asserts that
// when openbao.NewProvider returns an error during early startup, the
// previously-constructed auditor's Close is invoked exactly once by
// the startupClosers deferred unwind — never zero times (resource
// leak) and never twice (a persistent defer firing alongside the
// unwind loop). This is the regression guard for T165's refactor: the
// early-startup failure path now routes every constructed resource
// through startupClosers instead of ad-hoc defers, so the invariant
// we have to protect is that exactly one close happens per resource
// per failure. (L1 / R5 / T166)
func TestRun_OpenBaoProviderError_ClosesAuditorExactlyOnce(t *testing.T) {
	fakeAud := &fakeFullAuditor{}

	origAuditor := newFileAuditor
	origProvider := openbaoNewProvider
	t.Cleanup(func() {
		newFileAuditor = origAuditor
		openbaoNewProvider = origProvider
	})

	newFileAuditor = func(_ audit.Config, _ *zap.Logger) (audit.Auditor, error) {
		return fakeAud, nil
	}

	providerErr := errors.New("injected openbao failure")
	openbaoNewProvider = func(_ openbao.Config, _ ...openbao.Option) (*openbao.Provider, error) {
		return nil, providerErr
	}

	cfgPath := writeOpenBaoProviderConfig(t)

	err := run(cfgPath, "http", "")

	require.Error(t, err, "run() must propagate the provider construction failure")
	assert.ErrorIs(t, err, providerErr, "run() must wrap, not swallow, the injected provider error")

	assert.EqualValues(t, 1, atomic.LoadInt32(&fakeAud.closeCalls),
		"auditor.Close must be invoked exactly once: zero means the early-startup unwind leaked it, two means a persistent defer double-closed it")
}
