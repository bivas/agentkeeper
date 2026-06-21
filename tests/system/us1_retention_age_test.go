//go:build system

package system

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type staticCurrentFile struct {
	name string
}

func (s staticCurrentFile) CurrentFile() string {
	return s.name
}

// TestUS1_RetentionAge verifies age-based cleanup removes old partitions and keeps recent ones.
func TestUS1_RetentionAge(t *testing.T) {
	dir := t.TempDir()
	fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 30 * 24 * time.Hour

	oldDates := []time.Time{
		time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 5, 10, 0, 0, 0, 0, time.UTC),
	}
	recentDates := []time.Time{
		time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC),
	}

	var oldBytes, recentBytes int64
	for i, d := range oldDates {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		content := []byte(fmt.Sprintf("old-audit-line-%d\n", i))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
		oldBytes += int64(len(content))
	}
	for i, d := range recentDates {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		content := []byte(fmt.Sprintf("recent-audit-line-%d\n", i))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
		recentBytes += int64(len(content))
	}

	cfg := audit.RetentionConfig{
		Enabled:      true,
		MaxAge:       maxAge,
		MaxTotalSize: 10 << 30,
	}
	c, err := audit.NewCleaner(dir, cfg, staticCurrentFile{}, zap.NewNop())
	require.NoError(t, err)
	audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })

	require.NoError(t, audit.RunRetentionSweep(context.Background(), c))

	for i, d := range oldDates {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		_, err := os.Stat(filepath.Join(dir, name))
		assert.True(t, os.IsNotExist(err), "old file %s should be deleted", name)
	}
	for i, d := range recentDates {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		_, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err, "recent file %s should be retained", name)
	}

	remaining := readAuditFiles(t, dir)
	require.Len(t, remaining, len(recentDates))

	var totalRemaining int64
	for _, path := range remaining {
		info, err := os.Stat(path)
		require.NoError(t, err)
		totalRemaining += info.Size()
	}
	assert.Equal(t, recentBytes, totalRemaining, "remaining bytes should equal retained file sizes")
	assert.Equal(t, oldBytes+recentBytes-totalRemaining, oldBytes, "freed space should match deleted old files")
}
