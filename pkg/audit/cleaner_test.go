package audit

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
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

func writeAuditFile(t *testing.T, dir, name string, size int) {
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
	c.now = func() time.Time { return now.UTC() }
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
	writeAuditFile(t, dir, oldName, oldSize)
	writeAuditFile(t, dir, recentName, recentSize)

	c, logs, reader := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

	_, err := os.Stat(filepath.Join(dir, oldName))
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
		writeAuditFile(t, dir, name, 64)
	}

	c, logs, reader := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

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
		writeAuditFile(t, dir, name, 50)
	}
	for _, name := range recentNames {
		writeAuditFile(t, dir, name, 75)
		recentBytes += 75
	}

	c, logs, _ := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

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
	writeAuditFile(t, dir, protectedName, 128)
	writeAuditFile(t, dir, otherOldName, 64)

	c, logs, _ := newAgeTestCleaner(t, dir, maxAge, fakeCurrentFile{name: protectedName}, now)
	require.NoError(t, c.sweep(context.Background()))

	_, err := os.Stat(filepath.Join(dir, protectedName))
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
	c.now = func() time.Time { return now.UTC() }
	return c, logs, reader
}

// T014: size pass evicts oldest files first when total exceeds MaxTotalSize.
func TestSizePass_OldestFirstEvictionUntilUnderCap(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 365 * 24 * time.Hour
	const fileSize = 80
	const cap = int64(100)

	oldestSameDate := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1)
	newerSameDate := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 2)
	newest := auditFileName(time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFile(t, dir, oldestSameDate, fileSize)
	writeAuditFile(t, dir, newerSameDate, fileSize)
	writeAuditFile(t, dir, newest, fileSize)

	c, logs, reader := newSizeTestCleaner(t, dir, cap, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

	_, err := os.Stat(filepath.Join(dir, oldestSameDate))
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
	const cap = int64(500)

	names := []string{
		auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1),
		auditFileName(time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), 1),
	}
	for _, name := range names {
		writeAuditFile(t, dir, name, 64)
	}

	c, logs, reader := newSizeTestCleaner(t, dir, cap, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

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
	const cap = int64(250)

	oldName := auditFileName(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 1)
	midName := auditFileName(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 1)
	newName := auditFileName(time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC), 1)
	writeAuditFile(t, dir, oldName, 100)
	writeAuditFile(t, dir, midName, 150)
	writeAuditFile(t, dir, newName, 150)

	c, logs, _ := newSizeTestCleaner(t, dir, cap, maxAge, fakeCurrentFile{}, now)
	require.NoError(t, c.sweep(context.Background()))

	_, err := os.Stat(filepath.Join(dir, oldName))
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
	const cap = int64(100)
	const openSize, safeSize = 200, 50

	protectedName := auditFileName(now, 1)
	safeName := auditFileName(now.AddDate(0, 0, -1), 1)
	writeAuditFile(t, dir, protectedName, openSize)
	writeAuditFile(t, dir, safeName, safeSize)

	c, logs, _ := newSizeTestCleaner(t, dir, cap, maxAge, fakeCurrentFile{name: protectedName}, now)
	require.NoError(t, c.sweep(context.Background()))

	_, err := os.Stat(filepath.Join(dir, protectedName))
	require.NoError(t, err, "open file must be kept even when it alone exceeds cap")
	_, err = os.Stat(filepath.Join(dir, safeName))
	assert.True(t, os.IsNotExist(err), "safe file should be deleted to reduce usage")

	require.Equal(t, 1, logs.FilterMessage("audit.retention.cap_unreachable").Len())
	deleted := logs.FilterMessage("audit.retention.deleted").All()
	require.Len(t, deleted, 1)
	assert.Equal(t, "size", deleted[0].ContextMap()["reason"])
	assert.Equal(t, safeName, deleted[0].ContextMap()["file"])
}
