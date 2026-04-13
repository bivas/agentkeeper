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
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func validEvent() audit.Event {
	return audit.Event{
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor: audit.Actor{
			ID:    "agent-001",
			Type:  audit.ActorTypeAgent,
			Name:  "SecretBot",
			Roles: []string{"reader"},
		},
		Target: audit.Target{
			ID:   "secret-42",
			Type: audit.TargetTypeSecret,
			Name: "db-password",
		},
		Result: audit.Result{
			Status: audit.ResultStatusSuccess,
		},
		Source: audit.Source{
			Service:  "secret-broker",
			Instance: "pod-abc123",
		},
		CorrelationID: "req-789",
		Metadata:      map[string]string{"environment": "production"},
	}
}

func readAuditFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := filepath.Glob(filepath.Join(dir, "audit-*.jsonl"))
	require.NoError(t, err)
	return entries
}

func readAllLines(t *testing.T, dir string) []string {
	t.Helper()
	files := readAuditFiles(t, dir)
	var all []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			continue
		}
		all = append(all, strings.Split(trimmed, "\n")...)
	}
	return all
}

// TestUS1_GoLibrary_EndToEnd verifies the full Go library audit emission pipeline:
// create auditor → write single events → write batch → verify files → verify health → close.
func TestUS1_GoLibrary_EndToEnd(t *testing.T) {
	dir := t.TempDir()
	logger, err := zap.NewDevelopment()
	require.NoError(t, err)

	cfg := audit.Config{
		OutputDir:         dir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err, "NewFileAuditor must succeed")
	require.NotNil(t, auditor)

	ctx := context.Background()

	// Phase 1: Write single events
	var singleIDs []string
	for i := 0; i < 3; i++ {
		e := validEvent()
		e.Action = "secret.read"
		e.CorrelationID = "single-" + string(rune('A'+i))
		wr, err := auditor.Write(ctx, e)
		require.NoError(t, err)
		require.NotEmpty(t, wr.ID)
		singleIDs = append(singleIDs, wr.ID)
	}

	// Phase 2: Write a batch of events
	batchEvents := make([]audit.Event, 5)
	for i := range batchEvents {
		batchEvents[i] = validEvent()
		batchEvents[i].Action = "client.create"
		batchEvents[i].CorrelationID = "batch-event"
	}

	results, err := auditor.WriteBatch(ctx, batchEvents)
	require.NoError(t, err)
	require.Len(t, results, 5)
	for i, r := range results {
		assert.True(t, r.Accepted, "batch event %d must be accepted", i)
		assert.NotEmpty(t, r.ID)
		assert.NoError(t, r.Error)
	}

	// Phase 3: Verify invalid event is rejected
	invalidEvent := audit.Event{}
	wr, err := auditor.Write(ctx, invalidEvent)
	require.Error(t, err)
	assert.True(t, audit.IsValidationError(err))
	assert.Empty(t, wr.ID)

	// Phase 4: Batch with mixed valid/invalid
	mixedBatch := []audit.Event{
		validEvent(),
		{},
		validEvent(),
	}
	mixedResults, err := auditor.WriteBatch(ctx, mixedBatch)
	require.NoError(t, err)
	require.Len(t, mixedResults, 3)
	assert.True(t, mixedResults[0].Accepted)
	assert.False(t, mixedResults[1].Accepted)
	assert.True(t, mixedResults[2].Accepted)

	// Phase 5: Health check while running
	health := auditor.Health()
	assert.True(t, health.Healthy, "writer should be healthy")
	assert.True(t, health.WriterReady, "writer should be ready")
	assert.NotEmpty(t, health.CurrentFile, "should report current file")
	assert.Greater(t, health.FileSizeBytes, int64(0), "file should have data")

	// Phase 6: Graceful shutdown
	err = auditor.Close(ctx)
	require.NoError(t, err)

	// Phase 7: Verify file contents
	totalExpected := 3 + 5 + 2 // 3 singles + 5 batch + 2 from mixed batch
	lines := readAllLines(t, dir)
	require.Len(t, lines, totalExpected, "expected %d events total on disk", totalExpected)

	seenIDs := make(map[string]bool)
	for i, line := range lines {
		var event audit.Event
		err := json.Unmarshal([]byte(line), &event)
		require.NoError(t, err, "line %d must be valid JSON", i)

		assert.NotEmpty(t, event.ID, "line %d must have an ID", i)
		assert.False(t, event.Timestamp.IsZero(), "line %d must have a timestamp", i)
		assert.NotEmpty(t, event.SchemaVersion, "line %d must have schemaVersion", i)
		assert.NotEmpty(t, event.Action, "line %d must have action", i)

		_, err = uuid.Parse(event.ID)
		assert.NoError(t, err, "line %d ID must be valid UUID: %s", i, event.ID)

		assert.False(t, seenIDs[event.ID], "duplicate ID found: %s", event.ID)
		seenIDs[event.ID] = true
	}

	// Phase 8: Verify single event IDs appear in output
	for _, expectedID := range singleIDs {
		assert.True(t, seenIDs[expectedID], "single event ID %s must appear in output", expectedID)
	}

	// Phase 9: Verify metadata sanitization occurred (event had "environment" key, should pass)
	// Write an event with sensitive metadata and verify it's redacted
	auditor2, err := audit.NewFileAuditor(audit.Config{
		OutputDir:     dir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}, logger)
	require.NoError(t, err)

	sensitiveEvent := validEvent()
	sensitiveEvent.Metadata = map[string]string{
		"api_token":  "super-secret-token",
		"safe_field": "visible",
	}
	_, err = auditor2.Write(ctx, sensitiveEvent)
	require.NoError(t, err)
	auditor2.Close(ctx)

	allLines := readAllLines(t, dir)
	lastLine := allLines[len(allLines)-1]
	var lastEvent map[string]interface{}
	err = json.Unmarshal([]byte(lastLine), &lastEvent)
	require.NoError(t, err)

	meta, ok := lastEvent["metadata"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "[REDACTED]", meta["api_token"], "sensitive key must be redacted")
	assert.Equal(t, "visible", meta["safe_field"], "non-sensitive key must be preserved")
}

// TestUS1_GoLibrary_WriterUnavailableAfterClose verifies writing after Close returns error.
func TestUS1_GoLibrary_WriterUnavailableAfterClose(t *testing.T) {
	dir := t.TempDir()
	logger := zap.NewNop()
	cfg := audit.Config{
		OutputDir:     dir,
		MaxFileSize:   1 << 30,
		FsyncPerEvent: true,
		DrainTimeout:  5 * time.Second,
	}

	auditor, err := audit.NewFileAuditor(cfg, logger)
	require.NoError(t, err)

	ctx := context.Background()
	_, err = auditor.Write(ctx, validEvent())
	require.NoError(t, err)

	err = auditor.Close(ctx)
	require.NoError(t, err)

	_, err = auditor.Write(ctx, validEvent())
	require.Error(t, err, "writing after Close must fail")
	assert.ErrorIs(t, err, audit.ErrWriterUnavailable)
}
