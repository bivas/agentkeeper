package main

import (
	"context"
	"errors"
	"fmt"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/broker/service"
)

// AuditorCloser is the minimal interface shutdownAll needs to drain an
// auditor. pkg/audit.Auditor satisfies it directly; fakes in tests can
// implement only Close(ctx).
type AuditorCloser interface {
	Close(ctx context.Context) error
}

// closerFunc adapts a `func() error` into an io.Closer so the
// early-startup cleanup slice in run() (L1 / R5 / T165) can hold
// heterogeneous resources whose raw Close signatures differ from the
// standard io.Closer contract — notably pkg/audit.Auditor.Close,
// which takes a context.Context. Callers wrap context-aware Close
// functions with a bounded background deadline since the deferred
// unwind has no live request context to propagate.
type closerFunc func() error

// Close invokes the wrapped function. Returning any error it produces.
func (f closerFunc) Close() error { return f() }

// EmitterStopper is the minimal interface shutdownAll needs to stop the
// audit emitter. The concrete *service.AuditEmitter.Stop() is blocking
// and context-unaware, so adaptEmitter wraps it behind this interface to
// honor the bounded context shutdownAll is given.
type EmitterStopper interface {
	Stop(ctx context.Context) error
}

type emitterStopFunc func(ctx context.Context) error

func (f emitterStopFunc) Stop(ctx context.Context) error { return f(ctx) }

// adaptEmitter wraps a *service.AuditEmitter into an EmitterStopper that
// respects the caller's deadline. The underlying Stop() is blocking, so
// we run it in a goroutine and race against ctx.Done(); on deadline the
// goroutine is abandoned (it will finish once the buffered work drains
// or the process exits) and we return ctx.Err() wrapped for diagnosis.
func adaptEmitter(e *service.AuditEmitter) EmitterStopper {
	if e == nil {
		return emitterStopFunc(func(context.Context) error { return nil })
	}
	return emitterStopFunc(func(ctx context.Context) error {
		done := make(chan struct{})
		go func() {
			e.Stop()
			close(done)
		}()
		select {
		case <-done:
			return nil
		case <-ctx.Done():
			return fmt.Errorf("audit emitter stop: %w", ctx.Err())
		}
	})
}

// shutdownAll runs the three-step cleanup (emitter stop, auditor close,
// OTel shutdown) sequentially against the supplied bounded context. nil
// closers are skipped. Each sub-call tolerates its own ctx-deadline
// failure without aborting the other two; every error is aggregated via
// errors.Join so operators see the complete picture — not only the last
// failure.
func shutdownAll(ctx context.Context, auditor AuditorCloser, emitter EmitterStopper, otelResult *OTelResult) error {
	var errs []error

	if emitter != nil {
		if err := emitter.Stop(ctx); err != nil {
			errs = append(errs, fmt.Errorf("audit emitter stop: %w", err))
		}
	}

	if auditor != nil {
		if err := auditor.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("auditor close: %w", err))
		}
	}

	if otelResult != nil && otelResult.Shutdown != nil {
		if err := otelResult.Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("otel shutdown: %w", err))
		}
	}

	return errors.Join(errs...)
}

// logShutdownResult emits a single structured log line summarizing the
// outcome of a run function's exit. It merges the originating server
// error (if any) with the aggregated cleanup error so a single log entry
// captures everything operators need to diagnose a shutdown.
func logShutdownResult(logger *zap.Logger, phase string, originating error, shutdownErr error) {
	switch {
	case originating == nil && shutdownErr == nil:
		logger.Info(phase + " shutdown complete")
	case originating != nil && shutdownErr == nil:
		logger.Error(phase+" shutdown after server error",
			zap.NamedError("server_error", originating),
		)
	case originating == nil && shutdownErr != nil:
		logger.Error(phase+" cleanup reported errors",
			zap.NamedError("cleanup_error", shutdownErr),
		)
	default:
		logger.Error(phase+" shutdown with multiple errors",
			zap.NamedError("server_error", originating),
			zap.NamedError("cleanup_error", shutdownErr),
		)
	}
}
