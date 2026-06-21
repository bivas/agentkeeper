package audit

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
