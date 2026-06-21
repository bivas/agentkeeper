package query

import (
	"context"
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

func writeAuditFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func TestFileReader_MultipleFilesChronologicalOrder(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "audit-20260622-0001.jsonl",
		`{"id":"b","timestamp":"2026-06-22T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`+"\n")
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl",
		`{"id":"a","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`+"\n")

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	var ids []string
	err := reader.Read(context.Background(), filter, func(ev audit.Event, _ []byte) error {
		ids = append(ids, ev.ID)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, ids)
}

func TestFileReader_YieldReceivesDecodedEventAndRawLine(t *testing.T) {
	dir := t.TempDir()
	rawLine := `{"id":"ev-1","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"secret.read","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", rawLine+"\n")

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	var gotEv audit.Event
	var gotRaw []byte
	err := reader.Read(context.Background(), filter, func(ev audit.Event, raw []byte) error {
		gotEv = ev
		gotRaw = raw
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "ev-1", gotEv.ID)
	assert.Equal(t, "secret.read", gotEv.Action)
	assert.Equal(t, []byte(rawLine), gotRaw)
}

func TestFileReader_SkipsUndecodableLines(t *testing.T) {
	dir := t.TempDir()
	valid := `{"id":"good","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`
	content := valid + "\n" + "not-json\n" + `{"partial":` + "\n"
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", content)

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	var ids []string
	err := reader.Read(context.Background(), filter, func(ev audit.Event, _ []byte) error {
		ids = append(ids, ev.ID)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"good"}, ids)
}

func TestFileReader_ContextCancellationStopsScan(t *testing.T) {
	dir := t.TempDir()
	var lines strings.Builder
	for i := 0; i < 100; i++ {
		lines.WriteString(`{"id":"ev","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`)
		lines.WriteByte('\n')
	}
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", lines.String())

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	ctx, cancel := context.WithCancel(context.Background())
	count := 0
	err := reader.Read(ctx, filter, func(_ audit.Event, _ []byte) error {
		count++
		if count == 3 {
			cancel()
		}
		return nil
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 3, count)
}

func TestFileReader_NoFullSetAccumulation(t *testing.T) {
	dir := t.TempDir()
	var lines strings.Builder
	for i := 0; i < 50; i++ {
		lines.WriteString(`{"id":"ev","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`)
		lines.WriteByte('\n')
	}
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", lines.String())

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	yieldCount := 0
	err := reader.Read(context.Background(), filter, func(_ audit.Event, _ []byte) error {
		yieldCount++
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 50, yieldCount)
}
