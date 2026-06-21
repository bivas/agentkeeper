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

// TestUS2_RetentionSize verifies size-based cleanup evicts oldest files first until under cap.
func TestUS2_RetentionSize(t *testing.T) {
	dir := t.TempDir()
	fixedNow := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	maxAge := 365 * 24 * time.Hour
	const fileSize = 100
	const cap = int64(250)

	dates := []time.Time{
		time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC),
	}
	openName := fmt.Sprintf("audit-%s-%04d.jsonl", fixedNow.Format("20060102"), 1)

	var totalBytes int64
	for i, d := range dates {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		content := make([]byte, fileSize)
		for j := range content {
			content[j] = 'a'
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
		totalBytes += int64(len(content))
	}
	openContent := make([]byte, fileSize)
	for j := range openContent {
		openContent[j] = 'b'
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, openName), openContent, 0o644))
	totalBytes += int64(len(openContent))

	require.Greater(t, totalBytes, cap, "fixture must exceed size cap before sweep")

	cfg := audit.RetentionConfig{
		Enabled:      true,
		MaxAge:       maxAge,
		MaxTotalSize: cap,
	}
	c, err := audit.NewCleaner(dir, cfg, staticCurrentFile{name: openName}, zap.NewNop())
	require.NoError(t, err)
	audit.SetRetentionNowFunc(c, func() time.Time { return fixedNow })

	require.NoError(t, audit.RunRetentionSweep(c, context.Background()))

	for i, d := range dates[:2] {
		name := fmt.Sprintf("audit-%s-%04d.jsonl", d.Format("20060102"), i+1)
		_, err := os.Stat(filepath.Join(dir, name))
		assert.True(t, os.IsNotExist(err), "oldest file %s should be evicted by size pass", name)
	}
	thirdName := fmt.Sprintf("audit-%s-%04d.jsonl", dates[2].Format("20060102"), 3)
	_, err = os.Stat(filepath.Join(dir, thirdName))
	require.NoError(t, err, "newest non-open file should survive")
	_, err = os.Stat(filepath.Join(dir, openName))
	require.NoError(t, err, "open file must never be deleted")

	remaining := readAuditFiles(t, dir)
	require.Len(t, remaining, 2)

	var totalRemaining int64
	for _, path := range remaining {
		info, err := os.Stat(path)
		require.NoError(t, err)
		totalRemaining += info.Size()
	}
	assert.LessOrEqual(t, totalRemaining, cap, "total usage must be at or below cap after sweep")
}
