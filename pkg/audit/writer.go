package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

const (
	filePrefix    = "audit-"
	fileExtension = ".jsonl"
	tracerName    = "github.com/bivas/agentkeeper/pkg/audit"
	meterName     = "github.com/bivas/agentkeeper/pkg/audit"
)

// FileWriter implements the Auditor interface using append-only JSON Lines files.
//
// Concurrency contract: Write and WriteBatch are safe for 50+ concurrent
// goroutines. Validation, sanitization, and UUID generation occur lock-free;
// the mutex serializes only the file I/O path (write, fsync, rotation).
// activeWriters tracks in-flight callers for observability.
type FileWriter struct {
	mu       sync.Mutex
	cfg      Config
	logger   *zap.Logger
	file     *os.File
	fileSize int64
	fileDate string
	fileSeq  int
	healthy  bool
	closed   bool
	nowFunc  func() time.Time

	stopFsync chan struct{}

	activeWriters  atomic.Int64
	waitingWriters atomic.Int64

	tracer                 trace.Tracer
	eventsWritten          metric.Int64Counter
	writeDuration          metric.Float64Histogram
	fileSizeGauge          metric.Int64Gauge
	rotationsTotal         metric.Int64Counter
	concurrentWritersGauge metric.Int64Gauge
	writeQueueDepthGauge   metric.Int64Gauge
}

var _ Auditor = (*FileWriter)(nil)
var _ CurrentFileProvider = (*FileWriter)(nil)

func newFileWriter(cfg Config, logger *zap.Logger) (*FileWriter, error) {
	if err := os.MkdirAll(cfg.OutputDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating output dir: %w", err)
	}

	fw := &FileWriter{
		cfg:     cfg,
		logger:  logger,
		tracer:  otel.Tracer(tracerName),
		nowFunc: func() time.Time { return time.Now().UTC() },
	}

	if err := fw.initMetrics(); err != nil {
		return nil, fmt.Errorf("initializing metrics: %w", err)
	}

	if err := fw.openNewFile(); err != nil {
		return nil, fmt.Errorf("opening initial file: %w", err)
	}

	fw.healthy = true

	if !cfg.FsyncPerEvent && cfg.BatchFsyncInterval > 0 {
		fw.stopFsync = make(chan struct{})
		go fw.batchFsyncLoop()
	}

	return fw, nil
}

func (fw *FileWriter) initMetrics() error {
	meter := otel.Meter(meterName)

	var err error
	fw.eventsWritten, err = meter.Int64Counter("audit_events_written_total",
		metric.WithDescription("Total audit events written"),
		metric.WithUnit("{event}"))
	if err != nil {
		return err
	}

	fw.writeDuration, err = meter.Float64Histogram("audit_write_duration_seconds",
		metric.WithDescription("Duration of individual event writes"),
		metric.WithUnit("s"))
	if err != nil {
		return err
	}

	fw.fileSizeGauge, err = meter.Int64Gauge("audit_file_size_bytes",
		metric.WithDescription("Current audit file size in bytes"),
		metric.WithUnit("By"))
	if err != nil {
		return err
	}

	fw.rotationsTotal, err = meter.Int64Counter("audit_file_rotations_total",
		metric.WithDescription("Total number of file rotations"),
		metric.WithUnit("{rotation}"))
	if err != nil {
		return err
	}

	fw.concurrentWritersGauge, err = meter.Int64Gauge("audit_concurrent_writers",
		metric.WithDescription("Number of goroutines currently in the Write path"),
		metric.WithUnit("{goroutine}"))
	if err != nil {
		return err
	}

	fw.writeQueueDepthGauge, err = meter.Int64Gauge("audit_write_queue_depth",
		metric.WithDescription("Number of goroutines waiting to acquire the write lock"),
		metric.WithUnit("{goroutine}"))
	if err != nil {
		return err
	}

	return nil
}

func (fw *FileWriter) openNewFile() error {
	now := fw.nowFunc()
	dateStr := now.Format("20060102")

	if dateStr != fw.fileDate {
		fw.fileDate = dateStr
		fw.fileSeq = 0
	}
	fw.fileSeq++

	name := fmt.Sprintf("%s%s-%04d%s", filePrefix, fw.fileDate, fw.fileSeq, fileExtension)
	path := filepath.Join(fw.cfg.OutputDir, name)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		fw.healthy = false
		return fmt.Errorf("opening audit file %s: %w", name, err)
	}

	fw.file = f

	info, err := f.Stat()
	if err != nil {
		fw.healthy = false
		return fmt.Errorf("stat audit file %s: %w", name, err)
	}
	fw.fileSize = info.Size()

	fw.logger.Info("audit.file.opened", zap.String("file", name))
	return nil
}

func (fw *FileWriter) Write(ctx context.Context, event Event) (WriteResult, error) {
	fw.activeWriters.Add(1)
	defer fw.activeWriters.Add(-1)

	ctx, span := fw.tracer.Start(ctx, "FileWriter.Write")
	defer span.End()

	start := time.Now()
	defer func() {
		fw.writeDuration.Record(ctx, time.Since(start).Seconds())
	}()

	if err := Validate(event); err != nil {
		fw.logger.Warn("audit.event.validation_failed",
			zap.Error(err),
		)
		fw.eventsWritten.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "rejected")))
		return WriteResult{}, err
	}

	event = Sanitize(event, fw.logger)

	event.ID = uuid.New().String()
	event.Timestamp = fw.nowFunc()

	fw.waitingWriters.Add(1)
	fw.mu.Lock()
	fw.waitingWriters.Add(-1)
	defer fw.mu.Unlock()

	if fw.closed {
		return WriteResult{}, ErrWriterUnavailable
	}

	if !fw.healthy {
		if err := fw.tryRecoverIO(); err != nil {
			return WriteResult{}, ErrWriterUnavailable
		}
	}

	fw.concurrentWritersGauge.Record(ctx, fw.activeWriters.Load())
	fw.writeQueueDepthGauge.Record(ctx, fw.waitingWriters.Load())

	if err := fw.rotateDayBoundaryIfNeeded(ctx); err != nil {
		return WriteResult{}, err
	}

	if err := fw.writeEvent(ctx, event); err != nil {
		return WriteResult{}, err
	}

	if err := fw.rotateSizeIfNeeded(ctx); err != nil {
		return WriteResult{}, err
	}

	span.SetAttributes(attribute.String("event.id", event.ID))
	fw.logger.Info("audit.event.written",
		zap.String("id", event.ID),
		zap.String("file", filepath.Base(fw.file.Name())),
	)
	fw.eventsWritten.Add(ctx, 1, metric.WithAttributes(attribute.String("status", "accepted")))

	return WriteResult{ID: event.ID, Timestamp: event.Timestamp}, nil
}

func (fw *FileWriter) writeEvent(ctx context.Context, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		fw.logger.Error("audit.writer.error", zap.Error(err))
		return fmt.Errorf("encoding event: %w", err)
	}

	data = append(data, '\n')

	n, err := fw.file.Write(data)
	if err != nil {
		fw.healthy = false
		fw.logger.Error("audit.writer.error",
			zap.Error(err),
			zap.String("file", filepath.Base(fw.file.Name())),
		)
		return fmt.Errorf("writing event: %w", err)
	}
	fw.fileSize += int64(n)
	fw.fileSizeGauge.Record(ctx, fw.fileSize)

	if fw.cfg.FsyncPerEvent {
		if err := fw.file.Sync(); err != nil {
			fw.healthy = false
			fw.logger.Error("audit.writer.error",
				zap.String("op", "fsync"),
				zap.Error(err),
			)
			return fmt.Errorf("fsync: %w", err)
		}
	}

	return nil
}

func (fw *FileWriter) rotateDayBoundaryIfNeeded(ctx context.Context) error {
	if !fw.cfg.RotateDayBoundary {
		return nil
	}

	today := fw.nowFunc().Format("20060102")
	if today == fw.fileDate {
		return nil
	}

	return fw.rotate(ctx, "day_boundary")
}

func (fw *FileWriter) rotateSizeIfNeeded(ctx context.Context) error {
	if fw.cfg.MaxFileSize <= 0 {
		return nil
	}

	if fw.fileSize < fw.cfg.MaxFileSize {
		return nil
	}

	return fw.rotate(ctx, "size_exceeded")
}

func (fw *FileWriter) rotate(ctx context.Context, reason string) error {
	oldName := filepath.Base(fw.file.Name())

	if err := fw.file.Sync(); err != nil {
		fw.logger.Error("audit.rotation.sync_error", zap.Error(err))
	}
	if err := fw.file.Close(); err != nil {
		fw.logger.Error("audit.rotation.close_error", zap.Error(err), zap.String("file", oldName))
	}

	if err := fw.openNewFile(); err != nil {
		fw.healthy = false
		return fmt.Errorf("rotation failed: %w", err)
	}

	fw.logger.Info("audit.file.rotated",
		zap.String("reason", reason),
		zap.String("old_file", oldName),
		zap.String("new_file", filepath.Base(fw.file.Name())),
	)
	fw.rotationsTotal.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))

	return nil
}

// WriteBatch writes up to 1000 events, returning per-index acceptance and errors.
func (fw *FileWriter) WriteBatch(ctx context.Context, events []Event) ([]BatchResult, error) {
	ctx, span := fw.tracer.Start(ctx, "FileWriter.WriteBatch",
		trace.WithAttributes(attribute.Int("batch.size", len(events))))
	defer span.End()

	if len(events) > 1000 {
		return nil, ErrBatchTooLarge
	}

	results := make([]BatchResult, len(events))

	for i, event := range events {
		results[i].Index = i

		wr, err := fw.Write(ctx, event)
		if err != nil {
			results[i].Accepted = false
			results[i].Error = err
		} else {
			results[i].Accepted = true
			results[i].ID = wr.ID
			results[i].Timestamp = wr.Timestamp
		}
	}

	return results, nil
}

// CurrentFile returns the base name of the file currently open for writing,
// or "" if none. Safe for concurrent use.
func (fw *FileWriter) CurrentFile() string {
	fw.mu.Lock()
	defer fw.mu.Unlock()
	if fw.closed || fw.file == nil {
		return ""
	}
	return filepath.Base(fw.file.Name())
}

// ActiveWriters returns the current number of goroutines in the Write path.
func (fw *FileWriter) ActiveWriters() int64 {
	return fw.activeWriters.Load()
}

// Health reports whether the writer is ready and the active file metadata.
func (fw *FileWriter) Health() HealthStatus {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	status := HealthStatus{
		Healthy:     fw.healthy && !fw.closed,
		WriterReady: fw.healthy && !fw.closed,
	}

	if fw.file != nil {
		status.CurrentFile = filepath.Base(fw.file.Name())
		status.FileSizeBytes = fw.fileSize
	}

	return status
}

// tryRecoverIO attempts to re-open a new audit file after a transient I/O error.
// Must be called with fw.mu held.
func (fw *FileWriter) tryRecoverIO() error {
	fw.logger.Info("audit.writer.recovery_attempt")
	if fw.file != nil {
		_ = fw.file.Close()
	}
	if err := fw.openNewFile(); err != nil {
		fw.logger.Error("audit.writer.recovery_failed", zap.Error(err))
		return err
	}
	fw.healthy = true
	fw.logger.Info("audit.writer.recovery_succeeded")
	return nil
}

func (fw *FileWriter) batchFsyncLoop() {
	ticker := time.NewTicker(fw.cfg.BatchFsyncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-fw.stopFsync:
			return
		case <-ticker.C:
			fw.mu.Lock()
			if fw.closed || fw.file == nil {
				fw.mu.Unlock()
				return
			}
			if err := fw.file.Sync(); err != nil {
				fw.logger.Error("audit.batch_fsync.error", zap.Error(err))
			}
			fw.mu.Unlock()
		}
	}
}

// Close flushes and closes the active audit file; idempotent when already closed.
func (fw *FileWriter) Close(_ context.Context) error {
	if fw.stopFsync != nil {
		close(fw.stopFsync)
	}

	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.closed {
		return nil
	}
	fw.closed = true
	fw.healthy = false

	if fw.file != nil {
		if err := fw.file.Sync(); err != nil {
			fw.logger.Error("audit.writer.error",
				zap.String("op", "final_sync"),
				zap.Error(err),
			)
		}
		if err := fw.file.Close(); err != nil {
			fw.logger.Error("audit.writer.error",
				zap.String("op", "close"),
				zap.Error(err),
			)
			return fmt.Errorf("closing audit file: %w", err)
		}
		fw.logger.Info("audit.writer.closed",
			zap.String("file", filepath.Base(fw.file.Name())),
		)
	}

	return nil
}
