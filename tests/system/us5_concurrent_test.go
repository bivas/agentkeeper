//go:build system

package system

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

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestUS5_ConcurrentWriters_ZeroLoss verifies that 50+ concurrent goroutines
// writing through the Go library produce zero data loss, zero interleaving,
// and zero corruption. Every returned ID must appear exactly once on disk.
//
// Test-harness isolation (CC-R8-H1 / AGE-422): the writer serializes 3000
// fsync-per-event writes through fw.mu, and each Write emits an
// audit.event.written zap record. Running the full test-system suite
// under -race alongside parallel OpenBao/PostgreSQL Testcontainers I/O
// previously caused stderr-lock contention from a development-mode
// logger to push this test past its suite budget. Use a Nop logger so
// the concurrency contract is validated in isolation from log-sink
// back-pressure; no production behaviour is exercised by the logger.
func TestUS5_ConcurrentWriters_ZeroLoss(t *testing.T) {
	dir := t.TempDir()
	logger := zap.NewNop()

	cfg := audit.Config{
		OutputDir:     dir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  10 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err, "NewFileAuditor must succeed")

	ctx := context.Background()

	const numGoroutines = 60
	const eventsPerGoroutine = 50
	totalExpected := numGoroutines * eventsPerGoroutine

	var wg sync.WaitGroup
	idsCh := make(chan string, totalExpected)
	errsCh := make(chan error, totalExpected)

	wg.Add(numGoroutines)
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineIdx int) {
			defer wg.Done()
			for i := 0; i < eventsPerGoroutine; i++ {
				e := validEvent()
				e.Action = fmt.Sprintf("concurrent.us5.g%d.e%d", goroutineIdx, i)
				e.CorrelationID = fmt.Sprintf("us5-g%d-e%d", goroutineIdx, i)
				wr, writeErr := auditor.Write(ctx, e)
				if writeErr != nil {
					errsCh <- fmt.Errorf("goroutine %d event %d: %w", goroutineIdx, i, writeErr)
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
	for writeErr := range errsCh {
		writeErrors = append(writeErrors, writeErr)
	}
	assert.Empty(t, writeErrors, "zero write errors expected from %d concurrent writers", numGoroutines)

	var allIDs []string
	for id := range idsCh {
		allIDs = append(allIDs, id)
	}
	require.Len(t, allIDs, totalExpected, "all events must succeed")

	health := auditor.Health()
	assert.True(t, health.Healthy, "writer must be healthy after concurrent writes")

	err = auditor.Close(ctx)
	require.NoError(t, err, "graceful shutdown must succeed")

	lines := readAllLines(t, dir)
	require.Len(t, lines, totalExpected, "exact event count on disk must match writes (%d)", totalExpected)

	diskIDs := make(map[string]bool, totalExpected)
	for i, line := range lines {
		var event audit.Event
		err := json.Unmarshal([]byte(line), &event)
		require.NoError(t, err, "line %d must be valid JSON (no interleaving): %s", i, line)

		assert.NotEmpty(t, event.ID, "line %d must have ID", i)
		assert.NotEmpty(t, event.Action, "line %d must have action", i)
		assert.NotEmpty(t, event.SchemaVersion, "line %d must have schemaVersion", i)
		assert.False(t, event.Timestamp.IsZero(), "line %d must have timestamp", i)

		_, parseErr := uuid.Parse(event.ID)
		assert.NoError(t, parseErr, "line %d ID must be valid UUID: %s", i, event.ID)

		assert.False(t, diskIDs[event.ID], "duplicate ID on disk: %s", event.ID)
		diskIDs[event.ID] = true
	}

	for _, id := range allIDs {
		assert.True(t, diskIDs[id], "returned ID %s must appear on disk", id)
	}
}

// TestUS5_ConcurrentWriters_WithRotation verifies concurrent writers produce
// zero data loss even when file rotation occurs mid-write.
//
// Test-harness isolation (CC-R8-H1 / AGE-422): same rationale as
// TestUS5_ConcurrentWriters_ZeroLoss — a Nop logger removes stderr-lock
// contention from the full-suite run so the rotation-under-concurrency
// contract is exercised without log-sink back-pressure.
func TestUS5_ConcurrentWriters_WithRotation(t *testing.T) {
	dir := t.TempDir()
	logger := zap.NewNop()

	cfg := audit.Config{
		OutputDir:     dir,
		MaxFileSize:   1024, // small size to force rotation during concurrent writes
		FsyncPerEvent: true,
		DrainTimeout:  10 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err)

	ctx := context.Background()

	const numGoroutines = 50
	const eventsPerGoroutine = 30
	totalExpected := numGoroutines * eventsPerGoroutine

	var wg sync.WaitGroup
	idsCh := make(chan string, totalExpected)
	errsCh := make(chan error, totalExpected)

	wg.Add(numGoroutines)
	for g := 0; g < numGoroutines; g++ {
		go func(goroutineIdx int) {
			defer wg.Done()
			for i := 0; i < eventsPerGoroutine; i++ {
				e := validEvent()
				e.Action = fmt.Sprintf("rotation.us5.g%d.e%d", goroutineIdx, i)
				wr, writeErr := auditor.Write(ctx, e)
				if writeErr != nil {
					errsCh <- fmt.Errorf("goroutine %d event %d: %w", goroutineIdx, i, writeErr)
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
	for writeErr := range errsCh {
		writeErrors = append(writeErrors, writeErr)
	}
	assert.Empty(t, writeErrors, "zero write errors during rotation")

	var allIDs []string
	for id := range idsCh {
		allIDs = append(allIDs, id)
	}
	require.Len(t, allIDs, totalExpected)

	err = auditor.Close(ctx)
	require.NoError(t, err)

	files := readAuditFiles(t, dir)
	require.Greater(t, len(files), 1, "rotation must produce multiple files")

	var totalDiskLines int
	diskIDs := make(map[string]bool, totalExpected)
	for _, f := range files {
		lines := readAllLinesFromFile(t, f)
		for i, line := range lines {
			var event audit.Event
			err := json.Unmarshal([]byte(line), &event)
			require.NoError(t, err, "file %s line %d must be valid JSON: %s", filepath.Base(f), i, line)

			assert.False(t, diskIDs[event.ID], "duplicate ID across rotated files: %s", event.ID)
			diskIDs[event.ID] = true
			totalDiskLines++
		}
	}

	assert.Equal(t, totalExpected, totalDiskLines, "zero data loss across rotation boundaries")
	for _, id := range allIDs {
		assert.True(t, diskIDs[id], "returned ID %s must appear on disk", id)
	}
}

func readAllLinesFromFile(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}
