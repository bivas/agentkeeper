package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
			Name: "db-credentials",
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
		_ = w.Close(context.Background())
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
	wr, err := w.Write(ctx, event)

	require.NoError(t, err)
	assert.NotEmpty(t, wr.ID, "Write must return a non-empty event ID")
	assert.False(t, wr.Timestamp.IsZero(), "Write must return a non-zero timestamp")

	files := readAuditFiles(t, dir)
	require.Len(t, files, 1, "exactly one audit file expected")

	lines := readLines(t, files[0])
	require.Len(t, lines, 1, "exactly one line expected after one write")

	var persisted Event
	err = json.Unmarshal([]byte(lines[0]), &persisted)
	require.NoError(t, err, "persisted line must be valid JSON")

	assert.Equal(t, wr.ID, persisted.ID, "persisted ID must match returned ID")
	assert.Equal(t, event.Action, persisted.Action)
	assert.Equal(t, event.Actor, persisted.Actor)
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

	wr1, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)

	wr2, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)

	parsed1, err := uuid.Parse(wr1.ID)
	require.NoError(t, err, "returned ID must be a valid UUID")
	assert.Equal(t, uuid.Version(4), parsed1.Version(), "UUID must be version 4")

	parsed2, err := uuid.Parse(wr2.ID)
	require.NoError(t, err)
	assert.Equal(t, uuid.Version(4), parsed2.Version())

	assert.NotEqual(t, wr1.ID, wr2.ID, "each event must get a unique UUID")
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

// T032: [US5] 50+ concurrent goroutines writing events — all present, no duplicates, no corruption.
func TestFileWriter_ConcurrentWrites_50Goroutines(t *testing.T) {
	w, dir := newTestWriter(t)
	ctx := context.Background()

	const numGoroutines = 60
	const eventsPerGoroutine = 10
	totalExpected := numGoroutines * eventsPerGoroutine

	var wg sync.WaitGroup
	idsCh := make(chan string, totalExpected)
	errsCh := make(chan error, totalExpected)

	wg.Add(numGoroutines)
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineIdx int) {
			defer wg.Done()
			for i := 0; i < eventsPerGoroutine; i++ {
				e := validTestEvent()
				e.Action = fmt.Sprintf("concurrent.write.g%d.e%d", goroutineIdx, i)
				e.CorrelationID = fmt.Sprintf("goroutine-%d-event-%d", goroutineIdx, i)
				wr, err := w.Write(ctx, e)
				if err != nil {
					errsCh <- fmt.Errorf("goroutine %d event %d: %w", goroutineIdx, i, err)
					continue
				}
				idsCh <- wr.ID
			}
		}(g)
	}
	wg.Wait()
	close(idsCh)
	close(errsCh)

	var writeErrors []error
	for err := range errsCh {
		writeErrors = append(writeErrors, err)
	}
	assert.Empty(t, writeErrors, "no write errors expected: %v", writeErrors)

	var allIDs []string
	for id := range idsCh {
		allIDs = append(allIDs, id)
	}
	assert.Len(t, allIDs, totalExpected, "all events must return IDs")

	seenIDs := make(map[string]bool)
	for _, id := range allIDs {
		assert.False(t, seenIDs[id], "duplicate ID returned: %s", id)
		seenIDs[id] = true
	}

	files := readAuditFiles(t, dir)
	require.NotEmpty(t, files)

	var diskLines []string
	for _, f := range files {
		diskLines = append(diskLines, readLines(t, f)...)
	}
	assert.Len(t, diskLines, totalExpected, "all events must be persisted on disk")

	diskIDs := make(map[string]bool)
	for i, line := range diskLines {
		var event Event
		err := json.Unmarshal([]byte(line), &event)
		require.NoError(t, err, "line %d must be valid JSON (no interleaving/corruption): %s", i, line)
		assert.NotEmpty(t, event.ID, "line %d must have ID", i)
		assert.NotEmpty(t, event.Action, "line %d must have action", i)
		assert.False(t, event.Timestamp.IsZero(), "line %d must have timestamp", i)

		_, err = uuid.Parse(event.ID)
		assert.NoError(t, err, "line %d ID must be valid UUID", i)

		assert.False(t, diskIDs[event.ID], "duplicate ID on disk: %s", event.ID)
		diskIDs[event.ID] = true
	}

	for _, id := range allIDs {
		assert.True(t, diskIDs[id], "returned ID %s must appear on disk", id)
	}
}

// T033: [US5] Concurrent writes during file rotation — no events lost across boundary.
func TestFileWriter_ConcurrentWrites_DuringRotation(t *testing.T) {
	dir := t.TempDir()
	logger := zap.NewNop()
	cfg := Config{
		OutputDir:     dir,
		MaxFileSize:   512, // very small to force rotation
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}

	w, err := NewFileAuditor(cfg, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = w.Close(context.Background()) })

	ctx := context.Background()
	const numGoroutines = 50
	const eventsPerGoroutine = 20
	totalExpected := numGoroutines * eventsPerGoroutine

	var wg sync.WaitGroup
	idsCh := make(chan string, totalExpected)
	errsCh := make(chan error, totalExpected)

	wg.Add(numGoroutines)
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineIdx int) {
			defer wg.Done()
			for i := 0; i < eventsPerGoroutine; i++ {
				e := validTestEvent()
				e.Action = fmt.Sprintf("rotation.write.g%d.e%d", goroutineIdx, i)
				wr, err := w.Write(ctx, e)
				if err != nil {
					errsCh <- fmt.Errorf("goroutine %d event %d: %w", goroutineIdx, i, err)
					continue
				}
				idsCh <- wr.ID
			}
		}(g)
	}
	wg.Wait()
	close(idsCh)
	close(errsCh)

	var writeErrors []error
	for err := range errsCh {
		writeErrors = append(writeErrors, err)
	}
	assert.Empty(t, writeErrors, "no write errors expected during rotation: %v", writeErrors)

	var allIDs []string
	for id := range idsCh {
		allIDs = append(allIDs, id)
	}
	assert.Len(t, allIDs, totalExpected, "all events must return IDs despite rotation")

	files := readAuditFiles(t, dir)
	require.Greater(t, len(files), 1, "rotation must produce multiple files with 512-byte max")

	var totalDiskLines int
	diskIDs := make(map[string]bool)
	for _, f := range files {
		lines := readLines(t, f)
		for i, line := range lines {
			var event Event
			err := json.Unmarshal([]byte(line), &event)
			require.NoError(t, err, "file %s line %d must be valid JSON: %s", filepath.Base(f), i, line)
			assert.False(t, diskIDs[event.ID], "duplicate ID across files: %s", event.ID)
			diskIDs[event.ID] = true
			totalDiskLines++
		}
	}

	assert.Equal(t, totalExpected, totalDiskLines, "zero data loss: all events must appear across all rotated files")
	for _, id := range allIDs {
		assert.True(t, diskIDs[id], "returned ID %s must appear on disk", id)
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
	defer func() { _ = w.Close(context.Background()) }()

	ctx := context.Background()
	wr, err := w.Write(ctx, validTestEvent())
	require.NoError(t, err)
	require.NotEmpty(t, wr.ID)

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
	assert.Equal(t, wr.ID, obj["id"], "persisted ID must match returned ID")
}

// T003: CurrentFile returns the open file base name while writing and "" after Close.
func TestFileWriter_CurrentFile(t *testing.T) {
	dir := t.TempDir()
	fw, err := newFileWriter(testConfig(dir), zap.NewNop())
	require.NoError(t, err)

	current := fw.CurrentFile()
	require.NotEmpty(t, current)
	assert.True(t, strings.HasPrefix(current, "audit-"))
	assert.True(t, strings.HasSuffix(current, ".jsonl"))

	_, err = fw.Write(context.Background(), validTestEvent())
	require.NoError(t, err)
	assert.Equal(t, current, fw.CurrentFile(), "CurrentFile must stay stable while the file is open")

	require.NoError(t, fw.Close(context.Background()))
	assert.Empty(t, fw.CurrentFile(), "CurrentFile must return empty string after Close")
}
