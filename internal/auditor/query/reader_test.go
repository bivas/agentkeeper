package query

import (
	"context"
	"fmt"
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

func writeAuditFile(tb testing.TB, dir, name, content string) {
	tb.Helper()
	require.NoError(tb, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
}

func TestFileReader_Probe_AccessibleDirectory(t *testing.T) {
	dir := t.TempDir()
	reader := NewFileReader(dir, zap.NewNop())
	assert.NoError(t, reader.Probe(context.Background()))
}

func TestFileReader_Probe_MissingDirectory(t *testing.T) {
	reader := NewFileReader("/nonexistent/path/that/does/not/exist", zap.NewNop())
	assert.Error(t, reader.Probe(context.Background()))
}

func TestFileReader_MultipleFilesChronologicalOrder(t *testing.T) {
	dir := t.TempDir()
	writeAuditFile(t, dir, "audit-20260622-0001.jsonl",
		`{"id":"b","timestamp":"2026-06-22T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`+"\n")
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl",
		`{"id":"a","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`+"\n")

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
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
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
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

func TestFileReader_ReadLargeEventLine(t *testing.T) {
	dir := t.TempDir()
	padding := strings.Repeat("x", 200*1024)
	rawLine := fmt.Sprintf(
		`{"id":"large","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"},"metadata":{"pad":"%s"}}`,
		padding,
	)
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", rawLine+"\n")

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	var gotRaw []byte
	err := reader.Read(context.Background(), filter, func(ev audit.Event, raw []byte) error {
		assert.Equal(t, "large", ev.ID)
		gotRaw = raw
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []byte(rawLine), gotRaw)
	assert.GreaterOrEqual(t, len(gotRaw), 200*1024)
}

func TestFileReader_SkipsUndecodableLines(t *testing.T) {
	dir := t.TempDir()
	valid := `{"id":"good","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`
	content := valid + "\n" + "not-json\n" + `{"partial":` + "\n"
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", content)

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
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
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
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

func TestFileReader_SkipsFilesOutsideDateWindow(t *testing.T) {
	dir := t.TempDir()
	inWindow := `{"id":"ev","timestamp":"2026-06-21T16:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}` + "\n"
	outWindow := `{"id":"skip","timestamp":"2026-06-21T16:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}` + "\n"
	writeAuditFile(t, dir, "audit-20260620-0001.jsonl", outWindow)
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", inWindow)
	writeAuditFile(t, dir, "audit-20260623-0001.jsonl", outWindow)

	reader := NewFileReader(dir, zap.NewNop())
	filter := Filter{
		Start: time.Date(2026, 6, 21, 15, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 6, 22, 10, 0, 0, 0, time.UTC),
	}

	var ids []string
	err := reader.Read(context.Background(), filter, func(ev audit.Event, _ []byte) error {
		ids = append(ids, ev.ID)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"ev"}, ids, "only events from in-window file days should be yielded")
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
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}

	yieldCount := 0
	err := reader.Read(context.Background(), filter, func(_ audit.Event, _ []byte) error {
		yieldCount++
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 50, yieldCount)
}

const syntheticEventLine = `{"id":"ev","timestamp":"2026-06-21T10:00:00Z","schemaVersion":"1.0","action":"a","actor":{"id":"1","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"}}`

func writeSyntheticStore(t testing.TB, dir string, eventCount int) {
	t.Helper()
	var lines strings.Builder
	for i := 0; i < eventCount; i++ {
		lines.WriteString(syntheticEventLine)
		lines.WriteByte('\n')
	}
	writeAuditFile(t, dir, "audit-20260621-0001.jsonl", lines.String())
}

func wideFilter() Filter {
	return Filter{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
}

func drainReader(tb testing.TB, reader *FileReader, filter Filter) {
	tb.Helper()
	err := reader.Read(context.Background(), filter, func(_ audit.Event, _ []byte) error {
		return nil
	})
	require.NoError(tb, err)
}

// TestFileReader_ReadAllocationBound verifies per-event allocations stay bounded
// and do not grow with store size (O(1) working set per event).
func TestFileReader_ReadAllocationBound(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode")
	}

	const maxAllocsPerEvent = 15.0

	allocsPerEvent := func(eventCount int) float64 {
		dir := t.TempDir()
		writeSyntheticStore(t, dir, eventCount)
		reader := NewFileReader(dir, zap.NewNop())
		filter := wideFilter()
		allocs := testing.AllocsPerRun(3, func() {
			drainReader(t, reader, filter)
		})
		return allocs / float64(eventCount)
	}

	small := allocsPerEvent(1_000)
	large := allocsPerEvent(50_000)

	assert.LessOrEqual(t, small, maxAllocsPerEvent, "1k store: allocs/event must stay bounded")
	assert.LessOrEqual(t, large, maxAllocsPerEvent, "50k store: allocs/event must stay bounded")
	assert.InDelta(t, small, large, 1.0, "per-event allocs must not scale with store size")
}

func BenchmarkFileReader_Read(b *testing.B) {
	sizes := []int{1_000, 50_000}
	for _, n := range sizes {
		b.Run(fmt.Sprintf("events=%d", n), func(b *testing.B) {
			dir := b.TempDir()
			writeSyntheticStore(b, dir, n)
			reader := NewFileReader(dir, zap.NewNop())
			filter := wideFilter()

			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				drainReader(b, reader, filter)
			}
		})
	}
}
