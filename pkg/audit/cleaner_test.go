package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type fakeCurrentFile struct {
	name string
}

func (f fakeCurrentFile) CurrentFile() string {
	return f.name
}

func counterTotal(t *testing.T, reader interface {
	Collect(context.Context, *metricdata.ResourceMetrics) error
}, metricName string) int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != metricName {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			var total int64
			for _, dp := range sum.DataPoints {
				total += dp.Value
			}
			return total
		}
	}
	return 0
}

// T005: parseAuditFile accepts valid audit-YYYYMMDD-NNNN.jsonl names and rejects others.
func TestParseAuditFile(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		wantDate time.Time
		wantSeq  int
		wantOK   bool
	}{
		{
			name:     "valid",
			filename: "audit-20260115-0042.jsonl",
			wantDate: time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
			wantSeq:  42,
			wantOK:   true,
		},
		{
			name:     "valid single digit seq",
			filename: "audit-20251231-1.jsonl",
			wantDate: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
			wantSeq:  1,
			wantOK:   true,
		},
		{
			name:     "wrong prefix",
			filename: "log-20260115-0001.jsonl",
			wantOK:   false,
		},
		{
			name:     "wrong extension",
			filename: "audit-20260115-0001.log",
			wantOK:   false,
		},
		{
			name:     "missing sequence",
			filename: "audit-20260115.jsonl",
			wantOK:   false,
		},
		{
			name:     "invalid date month",
			filename: "audit-20261301-0001.jsonl",
			wantOK:   false,
		},
		{
			name:     "invalid date day",
			filename: "audit-20260230-0001.jsonl",
			wantOK:   false,
		},
		{
			name:     "non-numeric date",
			filename: "audit-2026011X-0001.jsonl",
			wantOK:   false,
		},
		{
			name:     "non-numeric sequence",
			filename: "audit-20260115-ABCD.jsonl",
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, seq, ok := parseAuditFile(tt.filename)
			assert.Equal(t, tt.wantOK, ok)
			if tt.wantOK {
				assert.Equal(t, tt.wantDate, date)
				assert.Equal(t, tt.wantSeq, seq)
			}
		})
	}
}

// T007: deleteAndObserve logs deletions, increments metrics, and continues on remove errors.
func TestDeleteAndObserve(t *testing.T) {
	t.Run("success logs all fields and increments counters", func(t *testing.T) {
		dir := t.TempDir()
		const name = "audit-20250101-0001.jsonl"
		content := []byte("audit event line\n")
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))

		reader := installManualReader(t)
		core, logs := observer.New(zapcore.InfoLevel)
		c, err := NewCleaner(dir, DefaultRetentionConfig(), fakeCurrentFile{}, zap.New(core))
		require.NoError(t, err)

		remaining := int64(len(content))
		deleted := c.deleteAndObserve(context.Background(), auditFile{
			name: name,
			date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			seq:  1,
			size: int64(len(content)),
		}, "age", &remaining)
		require.True(t, deleted)
		assert.Equal(t, int64(0), remaining)
		_, err = os.Stat(filepath.Join(dir, name))
		assert.True(t, os.IsNotExist(err))

		require.Equal(t, 1, logs.FilterMessage("audit.retention.deleted").Len())
		entry := logs.FilterMessage("audit.retention.deleted").All()[0]
		assert.Equal(t, name, entry.ContextMap()["file"])
		assert.Equal(t, "20250101", entry.ContextMap()["date_partition"])
		assert.Equal(t, "age", entry.ContextMap()["reason"])
		assert.EqualValues(t, len(content), entry.ContextMap()["bytes_deleted"])
		assert.EqualValues(t, 0, entry.ContextMap()["remaining_bytes"])

		assert.Equal(t, int64(1), counterValue(t, reader, "audit_files_deleted_total", "reason", "age"))
		assert.Equal(t, int64(len(content)), counterTotal(t, reader, "audit_bytes_deleted_total"))
	})

	t.Run("skips protected open file", func(t *testing.T) {
		dir := t.TempDir()
		const name = "audit-20250101-0001.jsonl"
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))

		core, logs := observer.New(zapcore.DebugLevel)
		c, err := NewCleaner(dir, DefaultRetentionConfig(), fakeCurrentFile{name: name}, zap.New(core))
		require.NoError(t, err)

		remaining := int64(1)
		deleted := c.deleteAndObserve(context.Background(), auditFile{
			name: name,
			date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			seq:  1,
			size: 1,
		}, "size", &remaining)
		assert.False(t, deleted)
		assert.Equal(t, int64(1), remaining)
		_, err = os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, 1, logs.FilterMessage("audit.retention.skipped_open_file").Len())
	})

	t.Run("remove error logs ERROR and increments error counter without panic", func(t *testing.T) {
		dir := t.TempDir()
		const name = "audit-20250101-0002.jsonl"
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644))
		require.NoError(t, os.Chmod(dir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

		reader := installManualReader(t)
		core, logs := observer.New(zapcore.ErrorLevel)
		c, err := NewCleaner(dir, DefaultRetentionConfig(), fakeCurrentFile{}, zap.New(core))
		require.NoError(t, err)

		remaining := int64(1)
		assert.NotPanics(t, func() {
			deleted := c.deleteAndObserve(context.Background(), auditFile{
				name: name,
				date: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				seq:  2,
				size: 1,
			}, "age", &remaining)
			assert.False(t, deleted)
		})
		assert.Equal(t, int64(1), remaining)

		require.Equal(t, 1, logs.FilterMessage("audit.retention.delete_failed").Len())
		entry := logs.FilterMessage("audit.retention.delete_failed").All()[0]
		assert.Equal(t, name, entry.ContextMap()["file"])
		assert.NotEmpty(t, entry.ContextMap()["error"])
		assert.Equal(t, int64(1), counterTotal(t, reader, "audit_retention_errors_total"))
	})
}

func auditFileName(date time.Time, seq int) string {
	return fmt.Sprintf("audit-%s-%04d.jsonl", date.Format("20060102"), seq)
}

func writeAuditFileOfSize(t *testing.T, dir, name string, size int) {
	t.Helper()
	content := make([]byte, size)
	for i := range content {
		content[i] = 'x'
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
}

func newAgeTestCleaner(t *testing.T, dir string, maxAge time.Duration, protected CurrentFileProvider, now time.Time) (*Cleaner, *observer.ObservedLogs, sdkmetric.Reader) {
	t.Helper()
	reader := installManualReader(t)
	core, logs := observer.New(zapcore.InfoLevel)
	cfg := RetentionConfig{
		Enabled:      true,
		MaxAge:       maxAge,
		MaxTotalSize: 10 << 30,
	}
	c, err := NewCleaner(dir, cfg, protected, zap.New(core))
	require.NoError(t, err)
	c.NowFunc = now.UTC
	return c, logs, reader
}

// T011: age pass deletes files whose date partition is older than MaxAge.
func TestAgePass_DeletesFilesOlderThanMaxAge(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour

	oldName := auditFileName(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 1)
	recentName := auditFileName(time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), 1)
	const oldSize, recentSize = 100, 200
	writeAuditFileOfSize(t, dir, oldName, oldSize)
	writeAuditFileOfSize(t, dir, recentName, recentSize)

	c, logs, reader := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, oldName))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, recentName))
	require.NoError(t, err)

	require.Equal(t, 1, logs.FilterMessage("audit.retention.deleted").Len())
	entry := logs.FilterMessage("audit.retention.deleted").All()[0]
	assert.Equal(t, oldName, entry.ContextMap()["file"])
	assert.Equal(t, "20260501", entry.ContextMap()["date_partition"])
	assert.Equal(t, "age", entry.ContextMap()["reason"])
	assert.EqualValues(t, oldSize, entry.ContextMap()["bytes_deleted"])
	assert.EqualValues(t, recentSize, entry.ContextMap()["remaining_bytes"])

	assert.Equal(t, int64(1), counterValue(t, reader, "audit_files_deleted_total", "reason", "age"))
	assert.Equal(t, int64(oldSize), counterTotal(t, reader, "audit_bytes_deleted_total"))
}

func TestAgePass_NoDeletionsWhenAllWithinLimit(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour

	names := []string{
		auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1),
		auditFileName(time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 2),
	}
	for _, name := range names {
		writeAuditFileOfSize(t, dir, name, 64)
	}

	c, logs, reader := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	for _, name := range names {
		_, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err, "file %s should be retained", name)
	}
	assert.Equal(t, 0, logs.FilterMessage("audit.retention.deleted").Len())
	assert.Equal(t, int64(0), counterValue(t, reader, "audit_files_deleted_total", "reason", "age"))
}

func TestAgePass_MixedAgesDeletesOnlyOld(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour

	oldNames := []string{
		auditFileName(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), 1),
		auditFileName(time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC), 1),
	}
	recentNames := []string{
		auditFileName(time.Date(2026, 5, 25, 0, 0, 0, 0, time.UTC), 1),
		auditFileName(time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC), 2),
	}
	var recentBytes int64
	for _, name := range oldNames {
		writeAuditFileOfSize(t, dir, name, 50)
	}
	for _, name := range recentNames {
		writeAuditFileOfSize(t, dir, name, 75)
		recentBytes += 75
	}

	c, logs, _ := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	for _, name := range oldNames {
		_, err := os.Stat(filepath.Join(dir, name))
		assert.True(t, os.IsNotExist(err), "old file %s should be deleted", name)
	}
	for _, name := range recentNames {
		_, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err, "recent file %s should be retained", name)
	}

	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, len(oldNames))
	for _, entry := range deleted {
		assert.Equal(t, "age", entry.ContextMap()["reason"])
	}
	last := deleted[len(deleted)-1]
	assert.EqualValues(t, recentBytes, last.ContextMap()["remaining_bytes"])
}

func TestAgePass_ProtectedFileNeverDeletedEvenIfOld(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour

	protectedName := auditFileName(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	otherOldName := auditFileName(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFileOfSize(t, dir, protectedName, 128)
	writeAuditFileOfSize(t, dir, otherOldName, 64)

	c, logs, _ := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{name: protectedName}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, protectedName))
	require.NoError(t, err, "protected open file must survive age pass")
	_, err = os.Stat(filepath.Join(dir, otherOldName))
	assert.True(t, os.IsNotExist(err))

	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, 1)
	assert.Equal(t, otherOldName, deleted[0].ContextMap()["file"])
}

func newSizeTestCleaner(t *testing.T, dir string, maxTotalSize int64, maxAge time.Duration, protected CurrentFileProvider, now time.Time) (*Cleaner, *observer.ObservedLogs, sdkmetric.Reader) {
	t.Helper()
	reader := installManualReader(t)
	core, logs := observer.New(zapcore.InfoLevel)
	cfg := RetentionConfig{
		Enabled:      true,
		MaxAge:       maxAge,
		MaxTotalSize: maxTotalSize,
	}
	c, err := NewCleaner(dir, cfg, protected, zap.New(core))
	require.NoError(t, err)
	c.NowFunc = now.UTC
	return c, logs, reader
}

// T014: size pass evicts oldest files first when total exceeds MaxTotalSize.
func TestSizePass_OldestFirstEvictionUntilUnderCap(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 365 * 24 * time.Hour
	const fileSize = 80
	const maxCap = int64(100)

	oldestSameDate := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1)
	newerSameDate := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 2)
	newest := auditFileName(time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFileOfSize(t, dir, oldestSameDate, fileSize)
	writeAuditFileOfSize(t, dir, newerSameDate, fileSize)
	writeAuditFileOfSize(t, dir, newest, fileSize)

	c, logs, reader := newSizeTestCleaner(t, dir, maxCap, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, oldestSameDate))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, newerSameDate))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(dir, newest))
	require.NoError(t, err)

	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, 2)
	assert.Equal(t, "size", deleted[0].ContextMap()["reason"])
	assert.Equal(t, oldestSameDate, deleted[0].ContextMap()["file"])
	assert.Equal(t, "size", deleted[1].ContextMap()["reason"])
	assert.Equal(t, newerSameDate, deleted[1].ContextMap()["file"])
	assert.EqualValues(t, fileSize, deleted[1].ContextMap()["remaining_bytes"])

	assert.Equal(t, int64(2), counterValue(t, reader, "audit_files_deleted_total", "reason", "size"))
}

func TestSizePass_NoDeletionsWhenUnderCap(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 365 * 24 * time.Hour
	const maxCap = int64(500)

	names := []string{
		auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1),
		auditFileName(time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), 1),
	}
	for _, name := range names {
		writeAuditFileOfSize(t, dir, name, 64)
	}

	c, logs, reader := newSizeTestCleaner(t, dir, maxCap, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	for _, name := range names {
		_, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err, "file %s should be retained", name)
	}
	assert.Equal(t, 0, logs.FilterMessage("audit.retention.deleted").Len())
	assert.Equal(t, int64(0), counterValue(t, reader, "audit_files_deleted_total", "reason", "size"))
}

func TestSizePass_AgeThenSizeCombinedSweep(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour
	const maxCap = int64(250)

	oldName := auditFileName(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 1)
	midName := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1)
	newName := auditFileName(time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFileOfSize(t, dir, oldName, 100)
	writeAuditFileOfSize(t, dir, midName, 150)
	writeAuditFileOfSize(t, dir, newName, 150)

	c, logs, _ := newSizeTestCleaner(t, dir, maxCap, maxAge, fakeCurrentFile{}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, oldName))
	assert.True(t, os.IsNotExist(err), "age pass should delete old file")
	_, err = os.Stat(filepath.Join(dir, midName))
	assert.True(t, os.IsNotExist(err), "size pass should delete oldest remaining file")
	_, err = os.Stat(filepath.Join(dir, newName))
	require.NoError(t, err, "newest file should survive")

	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, 2)
	assert.Equal(t, "age", deleted[0].ContextMap()["reason"])
	assert.Equal(t, oldName, deleted[0].ContextMap()["file"])
	assert.Equal(t, "size", deleted[1].ContextMap()["reason"])
	assert.Equal(t, midName, deleted[1].ContextMap()["file"])
}

func TestSizePass_UnreachableCapKeepsOpenFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 365 * 24 * time.Hour
	const maxCap = int64(100)
	const openSize, safeSize = 200, 50

	protectedName := auditFileName(now, 1)
	safeName := auditFileName(now.AddDate(0, 0, -1), 1)
	writeAuditFileOfSize(t, dir, protectedName, openSize)
	writeAuditFileOfSize(t, dir, safeName, safeSize)

	c, logs, _ := newSizeTestCleaner(t, dir, maxCap, maxAge, fakeCurrentFile{name: protectedName}, now)
	_, err := c.sweep(context.Background())
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, protectedName))
	require.NoError(t, err, "open file must be kept even when it alone exceeds cap")
	_, err = os.Stat(filepath.Join(dir, safeName))
	assert.True(t, os.IsNotExist(err), "safe file should be deleted to reduce usage")

	require.Equal(t, 1, logs.FilterMessage("audit.retention.cap_unreachable").Len())
	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, 1)
	assert.Equal(t, "size", deleted[0].ContextMap()["reason"])
	assert.Equal(t, safeName, deleted[0].ContextMap()["file"])
}

func newSchedulingCleaner(t *testing.T, dir string, interval time.Duration) (*Cleaner, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zapcore.InfoLevel)
	cfg := RetentionConfig{
		Enabled:      true,
		MaxAge:       365 * 24 * time.Hour,
		MaxTotalSize: 10 << 30,
		Interval:     interval,
	}
	c, err := NewCleaner(dir, cfg, fakeCurrentFile{}, zap.New(core))
	require.NoError(t, err)
	return c, logs
}

func waitForSweepLogs(t *testing.T, logs *observer.ObservedLogs, minCompleted int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if logs.FilterMessage("audit.retention.sweep_completed").Len() >= minCompleted {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	require.GreaterOrEqual(t, logs.FilterMessage("audit.retention.sweep_completed").Len(), minCompleted,
		"expected at least %d sweep_completed logs within %s", minCompleted, timeout)
}

func TestScheduling_StartupSweepRunsBeforeFirstTick(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	oldName := auditFileName(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFileOfSize(t, dir, oldName, 64)

	core, logs := observer.New(zapcore.InfoLevel)
	cfg := RetentionConfig{
		Enabled:      true,
		MaxAge:       30 * 24 * time.Hour,
		MaxTotalSize: 10 << 30,
		Interval:     time.Hour,
	}
	c, err := NewCleaner(dir, cfg, fakeCurrentFile{}, zap.New(core))
	require.NoError(t, err)
	c.NowFunc = now.UTC

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)

	require.Eventually(t, func() bool {
		return logs.FilterMessage("audit.retention.sweep_completed").Len() >= 1
	}, 2*time.Second, 5*time.Millisecond, "startup sweep must run before first tick")

	_, statErr := os.Stat(filepath.Join(dir, oldName))
	assert.True(t, os.IsNotExist(statErr), "startup sweep should delete over-retention file before first tick")
	assert.Equal(t, 1, logs.FilterMessage("audit.retention.sweep_completed").Len(),
		"startup sweep should run exactly once before ticker fires (interval=1h, so count must be 1)")

	cancel()
	c.Stop()
}

// T017: scheduling and resilience for Start/Stop ticker loop.
func TestScheduling_StartRunsAtLeastOneSweep(t *testing.T) {
	dir := t.TempDir()
	c, logs := newSchedulingCleaner(t, dir, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)

	waitForSweepLogs(t, logs, 1, 2*time.Second)
	c.Stop()
}

func TestScheduling_StopTerminatesLoop(t *testing.T) {
	dir := t.TempDir()
	c, logs := newSchedulingCleaner(t, dir, 10*time.Millisecond)

	var sweepCount atomic.Int32
	SetRetentionSweepHook(c, func(ctx context.Context) error {
		sweepCount.Add(1)
		_, err := c.sweep(ctx)
		return err
	})

	ctx := context.Background()
	c.Start(ctx)
	waitForSweepLogs(t, logs, 1, 2*time.Second)

	before := sweepCount.Load()
	c.Stop()
	time.Sleep(100 * time.Millisecond)
	after := sweepCount.Load()

	assert.GreaterOrEqual(t, before, int32(1))
	assert.LessOrEqual(t, after-before, int32(2), "no further sweeps after Stop")
}

func TestScheduling_ContextCancelTerminatesLoop(t *testing.T) {
	dir := t.TempDir()
	c, logs := newSchedulingCleaner(t, dir, 10*time.Millisecond)

	var sweepCount atomic.Int32
	SetRetentionSweepHook(c, func(ctx context.Context) error {
		sweepCount.Add(1)
		_, err := c.sweep(ctx)
		return err
	})

	ctx, cancel := context.WithCancel(context.Background())
	c.Start(ctx)
	waitForSweepLogs(t, logs, 1, 2*time.Second)

	before := sweepCount.Load()
	cancel()
	time.Sleep(100 * time.Millisecond)
	after := sweepCount.Load()

	assert.GreaterOrEqual(t, before, int32(1))
	assert.LessOrEqual(t, after-before, int32(2), "no further sweeps after ctx cancel")
}

func TestScheduling_NoOverlappingSweeps(t *testing.T) {
	dir := t.TempDir()
	c, logs := newSchedulingCleaner(t, dir, 10*time.Millisecond)

	var active atomic.Int32
	var maxActive atomic.Int32
	SetRetentionSweepHook(c, func(_ context.Context) error {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
		active.Add(-1)
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)
	waitForSweepLogs(t, logs, 2, 3*time.Second)
	cancel()
	c.Stop()

	assert.Equal(t, int32(1), maxActive.Load(), "sweeps must run serially without overlap")
}

func TestScheduling_PanicRecoveredLoopSurvives(t *testing.T) {
	dir := t.TempDir()
	c, logs := newSchedulingCleaner(t, dir, 10*time.Millisecond)

	var attempts atomic.Int32
	SetRetentionSweepHook(c, func(_ context.Context) error {
		n := attempts.Add(1)
		if n == 1 {
			panic("injected sweep panic")
		}
		return nil
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)

	waitForSweepLogs(t, logs, 2, 3*time.Second)
	cancel()
	c.Stop()

	assert.GreaterOrEqual(t, attempts.Load(), int32(2), "loop must continue after panic")
}

// TestDisabledCleaner_NeverSweeps verifies FR-012 behaviorally: when Retention.Enabled=false,
// Start() is a no-op, no sweep runs, and no files are deleted.
func TestDisabledCleaner_NeverSweeps(t *testing.T) {
	dir := t.TempDir()
	oldName := auditFileName(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFileOfSize(t, dir, oldName, 64)

	core, logs := observer.New(zapcore.InfoLevel)
	cfg := RetentionConfig{
		Enabled:      false,
		MaxAge:       24 * time.Hour,
		MaxTotalSize: 10 << 30,
		Interval:     10 * time.Millisecond,
	}
	c, err := NewCleaner(dir, cfg, fakeCurrentFile{}, zap.New(core))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c.Start(ctx)

	// Give enough time for sweeps to run if incorrectly started.
	time.Sleep(100 * time.Millisecond)
	cancel()
	c.Stop()

	_, statErr := os.Stat(filepath.Join(dir, oldName))
	require.NoError(t, statErr, "disabled retention must never delete files")
	assert.Equal(t, 0, logs.FilterMessage("audit.retention.sweep_started").Len(),
		"disabled retention must not start any sweeps")
	assert.Equal(t, 1, logs.FilterMessage("audit.retention.disabled").Len(),
		"disabled retention must log the disabled event")
}
