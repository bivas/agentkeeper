package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func writeAuditFile(t *testing.T, dir, date string, seq int, lines ...string) string {
	t.Helper()
	name := fmt.Sprintf("audit-%s-%04d.jsonl", date, seq)
	path := filepath.Join(dir, name)
	content := strings.Join(lines, "\n")
	if content != "" {
		content += "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(content), 0o640))
	return path
}

func sampleEvent() Event {
	return Event{
		ID:            "evt-001",
		Timestamp:     time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC),
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor: Actor{
			ID:   "actor-1",
			Type: ActorTypeAgent,
			Name: "AgentOne",
		},
		Target: Target{
			ID:   "target-1",
			Type: TargetTypeSecret,
			Name: "SecretOne",
		},
		Result:        Result{Status: ResultStatusSuccess},
		Source:        Source{Service: "secret-broker", Instance: "pod-1"},
		CorrelationID: "corr-abc",
	}
}

func eventLine(t *testing.T, e Event) string {
	t.Helper()
	data, err := json.Marshal(e)
	require.NoError(t, err)
	return string(data)
}

// T007: candidate-file selection, filter predicate, in-window check, large lines.
func TestCandidateFiles_PrunesByUTCDate(t *testing.T) {
	dir := t.TempDir()

	writeAuditFile(t, dir, "20260614", 1, `{}`)
	writeAuditFile(t, dir, "20260615", 1, `{}`)
	writeAuditFile(t, dir, "20260616", 1, `{}`)
	writeAuditFile(t, dir, "20260617", 1, `{}`)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "other.txt"), []byte("x"), 0o640))

	start := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 16, 23, 59, 59, 0, time.UTC)

	files, err := candidateFiles(dir, start, end)
	require.NoError(t, err)

	names := make([]string, len(files))
	for i, f := range files {
		names[i] = filepath.Base(f)
	}
	assert.Equal(t, []string{
		"audit-20260615-0001.jsonl",
		"audit-20260616-0001.jsonl",
	}, names)
}

func TestEventInWindow_InclusiveBounds(t *testing.T) {
	start := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 15, 18, 0, 0, 0, time.UTC)

	assert.True(t, eventInWindow(Event{Timestamp: start}, start, end))
	assert.True(t, eventInWindow(Event{Timestamp: end}, start, end))
	assert.False(t, eventInWindow(Event{Timestamp: start.Add(-time.Nanosecond)}, start, end))
	assert.False(t, eventInWindow(Event{Timestamp: end.Add(time.Nanosecond)}, start, end))
}

func TestMatchesFilters_ANDSemantics(t *testing.T) {
	base := sampleEvent()
	start := base.Timestamp.Add(-time.Hour)
	end := base.Timestamp.Add(time.Hour)

	t.Run("empty filters match", func(t *testing.T) {
		q := Query{Start: start, End: end}
		assert.True(t, matchesFilters(q, base))
	})

	filterCases := []struct {
		name   string
		mutate func(*Query)
		event  Event
		match  bool
	}{
		{
			name:   "actor type match",
			mutate: func(q *Query) { q.ActorType = ActorTypeAgent },
			event:  base,
			match:  true,
		},
		{
			name:   "actor type exclude",
			mutate: func(q *Query) { q.ActorType = ActorTypeClient },
			event:  base,
			match:  false,
		},
		{
			name:   "actor id match",
			mutate: func(q *Query) { q.ActorID = "actor-1" },
			event:  base,
			match:  true,
		},
		{
			name:   "actor id exclude",
			mutate: func(q *Query) { q.ActorID = "other" },
			event:  base,
			match:  false,
		},
		{
			name:   "actor name match",
			mutate: func(q *Query) { q.ActorName = "AgentOne" },
			event:  base,
			match:  true,
		},
		{
			name:   "actor name exclude",
			mutate: func(q *Query) { q.ActorName = "Other" },
			event:  base,
			match:  false,
		},
		{
			name:   "action match",
			mutate: func(q *Query) { q.Action = "secret.read" },
			event:  base,
			match:  true,
		},
		{
			name:   "action exclude",
			mutate: func(q *Query) { q.Action = "secret.write" },
			event:  base,
			match:  false,
		},
		{
			name:   "target type match",
			mutate: func(q *Query) { q.TargetType = TargetTypeSecret },
			event:  base,
			match:  true,
		},
		{
			name:   "target type exclude",
			mutate: func(q *Query) { q.TargetType = TargetTypeClient },
			event:  base,
			match:  false,
		},
		{
			name:   "target id match",
			mutate: func(q *Query) { q.TargetID = "target-1" },
			event:  base,
			match:  true,
		},
		{
			name:   "target id exclude",
			mutate: func(q *Query) { q.TargetID = "other" },
			event:  base,
			match:  false,
		},
		{
			name:   "target name match",
			mutate: func(q *Query) { q.TargetName = "SecretOne" },
			event:  base,
			match:  true,
		},
		{
			name:   "target name exclude",
			mutate: func(q *Query) { q.TargetName = "Other" },
			event:  base,
			match:  false,
		},
		{
			name:   "result status match",
			mutate: func(q *Query) { q.ResultStatus = ResultStatusSuccess },
			event:  base,
			match:  true,
		},
		{
			name:   "result status exclude",
			mutate: func(q *Query) { q.ResultStatus = ResultStatusDenied },
			event:  base,
			match:  false,
		},
		{
			name:   "correlation id match",
			mutate: func(q *Query) { q.CorrelationID = "corr-abc" },
			event:  base,
			match:  true,
		},
		{
			name:   "correlation id exclude",
			mutate: func(q *Query) { q.CorrelationID = "other" },
			event:  base,
			match:  false,
		},
		{
			name:   "source service match",
			mutate: func(q *Query) { q.SourceService = "secret-broker" },
			event:  base,
			match:  true,
		},
		{
			name:   "source service exclude",
			mutate: func(q *Query) { q.SourceService = "other" },
			event:  base,
			match:  false,
		},
	}

	for _, tc := range filterCases {
		t.Run(tc.name, func(t *testing.T) {
			q := Query{Start: start, End: end}
			tc.mutate(&q)
			assert.Equal(t, tc.match, matchesFilters(q, tc.event))
		})
	}

	t.Run("multiple filters AND", func(t *testing.T) {
		q := Query{
			Start:         start,
			End:           end,
			ActorType:     ActorTypeAgent,
			Action:        "secret.read",
			SourceService: "secret-broker",
		}
		assert.True(t, matchesFilters(q, base))

		q.ActorType = ActorTypeClient
		assert.False(t, matchesFilters(q, base))
	})
}

func TestReadLineFromFile_LargeEventLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.jsonl")

	padding := strings.Repeat("x", 1024*1024)
	line := fmt.Sprintf(`{"id":"large","timestamp":"2026-06-15T12:00:00Z","schemaVersion":"1.0","action":"secret.read","actor":{"id":"a","type":"agent"},"target":{"id":"t","type":"secret"},"result":{"status":"success"},"source":{"service":"s"},"metadata":{"pad":"%s"}}`, padding)

	require.NoError(t, os.WriteFile(path, []byte(line+"\n"), 0o640))

	f, err := os.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })

	reader := newLargeLineReader(f)
	got, err := readLine(reader)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(got), 1024*1024)

	var ev Event
	require.NoError(t, json.Unmarshal(got, &ev))
	assert.Equal(t, "large", ev.ID)
}

func newTestQuerier(t *testing.T, dir string) *FileScanQuerier {
	t.Helper()
	q, err := NewFileScanQuerier(dir, MaxQueryWindow, zap.NewNop())
	require.NoError(t, err)
	return q
}

func queryWindow(base time.Time) (time.Time, time.Time) {
	return base.Add(-time.Hour), base.Add(time.Hour)
}

func writeEventsToFile(t *testing.T, dir string, events ...Event) {
	t.Helper()
	if len(events) == 0 {
		return
	}
	date := events[0].Timestamp.UTC().Format("20060102")
	lines := make([]string, len(events))
	for i, e := range events {
		lines[i] = eventLine(t, e)
	}
	writeAuditFile(t, dir, date, 1, lines...)
}

// T013: backward ordering, tiebreak, cursor pagination, bounded heap, empty match.
func TestFileScanQuerier_BackwardOrder(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	events := []Event{
		{ID: "evt-c", Timestamp: base.Add(2 * time.Minute), SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
		{ID: "evt-a", Timestamp: base, SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
		{ID: "evt-b", Timestamp: base.Add(time.Minute), SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base.Add(time.Minute))
	q, err := newTestQuerier(t, dir).Query(t.Context(), Query{Start: start, End: end, PageSize: 10})
	require.NoError(t, err)
	require.Len(t, q.Items, 3)
	assert.Equal(t, []string{"evt-c", "evt-b", "evt-a"}, idsOf(q.Items))
}

func TestFileScanQuerier_BackwardTiebreakByID(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	events := []Event{
		{ID: "evt-z", Timestamp: ts, SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
		{ID: "evt-a", Timestamp: ts, SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
		{ID: "evt-m", Timestamp: ts, SchemaVersion: "1.0", Action: "a.read", Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret}, Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"}},
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(ts)
	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{Start: start, End: end, PageSize: 10})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, []string{"evt-z", "evt-m", "evt-a"}, idsOf(page.Items))
}

func TestFileScanQuerier_BackwardCursorPagination(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	var events []Event
	for i := 0; i < 7; i++ {
		events = append(events, Event{
			ID:            fmt.Sprintf("evt-%02d", i),
			Timestamp:     base.Add(time.Duration(i) * time.Minute),
			SchemaVersion: "1.0",
			Action:        "a.read",
			Actor:         Actor{ID: "a", Type: ActorTypeAgent},
			Target:        Target{ID: "t", Type: TargetTypeSecret},
			Result:        Result{Status: ResultStatusSuccess},
			Source:        Source{Service: "svc"},
		})
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base.Add(3 * time.Minute))
	querier := newTestQuerier(t, dir)

	var cursor string
	var collected []string
	for {
		page, err := querier.Query(t.Context(), Query{
			Start:    start,
			End:      end,
			PageSize: 2,
			Cursor:   cursor,
		})
		require.NoError(t, err)
		for _, item := range page.Items {
			collected = append(collected, item.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}

	assert.Equal(t, []string{"evt-06", "evt-05", "evt-04", "evt-03", "evt-02", "evt-01", "evt-00"}, collected)
	assert.Equal(t, len(collected), len(uniqueStrings(collected)), "cursor walk must not duplicate events")
}

func TestFileScanQuerier_BackwardBoundedHeap(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	var events []Event
	for i := 0; i < 10; i++ {
		events = append(events, Event{
			ID:            fmt.Sprintf("evt-%02d", i),
			Timestamp:     base.Add(time.Duration(i) * time.Second),
			SchemaVersion: "1.0",
			Action:        "a.read",
			Actor:         Actor{ID: "a", Type: ActorTypeAgent},
			Target:        Target{ID: "t", Type: TargetTypeSecret},
			Result:        Result{Status: ResultStatusSuccess},
			Source:        Source{Service: "svc"},
		})
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base.Add(5 * time.Second))
	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{Start: start, End: end, PageSize: 3})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, []string{"evt-09", "evt-08", "evt-07"}, idsOf(page.Items))
	assert.NotEmpty(t, page.NextCursor)
}

func TestFileScanQuerier_BackwardEmptyMatch(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	writeEventsToFile(t, dir, sampleEvent())

	start, end := queryWindow(base)
	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start:        start,
		End:          end,
		PageSize:     10,
		ResultStatus: ResultStatusDenied,
	})
	require.NoError(t, err)
	assert.Empty(t, page.Items)
	assert.Empty(t, page.NextCursor)
	assert.GreaterOrEqual(t, page.ElapsedMS, int64(0))
}

func idsOf(events []Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.ID
	}
	return out
}

func uniqueStrings(in []string) map[string]struct{} {
	out := make(map[string]struct{}, len(in))
	for _, s := range in {
		out[s] = struct{}{}
	}
	return out
}

func appendEventsToFile(t *testing.T, dir string, events ...Event) {
	t.Helper()
	if len(events) == 0 {
		return
	}
	date := events[0].Timestamp.UTC().Format("20060102")
	path := filepath.Join(dir, fmt.Sprintf("audit-%s-%04d.jsonl", date, 1))
	var b strings.Builder
	for _, e := range events {
		b.WriteString(eventLine(t, e))
		b.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o640)
	require.NoError(t, err)
	_, err = f.WriteString(b.String())
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

func markerFor(event Event) string {
	return encodeCursor(event.Timestamp, event.ID)
}

func minimalEvent(id string, ts time.Time) Event {
	return Event{
		ID:            id,
		Timestamp:     ts,
		SchemaVersion: "1.0",
		Action:        "a.read",
		Actor:         Actor{ID: "a", Type: ActorTypeAgent},
		Target:        Target{ID: "t", Type: TargetTypeSecret},
		Result:        Result{Status: ResultStatusSuccess},
		Source:        Source{Service: "svc"},
	}
}

// T022: forward mode ordering, bounded heap, empty poll echo, sequential exactly-once.
func TestFileScanQuerier_ForwardStrictlyAfterMarkerAscending(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	events := []Event{
		minimalEvent("evt-a", base),
		minimalEvent("evt-b", base.Add(time.Minute)),
		minimalEvent("evt-c", base.Add(2*time.Minute)),
		minimalEvent("evt-d", base.Add(3*time.Minute)),
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base.Add(2 * time.Minute))
	marker := markerFor(events[1]) // evt-b

	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start: start, End: end, PageSize: 10, AfterID: marker,
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	assert.Equal(t, []string{"evt-c", "evt-d"}, idsOf(page.Items))
}

func TestFileScanQuerier_ForwardBoundedHeapKeepsSmallest(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	var events []Event
	for i := 0; i < 10; i++ {
		events = append(events, minimalEvent(fmt.Sprintf("evt-%02d", i), base.Add(time.Duration(i)*time.Second)))
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base.Add(5 * time.Second))
	marker := markerFor(minimalEvent("before", base.Add(-time.Minute)))

	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start: start, End: end, PageSize: 3, AfterID: marker,
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)
	assert.Equal(t, []string{"evt-00", "evt-01", "evt-02"}, idsOf(page.Items))
}

func TestFileScanQuerier_ForwardEmptyPollEchoesMarker(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	events := []Event{
		minimalEvent("evt-a", base),
		minimalEvent("evt-b", base.Add(time.Minute)),
	}
	writeEventsToFile(t, dir, events...)

	start, end := queryWindow(base)
	marker := markerFor(events[1])

	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start: start, End: end, PageSize: 10, AfterID: marker,
	})
	require.NoError(t, err)
	assert.Empty(t, page.Items)
	assert.Equal(t, marker, page.NextCursor)
}

func TestFileScanQuerier_ForwardSequentialPollsExactlyOnce(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	initial := []Event{
		minimalEvent("evt-0", base),
		minimalEvent("evt-1", base.Add(time.Minute)),
	}
	writeEventsToFile(t, dir, initial...)

	start, end := queryWindow(base.Add(time.Hour))
	querier := newTestQuerier(t, dir)
	marker := markerFor(initial[1])

	page1, err := querier.Query(t.Context(), Query{
		Start: start, End: end, PageSize: 10, AfterID: marker,
	})
	require.NoError(t, err)
	assert.Empty(t, page1.Items)
	assert.Equal(t, marker, page1.NextCursor)

	appendEventsToFile(t, dir,
		minimalEvent("evt-2", base.Add(2*time.Minute)),
		minimalEvent("evt-3", base.Add(3*time.Minute)),
	)

	page2, err := querier.Query(t.Context(), Query{
		Start: start, End: end, PageSize: 10, AfterID: marker,
	})
	require.NoError(t, err)
	require.Len(t, page2.Items, 2)
	assert.Equal(t, []string{"evt-2", "evt-3"}, idsOf(page2.Items))
	assert.Equal(t, markerFor(page2.Items[1]), page2.NextCursor)

	page3, err := querier.Query(t.Context(), Query{
		Start: start, End: end, PageSize: 10, AfterID: page2.NextCursor,
	})
	require.NoError(t, err)
	assert.Empty(t, page3.Items)
	assert.Equal(t, page2.NextCursor, page3.NextCursor)

	collected := append(idsOf(page2.Items), idsOf(page3.Items)...)
	assert.Equal(t, []string{"evt-2", "evt-3"}, collected)
	assert.Equal(t, len(collected), len(uniqueStrings(collected)))
}

// T027: US3 — engine-level filter precision, AND combinations, correlation grouping.
// Predicate-level coverage for all 11 filters is in TestMatchesFilters_ANDSemantics (T007).

func us3FilterEvents(base time.Time) []Event {
	return []Event{
		{
			ID: "evt-alpha", Timestamp: base, SchemaVersion: "1.0", Action: "secret.read",
			Actor:  Actor{ID: "actor-1", Type: ActorTypeAgent, Name: "AgentOne"},
			Target: Target{ID: "target-1", Type: TargetTypeSecret, Name: "SecretOne"},
			Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "broker-a"},
			CorrelationID: "corr-group-a",
		},
		{
			ID: "evt-beta", Timestamp: base.Add(time.Minute), SchemaVersion: "1.0", Action: "session.create",
			Actor:  Actor{ID: "actor-2", Type: ActorTypeClient, Name: "ClientTwo"},
			Target: Target{ID: "target-2", Type: TargetTypeClient, Name: "ClientTwo"},
			Result: Result{Status: ResultStatusDenied}, Source: Source{Service: "broker-b"},
			CorrelationID: "corr-group-a",
		},
		{
			ID: "evt-gamma", Timestamp: base.Add(2 * time.Minute), SchemaVersion: "1.0", Action: "secret.write",
			Actor:  Actor{ID: "actor-3", Type: ActorTypeAgent, Name: "AgentThree"},
			Target: Target{ID: "target-3", Type: TargetTypeSecret, Name: "SecretThree"},
			Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "broker-a"},
			CorrelationID: "corr-group-b",
		},
	}
}

func TestFileScanQuerier_US3_IndividualFilters(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	events := us3FilterEvents(base)
	writeEventsToFile(t, dir, events...)
	start, end := queryWindow(base.Add(time.Minute))
	querier := newTestQuerier(t, dir)

	filterCases := []struct {
		name    string
		query   Query
		wantIDs []string
		exclude string
	}{
		{
			name:    "actor_type",
			query:   Query{Start: start, End: end, PageSize: 10, ActorType: ActorTypeAgent},
			wantIDs: []string{"evt-gamma", "evt-alpha"},
			exclude: "evt-beta",
		},
		{
			name:    "actor_id",
			query:   Query{Start: start, End: end, PageSize: 10, ActorID: "actor-2"},
			wantIDs: []string{"evt-beta"},
			exclude: "evt-alpha",
		},
		{
			name:    "actor_name",
			query:   Query{Start: start, End: end, PageSize: 10, ActorName: "AgentThree"},
			wantIDs: []string{"evt-gamma"},
			exclude: "evt-beta",
		},
		{
			name:    "action",
			query:   Query{Start: start, End: end, PageSize: 10, Action: "session.create"},
			wantIDs: []string{"evt-beta"},
			exclude: "evt-alpha",
		},
		{
			name:    "target_type",
			query:   Query{Start: start, End: end, PageSize: 10, TargetType: TargetTypeClient},
			wantIDs: []string{"evt-beta"},
			exclude: "evt-alpha",
		},
		{
			name:    "target_id",
			query:   Query{Start: start, End: end, PageSize: 10, TargetID: "target-3"},
			wantIDs: []string{"evt-gamma"},
			exclude: "evt-alpha",
		},
		{
			name:    "target_name",
			query:   Query{Start: start, End: end, PageSize: 10, TargetName: "SecretOne"},
			wantIDs: []string{"evt-alpha"},
			exclude: "evt-beta",
		},
		{
			name:    "result_status",
			query:   Query{Start: start, End: end, PageSize: 10, ResultStatus: ResultStatusDenied},
			wantIDs: []string{"evt-beta"},
			exclude: "evt-alpha",
		},
		{
			name:    "correlation_id",
			query:   Query{Start: start, End: end, PageSize: 10, CorrelationID: "corr-group-b"},
			wantIDs: []string{"evt-gamma"},
			exclude: "evt-alpha",
		},
		{
			name:    "source_service",
			query:   Query{Start: start, End: end, PageSize: 10, SourceService: "broker-b"},
			wantIDs: []string{"evt-beta"},
			exclude: "evt-alpha",
		},
	}

	for _, tc := range filterCases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := querier.Query(t.Context(), tc.query)
			require.NoError(t, err)
			assert.ElementsMatch(t, tc.wantIDs, idsOf(page.Items))

			nonMatch := tc.query
			switch tc.name {
			case "actor_type":
				nonMatch.ActorType = ActorTypeClient
				nonMatch.ActorID = "actor-1"
			case "actor_id":
				nonMatch.ActorID = "missing"
			case "actor_name":
				nonMatch.ActorName = "missing"
			case "action":
				nonMatch.Action = "missing.action"
			case "target_type":
				nonMatch.TargetType = TargetTypeSecret
				nonMatch.TargetID = "target-2"
			case "target_id":
				nonMatch.TargetID = "missing"
			case "target_name":
				nonMatch.TargetName = "missing"
			case "result_status":
				nonMatch.ResultStatus = ResultStatusSuccess
				nonMatch.ActorID = "actor-2"
			case "correlation_id":
				nonMatch.CorrelationID = "corr-missing"
			case "source_service":
				nonMatch.SourceService = "missing"
			}

			excluded, err := querier.Query(t.Context(), nonMatch)
			require.NoError(t, err)
			assert.NotContains(t, idsOf(excluded.Items), tc.exclude)
		})
	}
}

func TestFileScanQuerier_US3_MultiFilterAND(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	writeEventsToFile(t, dir, us3FilterEvents(base)...)
	start, end := queryWindow(base.Add(time.Minute))

	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start:         start,
		End:           end,
		PageSize:      10,
		ActorType:     ActorTypeAgent,
		Action:        "secret.read",
		ResultStatus:  ResultStatusSuccess,
		SourceService: "broker-a",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"evt-alpha"}, idsOf(page.Items))

	page, err = newTestQuerier(t, dir).Query(t.Context(), Query{
		Start:         start,
		End:           end,
		PageSize:      10,
		ActorType:     ActorTypeAgent,
		SourceService: "broker-a",
		ResultStatus:  ResultStatusDenied,
	})
	require.NoError(t, err)
	assert.Empty(t, page.Items)
}

func TestFileScanQuerier_US3_CorrelationIDGrouping(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	writeEventsToFile(t, dir, us3FilterEvents(base)...)
	start, end := queryWindow(base.Add(time.Minute))

	page, err := newTestQuerier(t, dir).Query(t.Context(), Query{
		Start:         start,
		End:           end,
		PageSize:      10,
		CorrelationID: "corr-group-a",
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"evt-alpha", "evt-beta"}, idsOf(page.Items))

	outOfWindow := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	writeAuditFile(t, dir, outOfWindow.UTC().Format("20060102"), 2,
		eventLine(t, Event{
			ID: "evt-outside", Timestamp: outOfWindow, SchemaVersion: "1.0", Action: "a.read",
			Actor: Actor{ID: "a", Type: ActorTypeAgent}, Target: Target{ID: "t", Type: TargetTypeSecret},
			Result: Result{Status: ResultStatusSuccess}, Source: Source{Service: "svc"},
			CorrelationID: "corr-group-a",
		}),
	)

	page, err = newTestQuerier(t, dir).Query(t.Context(), Query{
		Start:         start,
		End:           end,
		PageSize:      10,
		CorrelationID: "corr-group-a",
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"evt-alpha", "evt-beta"}, idsOf(page.Items))
}
