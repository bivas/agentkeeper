package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// fakeAuditor records Close invocations and returns a configurable error.
type fakeAuditor struct {
	calls int32
	err   error
}

func (f *fakeAuditor) Close(_ context.Context) error {
	atomic.AddInt32(&f.calls, 1)
	return f.err
}

// fakeEmitter records Stop invocations and returns a configurable error.
type fakeEmitter struct {
	calls int32
	err   error
}

func (f *fakeEmitter) Stop(_ context.Context) error {
	atomic.AddInt32(&f.calls, 1)
	return f.err
}

func TestShutdownAll_AllNilReturnsNil(t *testing.T) {
	t.Parallel()

	err := shutdownAll(context.Background(), nil, nil, nil)
	assert.NoError(t, err)
}

func TestShutdownAll_HappyPathAllSucceed(t *testing.T) {
	t.Parallel()

	auditor := &fakeAuditor{}
	emitter := &fakeEmitter{}
	otel := &OTelResult{Shutdown: func(context.Context) error { return nil }}

	err := shutdownAll(context.Background(), auditor, emitter, otel)

	require.NoError(t, err)
	assert.EqualValues(t, 1, atomic.LoadInt32(&auditor.calls), "auditor.Close should run exactly once")
	assert.EqualValues(t, 1, atomic.LoadInt32(&emitter.calls), "emitter.Stop should run exactly once")
}

func TestShutdownAll_AggregatesMultipleErrors(t *testing.T) {
	t.Parallel()

	auditErr := errors.New("audit boom")
	emitErr := errors.New("emit boom")
	otelErr := errors.New("otel boom")

	auditor := &fakeAuditor{err: auditErr}
	emitter := &fakeEmitter{err: emitErr}
	otelShutdownCalls := 0
	otel := &OTelResult{Shutdown: func(context.Context) error {
		otelShutdownCalls++
		return otelErr
	}}

	err := shutdownAll(context.Background(), auditor, emitter, otel)

	require.Error(t, err)
	assert.ErrorIs(t, err, auditErr, "auditor error must be reachable via errors.Is")
	assert.ErrorIs(t, err, emitErr, "emitter error must be reachable via errors.Is")
	assert.ErrorIs(t, err, otelErr, "otel error must be reachable via errors.Is")
	assert.EqualValues(t, 1, atomic.LoadInt32(&auditor.calls))
	assert.EqualValues(t, 1, atomic.LoadInt32(&emitter.calls))
	assert.Equal(t, 1, otelShutdownCalls)
}

func TestShutdownAll_ContinuesAfterEmitterFailure(t *testing.T) {
	t.Parallel()

	auditor := &fakeAuditor{}
	emitter := &fakeEmitter{err: errors.New("emit failed")}
	otelCalled := false
	otel := &OTelResult{Shutdown: func(context.Context) error {
		otelCalled = true
		return nil
	}}

	err := shutdownAll(context.Background(), auditor, emitter, otel)

	require.Error(t, err)
	assert.EqualValues(t, 1, atomic.LoadInt32(&auditor.calls),
		"auditor.Close must still run when emitter.Stop failed")
	assert.True(t, otelCalled, "otel.Shutdown must still run when earlier steps failed")
}

func TestShutdownAll_NilOTelResultSkipped(t *testing.T) {
	t.Parallel()

	auditor := &fakeAuditor{}
	emitter := &fakeEmitter{}

	err := shutdownAll(context.Background(), auditor, emitter, nil)

	require.NoError(t, err)
	assert.EqualValues(t, 1, atomic.LoadInt32(&auditor.calls))
	assert.EqualValues(t, 1, atomic.LoadInt32(&emitter.calls))
}

func TestShutdownAll_NilShutdownFuncSkipped(t *testing.T) {
	t.Parallel()

	auditor := &fakeAuditor{}
	emitter := &fakeEmitter{}
	otel := &OTelResult{Shutdown: nil}

	err := shutdownAll(context.Background(), auditor, emitter, otel)

	require.NoError(t, err)
	assert.EqualValues(t, 1, atomic.LoadInt32(&auditor.calls))
	assert.EqualValues(t, 1, atomic.LoadInt32(&emitter.calls))
}

func TestShutdownAll_PropagatesContextToClosers(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var seenCtx atomic.Value
	auditor := &stubAuditorCloser{fn: func(c context.Context) error {
		seenCtx.Store(c.Err())
		return nil
	}}
	emitter := &stubEmitterStopper{fn: func(_ context.Context) error { return nil }}

	err := shutdownAll(ctx, auditor, emitter, nil)
	require.NoError(t, err)
	assert.ErrorIs(t, seenCtx.Load().(error), context.Canceled,
		"auditor should observe the cancelled parent context")
}

type stubAuditorCloser struct{ fn func(context.Context) error }

func (s *stubAuditorCloser) Close(ctx context.Context) error { return s.fn(ctx) }

type stubEmitterStopper struct{ fn func(context.Context) error }

func (s *stubEmitterStopper) Stop(ctx context.Context) error { return s.fn(ctx) }

func TestAdaptEmitter_NilEmitterReturnsNoopStopper(t *testing.T) {
	t.Parallel()

	stopper := adaptEmitter(nil)
	require.NotNil(t, stopper)

	err := stopper.Stop(context.Background())
	assert.NoError(t, err)
}

func TestLogShutdownResult_HappyPath(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)

	logShutdownResult(logger, "HTTP", nil, nil)

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, zapcore.InfoLevel, entries[0].Level)
	assert.Contains(t, entries[0].Message, "shutdown complete")
}

func TestLogShutdownResult_ServerErrorOnly(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)
	serverErr := errors.New("listen failed")

	logShutdownResult(logger, "HTTP", serverErr, nil)

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, zapcore.ErrorLevel, entries[0].Level)
	assert.Contains(t, entries[0].Message, "shutdown after server error")
}

func TestLogShutdownResult_CleanupErrorOnly(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)
	cleanupErr := errors.New("auditor close failed")

	logShutdownResult(logger, "MCP", nil, cleanupErr)

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, zapcore.ErrorLevel, entries[0].Level)
	assert.Contains(t, entries[0].Message, "cleanup reported errors")
}

func TestLogShutdownResult_BothErrors(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.InfoLevel)
	logger := zap.New(core)
	serverErr := errors.New("listen failed")
	cleanupErr := errors.New("otel shutdown failed")

	logShutdownResult(logger, "HTTP", serverErr, cleanupErr)

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, zapcore.ErrorLevel, entries[0].Level)
	assert.Contains(t, entries[0].Message, "multiple errors")
}

// TestShutdownAll_RespectsBoundedDeadline asserts that when shutdownAll is
// handed a short deadline, it returns before the deadline is wildly
// overrun. The fake closers here complete fast, so this primarily guards
// against accidental goroutine leaks or missing context plumbing.
func TestShutdownAll_RespectsBoundedDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	auditor := &fakeAuditor{}
	emitter := &fakeEmitter{}
	otel := &OTelResult{Shutdown: func(context.Context) error { return nil }}

	start := time.Now()
	err := shutdownAll(ctx, auditor, emitter, otel)
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Less(t, elapsed, 500*time.Millisecond,
		"shutdownAll should return promptly when closers are fast")
}
