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

// TestUS4_Format_JSONLinesAndLayout writes events, then verifies each line is
// parseable JSON, the directory is flat with dated files, and jq/grep style
// parsing works (simulated via json.Unmarshal and string search).
func TestUS4_Format_JSONLinesAndLayout(t *testing.T) {
	dir := t.TempDir()
	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	cfg := audit.Config{
		OutputDir:         dir,
		MaxFileSize:       500,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err)
	ctx := context.Background()

	actions := []string{"secret.read", "client.create", "session.start", "role.assign", "secret.delete"}
	for _, action := range actions {
		ev := validEvent()
		ev.Action = action
		_, err := auditor.Write(ctx, ev)
		require.NoError(t, err)
	}
	require.NoError(t, auditor.Close(ctx))

	// Verify flat directory layout — no subdirectories
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, e.IsDir(), "output directory must be flat, found subdirectory: %s", e.Name())
		assert.Regexp(t, `^audit-\d{8}-\d{4}\.jsonl$`, e.Name(),
			"file %s must follow naming convention", e.Name())
	}

	// Verify every line across all files is valid JSON (simulates jq parsing)
	allLines := readAllLines(t, dir)
	require.Len(t, allLines, len(actions), "all events must be persisted")

	seenActions := make(map[string]bool)
	for i, line := range allLines {
		var obj map[string]any
		err := json.Unmarshal([]byte(line), &obj)
		require.NoError(t, err, "line %d must be valid JSON (jq-compatible)", i)

		assert.NotNil(t, obj["id"], "line %d: id required", i)
		assert.NotNil(t, obj["timestamp"], "line %d: timestamp required", i)

		action, _ := obj["action"].(string)
		seenActions[action] = true

		// Simulate grep: each line is searchable as plain text
		assert.True(t, strings.Contains(line, `"action":`), "line %d must be grep-friendly", i)
	}

	// Verify all actions appear (grep-style search across files)
	for _, action := range actions {
		assert.True(t, seenActions[action], "action %q must appear in output", action)
	}

	// Verify file naming uses today's date
	today := time.Now().UTC().Format("20060102")
	files, err := filepath.Glob(filepath.Join(dir, "audit-"+today+"-*.jsonl"))
	require.NoError(t, err)
	assert.NotEmpty(t, files, "files must use today's date in naming")
}
