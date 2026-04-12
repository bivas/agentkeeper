package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// T058: Each written line is self-contained parseable JSON — no trailing commas,
// no multi-line objects, each line is independently deserializable.
func TestFileWriter_SelfContainedJSON(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	events := []Event{
		validTestEvent(),
		func() Event {
			e := validTestEvent()
			e.Action = "client.create"
			e.Metadata = map[string]string{
				"key1": "value with spaces",
				"key2": "value\twith\ttabs",
			}
			return e
		}(),
		func() Event {
			e := validTestEvent()
			e.Actor.Roles = []string{"admin", "reader", "writer"}
			e.CorrelationID = "corr-123"
			return e
		}(),
	}

	for _, ev := range events {
		_, err := w.Write(ctx, ev)
		require.NoError(t, err)
	}

	files := readAuditFiles(t, dir)
	require.Len(t, files, 1)

	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	content := string(raw)

	assert.True(t, strings.HasSuffix(content, "\n"), "file must end with newline")
	assert.NotContains(t, content, ",\n{", "must not have trailing commas between JSON objects")

	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	require.Len(t, lines, len(events))

	for i, line := range lines {
		assert.NotContains(t, line, "\n", "line %d must be single-line JSON", i)

		var obj map[string]any
		err := json.Unmarshal([]byte(line), &obj)
		require.NoError(t, err, "line %d must be independently parseable JSON", i)

		assert.Contains(t, obj, "id")
		assert.Contains(t, obj, "timestamp")
		assert.Contains(t, obj, "schemaVersion")
		assert.Contains(t, obj, "action")
		assert.Contains(t, obj, "actor")
		assert.Contains(t, obj, "target")
		assert.Contains(t, obj, "result")
		assert.Contains(t, obj, "source")
	}
}

// T059: File naming convention — files follow audit-YYYYMMDD-NNNN.jsonl pattern
// with date and sequence identifiers.
func TestFileWriter_NamingConvention(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		OutputDir:         dir,
		MaxFileSize:       200,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	fw, err := newFileWriter(cfg, zap.NewNop())
	require.NoError(t, err)
	defer func() { _ = fw.Close(context.Background()) }()

	ctx := context.Background()
	for i := 0; i < 10; i++ {
		_, err = fw.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	files := readAuditFiles(t, dir)
	require.Greater(t, len(files), 1, "need multiple files to verify naming")

	today := time.Now().UTC().Format("20060102")
	for i, f := range files {
		name := filepath.Base(f)
		assert.Regexp(t, `^audit-\d{8}-\d{4}\.jsonl$`, name,
			"file %d (%s) must match audit-YYYYMMDD-NNNN.jsonl", i, name)
		assert.Contains(t, name, today, "file %d must contain today's date", i)
	}

	// Verify sequence numbers are monotonically increasing
	for i := 1; i < len(files); i++ {
		assert.Greater(t, filepath.Base(files[i]), filepath.Base(files[i-1]),
			"files must be lexicographically ordered by sequence")
	}
}
