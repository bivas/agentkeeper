//go:build system

package system

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestUS3_Rotation_SizeTriggered configures a small max file size, writes events
// until rotation triggers, then verifies rotated files and naming convention.
func TestUS3_Rotation_SizeTriggered(t *testing.T) {
	dir := t.TempDir()
	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	cfg := audit.Config{
		OutputDir:         dir,
		MaxFileSize:       300,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err)
	ctx := context.Background()

	const eventCount = 15
	for i := 0; i < eventCount; i++ {
		_, err := auditor.Write(ctx, validEvent())
		require.NoError(t, err)
	}

	require.NoError(t, auditor.Close(ctx))

	files := readAuditFiles(t, dir)
	require.Greater(t, len(files), 1, "rotation must create multiple files")

	totalLines := 0
	for _, f := range files {
		name := filepath.Base(f)
		assert.Contains(t, name, "audit-")
		assert.Contains(t, name, ".jsonl")

		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			continue
		}
		lines := strings.Split(trimmed, "\n")
		for _, line := range lines {
			var ev audit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &ev), "each line must be valid JSON")
			assert.NotEmpty(t, ev.ID)
		}
		totalLines += len(lines)
	}

	assert.Equal(t, eventCount, totalLines, "all events must be persisted across rotated files")
}
