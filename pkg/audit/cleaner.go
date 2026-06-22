package audit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// RetentionConfig is the retention policy for the audit storage directory.
type RetentionConfig struct {
	Enabled      bool          `mapstructure:"enabled"`
	MaxAge       time.Duration `mapstructure:"max_age"`
	MaxTotalSize int64         `mapstructure:"max_total_size"`
	Interval     time.Duration `mapstructure:"interval"`
}

// DefaultRetentionConfig returns the production-safe defaults (90d / 10 GiB / 24h, enabled).
func DefaultRetentionConfig() RetentionConfig {
	return RetentionConfig{
		Enabled:      true,
		MaxAge:       2160 * time.Hour,
		MaxTotalSize: 10 << 30,
		Interval:     24 * time.Hour,
	}
}

// Validate substitutes documented defaults for non-positive MaxAge, MaxTotalSize, or Interval.
func (c *RetentionConfig) Validate() {
	def := DefaultRetentionConfig()
	if c.MaxAge <= 0 {
		c.MaxAge = def.MaxAge
	}
	if c.MaxTotalSize <= 0 {
		c.MaxTotalSize = def.MaxTotalSize
	}
	if c.Interval <= 0 {
		c.Interval = def.Interval
	}
}

// CurrentFileProvider reports the base name of the audit file currently open
// for writing. Retention MUST NOT delete this file (FR-005).
type CurrentFileProvider interface {
	CurrentFile() string
}

type auditFile struct {
	name string
	date time.Time
	seq  int
	size int64
}

type sweepStats struct {
	filesScanned   int
	filesDeleted   int
	bytesDeleted   int64
	remainingBytes int64
}

// Cleaner runs scheduled retention sweeps over an audit storage directory.
type Cleaner struct {
	dir       string
	cfg       RetentionConfig
	protected CurrentFileProvider
	logger    *zap.Logger
	tracer    trace.Tracer

	// NowFunc returns the current time used for sweep cutoff calculations.
	// Defaults to time.Now().UTC; override in tests for deterministic behaviour.
	NowFunc func() time.Time

	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}

	sweepHook func(ctx context.Context) error

	filesDeleted    metric.Int64Counter
	bytesDeleted    metric.Int64Counter
	retentionErrors metric.Int64Counter
	sweepDuration   metric.Float64Histogram
	storageBytes    metric.Int64Gauge
}

// NewCleaner builds a Cleaner. dir is the audit output directory; protected
// supplies the open-file name to skip; logger is required.
func NewCleaner(dir string, cfg RetentionConfig, protected CurrentFileProvider, logger *zap.Logger) (*Cleaner, error) {
	if dir == "" {
		return nil, errors.New("audit.NewCleaner: dir is required")
	}
	if logger == nil {
		return nil, errors.New("audit.NewCleaner: logger is required")
	}
	if protected == nil {
		return nil, errors.New("audit.NewCleaner: protected CurrentFileProvider is required")
	}

	cfg.Validate()

	c := &Cleaner{
		dir:       dir,
		cfg:       cfg,
		protected: protected,
		logger:    logger,
		tracer:    otel.Tracer(tracerName),
		NowFunc:   func() time.Time { return time.Now().UTC() },
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}

	if err := c.initMetrics(); err != nil {
		return nil, fmt.Errorf("initializing retention metrics: %w", err)
	}

	return c, nil
}

func (c *Cleaner) initMetrics() error {
	meter := otel.Meter(meterName)

	var err error
	c.filesDeleted, err = meter.Int64Counter("audit_files_deleted_total",
		metric.WithDescription("Total audit files deleted by retention sweeps"),
		metric.WithUnit("{file}"))
	if err != nil {
		return err
	}

	c.bytesDeleted, err = meter.Int64Counter("audit_bytes_deleted_total",
		metric.WithDescription("Total audit bytes freed by retention sweeps"),
		metric.WithUnit("By"))
	if err != nil {
		return err
	}

	c.retentionErrors, err = meter.Int64Counter("audit_retention_errors_total",
		metric.WithDescription("Total retention sweep deletion errors"),
		metric.WithUnit("{error}"))
	if err != nil {
		return err
	}

	c.sweepDuration, err = meter.Float64Histogram("audit_retention_sweep_duration_seconds",
		metric.WithDescription("Wall time of retention sweeps"),
		metric.WithUnit("s"))
	if err != nil {
		return err
	}

	c.storageBytes, err = meter.Int64Gauge("audit_storage_bytes",
		metric.WithDescription("Total audit bytes on disk after a sweep"),
		metric.WithUnit("By"))
	if err != nil {
		return err
	}

	return nil
}

// Start launches the background sweep loop. When cfg.Enabled is false the
// loop is not started and the Cleaner becomes a no-op.
func (c *Cleaner) Start(ctx context.Context) {
	if !c.cfg.Enabled {
		c.logger.Info("audit.retention.disabled")
		close(c.done)
		return
	}
	go c.runLoop(ctx)
}

// Stop signals the loop to exit; safe to call once, idempotent.
func (c *Cleaner) Stop() {
	c.stopOnce.Do(func() {
		close(c.stop)
	})
}

// Sweep executes one retention sweep immediately and returns any error.
// Intended for testing and one-shot operational use.
func (c *Cleaner) Sweep(ctx context.Context) error {
	_, err := c.sweep(ctx)
	return err
}

func (c *Cleaner) runLoop(ctx context.Context) {
	defer close(c.done)

	if !c.loopShouldExit(ctx) {
		c.runSweep(ctx)
	}

	ticker := time.NewTicker(c.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-c.stop:
			return
		case <-ticker.C:
			c.runSweep(ctx)
		}
	}
}

func (c *Cleaner) loopShouldExit(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-c.stop:
		return true
	default:
		return false
	}
}

func (c *Cleaner) runSweep(ctx context.Context) {
	start := time.Now()

	var stats sweepStats
	func() {
		defer func() {
			if r := recover(); r != nil {
				c.logger.Error("audit.retention.sweep_panic",
					zap.Any("panic", r),
				)
				c.retentionErrors.Add(ctx, 1)
			}
		}()

		if c.sweepHook != nil {
			if err := c.sweepHook(ctx); err != nil {
				c.logger.Error("audit.retention.sweep_failed", zap.Error(err))
				c.retentionErrors.Add(ctx, 1)
			}
			return
		}

		var sweepErr error
		stats, sweepErr = c.sweep(ctx)
		if sweepErr != nil {
			c.logger.Error("audit.retention.sweep_failed", zap.Error(sweepErr))
			c.retentionErrors.Add(ctx, 1)
		}
	}()

	duration := time.Since(start)

	c.logger.Info("audit.retention.sweep_completed",
		zap.Int("files_scanned", stats.filesScanned),
		zap.Int("files_deleted", stats.filesDeleted),
		zap.Int64("bytes_deleted", stats.bytesDeleted),
		zap.Int64("remaining_bytes", stats.remainingBytes),
		zap.Int64("duration_ms", duration.Milliseconds()),
	)
	c.sweepDuration.Record(ctx, duration.Seconds())
}

// sweep performs one age-then-size retention pass. It emits sweep_started before
// doing any work. The file list from the initial scan is threaded through both
// passes so the directory is read exactly once per sweep.
func (c *Cleaner) sweep(ctx context.Context) (stats sweepStats, err error) {
	ctx, span := c.tracer.Start(ctx, "Cleaner.sweep")
	defer func() {
		span.SetAttributes(
			attribute.Int("files_scanned", stats.filesScanned),
			attribute.Int("files_deleted", stats.filesDeleted),
			attribute.Int64("bytes_deleted", stats.bytesDeleted),
			attribute.Int64("remaining_bytes", stats.remainingBytes),
		)
		span.End()
	}()

	files, total, err := c.listAuditFiles()
	if err != nil {
		return stats, err
	}
	stats.filesScanned = len(files)
	stats.remainingBytes = total

	c.logger.Info("audit.retention.sweep_started",
		zap.Int("files_scanned", len(files)),
	)

	// Age pass: delete files older than MaxAge; keep a surviving list for the size pass.
	cutoff := c.NowFunc().Add(-c.cfg.MaxAge)
	surviving := make([]auditFile, 0, len(files))
	for _, f := range files {
		if f.date.Before(cutoff) {
			if c.deleteAndObserve(ctx, f, "age", &total) {
				stats.filesDeleted++
				stats.bytesDeleted += f.size
				continue
			}
		}
		surviving = append(surviving, f)
	}
	stats.remainingBytes = total

	// Size pass: evict oldest surviving files until usage falls within cap.
	if total > c.cfg.MaxTotalSize {
		sort.Slice(surviving, func(i, j int) bool {
			if !surviving[i].date.Equal(surviving[j].date) {
				return surviving[i].date.Before(surviving[j].date)
			}
			return surviving[i].seq < surviving[j].seq
		})

		protectedName := c.protected.CurrentFile()
		for _, f := range surviving {
			if total <= c.cfg.MaxTotalSize {
				break
			}
			if f.name == protectedName {
				continue
			}
			if c.deleteAndObserve(ctx, f, "size", &total) {
				stats.filesDeleted++
				stats.bytesDeleted += f.size
			}
		}

		if total > c.cfg.MaxTotalSize {
			c.logger.Info("audit.retention.cap_unreachable",
				zap.Int64("remaining_bytes", total),
				zap.Int64("max_total_size", c.cfg.MaxTotalSize),
				zap.String("open_file", protectedName),
			)
		}
	}

	stats.remainingBytes = total
	c.storageBytes.Record(ctx, total)
	return stats, nil
}

func parseAuditFile(name string) (time.Time, int, bool) {
	if !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, fileExtension) {
		return time.Time{}, 0, false
	}

	middle := strings.TrimSuffix(strings.TrimPrefix(name, filePrefix), fileExtension)
	parts := strings.Split(middle, "-")
	if len(parts) != 2 {
		return time.Time{}, 0, false
	}

	dateStr, seqStr := parts[0], parts[1]
	if len(dateStr) != 8 {
		return time.Time{}, 0, false
	}

	date, err := time.Parse("20060102", dateStr)
	if err != nil {
		return time.Time{}, 0, false
	}

	seq, err := strconv.Atoi(seqStr)
	if err != nil || seq < 0 {
		return time.Time{}, 0, false
	}

	return date.UTC(), seq, true
}

func (c *Cleaner) listAuditFiles() ([]auditFile, int64, error) {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return nil, 0, err
	}

	var files []auditFile
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		name := entry.Name()
		date, seq, ok := parseAuditFile(name)
		if !ok {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		size := info.Size()
		files = append(files, auditFile{
			name: name,
			date: date,
			seq:  seq,
			size: size,
		})
		total += size
	}

	return files, total, nil
}

// deleteAndObserve removes one audit file, emitting logs, span events, and metrics.
// Returns true when the file was deleted. On os.Remove failure it logs ERROR,
// increments the error counter, and returns false without panicking.
func (c *Cleaner) deleteAndObserve(ctx context.Context, f auditFile, reason string, remaining *int64) bool {
	if f.name == c.protected.CurrentFile() {
		c.logger.Debug("audit.retention.skipped_open_file", zap.String("file", f.name))
		return false
	}

	path := filepath.Join(c.dir, f.name)
	if err := os.Remove(path); err != nil {
		c.logger.Error("audit.retention.delete_failed",
			zap.String("file", f.name),
			zap.Error(err),
		)
		c.retentionErrors.Add(ctx, 1)
		return false
	}

	*remaining -= f.size
	c.logger.Info("audit.retention.deleted",
		zap.String("file", f.name),
		zap.String("date_partition", f.date.Format("20060102")),
		zap.String("reason", reason),
		zap.Int64("bytes_deleted", f.size),
		zap.Int64("remaining_bytes", *remaining),
	)
	trace.SpanFromContext(ctx).AddEvent("deletion", trace.WithAttributes(
		attribute.String("file", f.name),
		attribute.String("reason", reason),
	))
	c.filesDeleted.Add(ctx, 1, metric.WithAttributes(attribute.String("reason", reason)))
	c.bytesDeleted.Add(ctx, f.size)
	return true
}
