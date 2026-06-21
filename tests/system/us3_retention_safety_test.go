//go:build system

package system

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func installRetentionMetricReader(t *testing.T) sdkmetric.Reader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	prev := otel.GetMeterProvider()
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		otel.SetMeterProvider(prev)
	})
	return reader
}

func retentionCounterTotal(t *testing.T, reader sdkmetric.Reader, metricName string) int64 {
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

func retentionCounterByReason(t *testing.T, reader sdkmetric.Reader, metricName, reason string) int64 {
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
			for _, dp := range sum.DataPoints {
				for _, kv := range dp.Attributes.ToSlice() {
					if kv.Key == "reason" && kv.Value.AsString() == reason {
						return dp.Value
					}
				}
			}
		}
	}
	return 0
}

// TestUS3_RetentionSafety verifies open-file protection, failure resilience,
// deletion observability, and scheduled sweeps.
func TestUS3_RetentionSafety(t *testing.T) {
	t.Run("open file survives active writes during sweep", func(t *testing.T) {
		dir := t.TempDir()
		fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

		auditor, err := audit.NewFileAuditor(audit.Config{
			OutputDir:     dir,
			MaxFileSize:   1 << 30,
			FsyncPerEvent: true,
			DrainTimeout:  10 * time.Second,
		}, zap.NewNop())
		require.NoError(t, err)
		fw, ok := auditor.(*audit.FileWriter)
		require.True(t, ok, "auditor must be *FileWriter")

		oldName := fmt.Sprintf("audit-%s-%04d.jsonl", fixedNow.AddDate(0, 0, -90).Format("20060102"), 1)
		require.NoError(t, os.WriteFile(filepath.Join(dir, oldName), []byte("stale\n"), 0o644))

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)

		var writeWg sync.WaitGroup
		writeWg.Add(1)
		go func() {
			defer writeWg.Done()
			writeCtx := context.Background()
			for i := 0; i < 50; i++ {
				e := validEvent()
				e.Action = fmt.Sprintf("us3.active-write.%d", i)
				_, _ = auditor.Write(writeCtx, e)
				time.Sleep(2 * time.Millisecond)
			}
		}()

		c, err := audit.NewCleaner(dir, audit.RetentionConfig{
			Enabled:      true,
			MaxAge:       30 * 24 * time.Hour,
			MaxTotalSize: 10 << 30,
			Interval:     20 * time.Millisecond,
		}, fw, zap.NewNop())
		require.NoError(t, err)
		audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })
		c.Start(ctx)

		time.Sleep(200 * time.Millisecond)
		writeWg.Wait()
		cancel()
		c.Stop()

		openName := fw.CurrentFile()
		require.NotEmpty(t, openName)
		_, err = os.Stat(filepath.Join(dir, openName))
		require.NoError(t, err, "actively written open file must survive sweeps")

		_, err = os.Stat(filepath.Join(dir, oldName))
		assert.True(t, os.IsNotExist(err), "stale file should be deleted by age sweep")
	})

	t.Run("delete failure is logged and retried without crashing", func(t *testing.T) {
		dir := t.TempDir()
		fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
		oldName := fmt.Sprintf("audit-%s-%04d.jsonl", fixedNow.AddDate(0, 0, -60).Format("20060102"), 1)
		require.NoError(t, os.WriteFile(filepath.Join(dir, oldName), []byte("delete-me\n"), 0o644))

		reader := installRetentionMetricReader(t)
		core, logs := observer.New(zapcore.ErrorLevel)

		c, err := audit.NewCleaner(dir, audit.RetentionConfig{
			Enabled:      true,
			MaxAge:       30 * 24 * time.Hour,
			MaxTotalSize: 10 << 30,
			Interval:     30 * time.Millisecond,
		}, staticCurrentFile{}, zap.New(core))
		require.NoError(t, err)
		audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })

		require.NoError(t, os.Chmod(dir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		c.Start(ctx)

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if logs.FilterMessage("audit.retention.delete_failed").Len() >= 1 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		require.GreaterOrEqual(t, logs.FilterMessage("audit.retention.delete_failed").Len(), 1)
		assert.GreaterOrEqual(t, retentionCounterTotal(t, reader, "audit_retention_errors_total"), int64(1))

		require.NoError(t, os.Chmod(dir, 0o755))

		deadline = time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			_, err := os.Stat(filepath.Join(dir, oldName))
			if os.IsNotExist(err) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, err = os.Stat(filepath.Join(dir, oldName))
		assert.True(t, os.IsNotExist(err), "next sweep should retry and delete after permissions restored")

		cancel()
		c.Stop()
	})

	t.Run("deletion emits all log fields and increments counter", func(t *testing.T) {
		dir := t.TempDir()
		fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
		oldName := fmt.Sprintf("audit-%s-%04d.jsonl", fixedNow.AddDate(0, 0, -45).Format("20060102"), 1)
		content := []byte("old-audit-line\n")
		require.NoError(t, os.WriteFile(filepath.Join(dir, oldName), content, 0o644))

		reader := installRetentionMetricReader(t)
		core, logs := observer.New(zapcore.InfoLevel)

		c, err := audit.NewCleaner(dir, audit.RetentionConfig{
			Enabled:      true,
			MaxAge:       30 * 24 * time.Hour,
			MaxTotalSize: 10 << 30,
			Interval:     24 * time.Hour,
		}, staticCurrentFile{}, zap.New(core))
		require.NoError(t, err)
		audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })

		require.NoError(t, audit.RunRetentionSweep(c, context.Background()))

		require.Equal(t, 1, logs.FilterMessage("audit.retention.deleted").Len())
		entry := logs.FilterMessage("audit.retention.deleted").All()[0]
		assert.Equal(t, oldName, entry.ContextMap()["file"])
		assert.Equal(t, "20260507", entry.ContextMap()["date_partition"])
		assert.Equal(t, "age", entry.ContextMap()["reason"])
		assert.EqualValues(t, len(content), entry.ContextMap()["bytes_deleted"])
		assert.EqualValues(t, 0, entry.ContextMap()["remaining_bytes"])

		assert.Equal(t, int64(1), retentionCounterByReason(t, reader, "audit_files_deleted_total", "age"))
	})

	t.Run("short interval triggers scheduled sweep automatically", func(t *testing.T) {
		dir := t.TempDir()
		fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
		oldName := fmt.Sprintf("audit-%s-%04d.jsonl", fixedNow.AddDate(0, 0, -60).Format("20060102"), 1)
		require.NoError(t, os.WriteFile(filepath.Join(dir, oldName), []byte("scheduled-delete\n"), 0o644))

		core, logs := observer.New(zapcore.InfoLevel)
		c, err := audit.NewCleaner(dir, audit.RetentionConfig{
			Enabled:      true,
			MaxAge:       30 * 24 * time.Hour,
			MaxTotalSize: 10 << 30,
			Interval:     20 * time.Millisecond,
		}, staticCurrentFile{}, zap.New(core))
		require.NoError(t, err)
		audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })

		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		c.Start(ctx)

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if logs.FilterMessage("audit.retention.sweep_completed").Len() >= 1 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		require.GreaterOrEqual(t, logs.FilterMessage("audit.retention.sweep_completed").Len(), 1)

		_, err = os.Stat(filepath.Join(dir, oldName))
		assert.True(t, os.IsNotExist(err), "scheduled sweep should delete stale file")

		cancel()
		c.Stop()
	})
}
