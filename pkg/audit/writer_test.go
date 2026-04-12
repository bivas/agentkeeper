package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func validTestEvent() Event {
	return Event{
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor: Actor{
			ID:   "agent-001",
			Type: ActorTypeAgent,
			Name: "TestBot",
		},
		Target: Target{
			ID:   "secret-42",
			Type: TargetTypeSecret,
			Name: "db-password",
		},
		Result: Result{
			Status: ResultStatusSuccess,
		},
		Source: Source{
			Service:  "test-service",
			Instance: "pod-test",
		},
	}
}

func testConfig(dir string) Config {
	return Config{
		OutputDir:         dir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}
}

func newTestWriter(t *testing.T) (Auditor, string) {
	t.Helper()
	dir := t.TempDir()
	logger := zap.NewNop()
	cfg := testConfig(dir)
	w, err := NewFileAuditor(cfg, logger)
	require.NoError(t, err)
	require.NotNil(t, w)
	t.Cleanup(func() {
		w.Close(context.Background())
	})
	return w, dir
}

func readAuditFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := filepath.Glob(filepath.Join(dir, "audit-*.jsonl"))
	require.NoError(t, err)
	return entries
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	trimmed := strings.TrimSpace(string(content))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

// T016: FileWriter.Write single event — happy path returns UUID and persists event.
func TestFileWriter_Write_SingleEvent_HappyPath(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	event := validTestEvent()
	id, err := w.Write(ctx, event)

	require.NoError(t, err)
	assert.NotEmpty(t, id, "Write must return a non-empty event ID")

	files := readAuditFiles(t, dir)
	require.Len(t, files, 1, "exactly one audit file expected")

	lines := readLines(t, files[0])
	require.Len(t, lines, 1, "exactly one line expected after one write")

	var persisted Event
	err = json.Unmarshal([]byte(lines[0]), &persisted)
	require.NoError(t, err, "persisted line must be valid JSON")

	assert.Equal(t, id, persisted.ID, "persisted ID must match returned ID")
	assert.Equal(t, event.Action, persisted.Action)
	assert.Equal(t, event.Actor, persisted.Actor)
	assert.Equal(t, event.Target, persisted.Target)
	assert.Equal(t, event.Result, persisted.Result)
	assert.Equal(t, event.Source, persisted.Source)
	assert.False(t, persisted.Timestamp.IsZero(), "timestamp must be set by the writer")
}

// T017: FileWriter.Write with invalid event — validation error, no partial write.
func TestFileWriter_Write_InvalidEvent_ReturnsValidationError(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	invalidEvent := Event{}
	id, err := w.Write(ctx, invalidEvent)

	require.Error(t, err, "writing invalid event must return error")
	assert.True(t, IsValidationError(err), "error must be a ValidationError")
	assert.Empty(t, id, "no ID for rejected events")

	files := readAuditFiles(t, dir)
	if len(files) > 0 {
		lines := readLines(t, files[0])
		assert.Empty(t, lines, "no events should be written for invalid input")
	}
}

// T018: FileWriter.WriteBatch with mixed valid/invalid — partial success.
func TestFileWriter_WriteBatch_MixedEvents_PartialSuccess(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	good1 := validTestEvent()
	bad := Event{}
	good2 := validTestEvent()
	good2.Action = "client.create"

	events := []Event{good1, bad, good2}
	results, err := w.WriteBatch(ctx, events)

	require.NoError(t, err, "batch call itself must succeed")
	require.Len(t, results, 3, "one result per input event")

	assert.Equal(t, 0, results[0].Index)
	assert.True(t, results[0].Accepted)
	assert.NotEmpty(t, results[0].ID)
	assert.NoError(t, results[0].Error)

	assert.Equal(t, 1, results[1].Index)
	assert.False(t, results[1].Accepted)
	assert.Empty(t, results[1].ID)
	assert.Error(t, results[1].Error)
	assert.True(t, IsValidationError(results[1].Error))

	assert.Equal(t, 2, results[2].Index)
	assert.True(t, results[2].Accepted)
	assert.NotEmpty(t, results[2].ID)
	assert.NoError(t, results[2].Error)

	files := readAuditFiles(t, dir)
	require.NotEmpty(t, files)
	allLines := readLines(t, files[0])
	assert.Len(t, allLines, 2, "only valid events should be persisted")
}

// T019: UUID v4 generation — each accepted event gets a unique v4 UUID.
func TestFileWriter_Write_GeneratesUUIDv4(t *testing.T) {
	w, _ := newTestWriter(t)
	ctx := context.Background()

	id1, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)

	id2, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)

	parsed1, err := uuid.Parse(id1)
	require.NoError(t, err, "returned ID must be a valid UUID")
	assert.Equal(t, uuid.Version(4), parsed1.Version(), "UUID must be version 4")

	parsed2, err := uuid.Parse(id2)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(4), parsed2.Version())

	assert.NotEqual(t, id1, id2, "each event must get a unique UUID")
}

// T020: JSON Lines format — one valid JSON object per line, newline delimited.
func TestFileWriter_JSONLinesFormat(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	const numEvents = 5
	for i := 0; i < numEvents; i++ {
		_, err := w.Write(ctx, validTestEvent())
		require.NoError(t, err)
	}

	files := readAuditFiles(t, dir)
	require.Len(t, files, 1)

	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	content := string(raw)

	assert.True(t, strings.HasSuffix(content, "\n"), "file must end with newline")

	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	assert.Len(t, lines, numEvents, "one line per event")

	for i, line := range lines {
		assert.NotEmpty(t, line, "line %d must not be empty", i)

		var obj map[string]interface{}
		err := json.Unmarshal([]byte(line), &obj)
		assert.NoError(t, err, "line %d must be valid JSON: %s", i, line)

		assert.Contains(t, obj, "id", "line %d missing id", i)
		assert.Contains(t, obj, "timestamp", "line %d missing timestamp", i)
		assert.Contains(t, obj, "action", "line %d missing action", i)
		assert.Contains(t, obj, "schemaVersion", "line %d missing schemaVersion", i)
	}
}

// T021: fsync per event — data is readable on disk immediately after Write returns.
func TestFileWriter_FsyncPerEvent_DataDurableImmediately(t *testing.T) {
	dir := t.TempDir()
	logger := zap.NewNop()
	cfg := Config{
		OutputDir:     dir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}

	w, err := NewFileAuditor(cfg, logger)
	require.NoError(t, err)
	defer w.Close(context.Background())

	ctx := context.Background()
	id, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)
	require.NotEmpty(t, id)

	files := readAuditFiles(t, dir)
	require.Len(t, files, 1)

	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	assert.NotEmpty(t, raw, "with fsync_per_event, data must be on disk without Close")

	var obj map[string]interface{}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	require.Len(t, lines, 1)
	err = json.Unmarshal([]byte(lines[0]), &obj)
	assert.NoError(t, err, "flushed data must be valid JSON")
	assert.Equal(t, id, obj["id"], "persisted ID must match returned ID")
}
