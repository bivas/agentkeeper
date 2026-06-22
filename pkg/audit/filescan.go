package audit

import (
	"bufio"
	"container/heap"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

const maxScanTokenSize = 2 * 1024 * 1024 // ~1 MiB events with headroom

var auditFilePattern = regexp.MustCompile(`^audit-(\d{8})-\d{4,}\.jsonl$`)

// FileScanQuerier scans append-only JSON Lines audit files.
type FileScanQuerier struct {
	dir       string
	maxWindow time.Duration
	logger    *zap.Logger
	tracer    trace.Tracer

	queryTotal        metric.Int64Counter
	queryDuration     metric.Float64Histogram
	queryResults      metric.Int64Histogram
	queryFilesScanned metric.Int64Histogram
}

var _ Querier = (*FileScanQuerier)(nil)

// NewFileScanQuerier returns a Querier that reads audit files from dir.
// maxWindow is the configured query.max_window cap; values <= 0 fall back to MaxQueryWindow.
func NewFileScanQuerier(dir string, maxWindow time.Duration, logger *zap.Logger) (*FileScanQuerier, error) {
	if logger == nil {
		logger = zap.NewNop()
	}
	if maxWindow <= 0 { // defense-in-depth; Validate is the canonical guard
		maxWindow = MaxQueryWindow
	}

	q := &FileScanQuerier{
		dir:       dir,
		maxWindow: maxWindow,
		logger:    logger,
		tracer:    otel.Tracer(tracerName),
	}

	if err := q.initMetrics(); err != nil {
		return nil, fmt.Errorf("initializing query metrics: %w", err)
	}

	return q, nil
}

func (fsq *FileScanQuerier) initMetrics() error {
	meter := otel.Meter(meterName)

	var err error
	fsq.queryTotal, err = meter.Int64Counter("audit_query_total",
		metric.WithDescription("Total audit queries executed"),
		metric.WithUnit("{query}"))
	if err != nil {
		return err
	}

	fsq.queryDuration, err = meter.Float64Histogram("audit_query_duration_seconds",
		metric.WithDescription("End-to-end audit query latency"),
		metric.WithUnit("s"))
	if err != nil {
		return err
	}

	fsq.queryResults, err = meter.Int64Histogram("audit_query_results",
		metric.WithDescription("Number of events returned per query"),
		metric.WithUnit("{event}"))
	if err != nil {
		return err
	}

	fsq.queryFilesScanned, err = meter.Int64Histogram("audit_query_files_scanned",
		metric.WithDescription("Candidate audit files scanned per query"),
		metric.WithUnit("{file}"))
	if err != nil {
		return err
	}

	return nil
}

// Query scans audit files for events matching q.
func (fsq *FileScanQuerier) Query(ctx context.Context, q Query) (EventPage, error) {
	start := time.Now()
	mode := "backward"
	if q.Forward() {
		mode = "forward"
	}

	ctx, span := fsq.tracer.Start(ctx, "FileScanQuerier.Query",
		trace.WithAttributes(
			attribute.String("query.mode", mode),
		))
	defer span.End()

	if err := q.Validate(fsq.maxWindow); err != nil {
		fsq.recordRejected(ctx, mode, err)
		return EventPage{}, err
	}

	if q.Forward() {
		return fsq.queryForward(ctx, q, start, mode)
	}

	files, err := candidateFiles(fsq.dir, q.Start, q.End)
	if err != nil {
		fsq.recordError(ctx, mode, err)
		return EventPage{}, err
	}

	var cursorTs time.Time
	var cursorID string
	hasCursor := q.Cursor != ""
	if hasCursor {
		var err error
		cursorTs, cursorID, err = decodeCursor(q.Cursor)
		if err != nil {
			fsq.recordRejected(ctx, mode, err)
			return EventPage{}, err
		}
	}

	h := &backwardHeap{}
	heap.Init(h)

	for _, path := range files {
		if err := ctx.Err(); err != nil {
			fsq.recordError(ctx, mode, err)
			return EventPage{}, err
		}

		if err := fsq.scanFileBackward(ctx, q, path, h, hasCursor, cursorTs, cursorID); err != nil {
			fsq.recordError(ctx, mode, err)
			return EventPage{}, err
		}
	}

	items := drainBackwardHeap(h)
	page := buildBackwardPage(items, q.PageSize)

	elapsed := time.Since(start)
	page.ElapsedMS = elapsed.Milliseconds()

	fsq.recordCompleted(ctx, mode, q, len(files), int64(len(page.Items)), elapsed)
	span.SetAttributes(
		attribute.Int("query.files_scanned", len(files)),
		attribute.Int64("query.results", int64(len(page.Items))),
	)

	return page, nil
}

func (fsq *FileScanQuerier) queryForward(ctx context.Context, q Query, start time.Time, mode string) (EventPage, error) {
	markerTs, markerID, err := decodeCursor(q.AfterID)
	if err != nil {
		fsq.recordRejected(ctx, mode, err)
		return EventPage{}, err
	}

	files, err := candidateFiles(fsq.dir, q.Start, q.End)
	if err != nil {
		fsq.recordError(ctx, mode, err)
		return EventPage{}, err
	}

	h := &forwardHeap{}
	heap.Init(h)

	for _, path := range files {
		if err := ctx.Err(); err != nil {
			fsq.recordError(ctx, mode, err)
			return EventPage{}, err
		}

		if err := fsq.scanFileForward(ctx, q, path, h, markerTs, markerID); err != nil {
			fsq.recordError(ctx, mode, err)
			return EventPage{}, err
		}
	}

	items := drainForwardHeap(h)
	page := buildForwardPage(items, q.AfterID)

	elapsed := time.Since(start)
	page.ElapsedMS = elapsed.Milliseconds()

	fsq.recordCompleted(ctx, mode, q, len(files), int64(len(page.Items)), elapsed)
	trace.SpanFromContext(ctx).SetAttributes(
		attribute.Int("query.files_scanned", len(files)),
		attribute.Int64("query.results", int64(len(page.Items))),
	)

	return page, nil
}

type forwardHeap struct {
	items []PageItem
}

func (h forwardHeap) Len() int { return len(h.items) }

func (h forwardHeap) Less(i, j int) bool {
	a, b := h.items[i].Event, h.items[j].Event
	return greater(a.Timestamp, a.ID, b.Timestamp, b.ID)
}

func (h forwardHeap) Swap(i, j int) { h.items[i], h.items[j] = h.items[j], h.items[i] }

func (h *forwardHeap) Push(x any) {
	h.items = append(h.items, x.(PageItem))
}

func (h *forwardHeap) Pop() any {
	old := h.items
	n := len(old)
	item := old[n-1]
	h.items = old[:n-1]
	return item
}

func (fsq *FileScanQuerier) scanFileForward(
	ctx context.Context,
	q Query,
	path string,
	h *forwardHeap,
	markerTs time.Time,
	markerID string,
) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening audit file %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()

	reader := newLargeLineReader(f)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		line, err := readLine(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading audit file %s: %w", filepath.Base(path), err)
		}

		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			return fmt.Errorf("decoding event in %s: %w", filepath.Base(path), err)
		}

		considerForward(h, q, event, markerTs, markerID)
	}

	return nil
}

func considerForward(
	h *forwardHeap,
	q Query,
	event Event,
	markerTs time.Time,
	markerID string,
) {
	if !eventInWindow(event, q.Start, q.End) || !matchesFilters(q, event) {
		return
	}
	if !greater(event.Timestamp, event.ID, markerTs, markerID) {
		return
	}

	item := PageItem{Event: event}
	if h.Len() < q.PageSize {
		heap.Push(h, item)
		return
	}

	root := h.items[0].Event
	if greater(root.Timestamp, root.ID, event.Timestamp, event.ID) {
		heap.Pop(h)
		heap.Push(h, item)
	}
}

func drainForwardHeap(h *forwardHeap) []Event {
	n := h.Len()
	if n == 0 {
		return nil
	}

	items := make([]Event, n)
	for i := n - 1; i >= 0; i-- {
		item := heap.Pop(h).(PageItem)
		items[i] = item.Event
	}
	return items
}

func buildForwardPage(items []Event, marker string) EventPage {
	if len(items) == 0 {
		return EventPage{Items: []Event{}, NextCursor: marker}
	}

	page := EventPage{Items: items}
	newest := items[len(items)-1]
	page.NextCursor = encodeCursor(newest.Timestamp, newest.ID)
	return page
}

func greater(tsA time.Time, idA string, tsB time.Time, idB string) bool {
	return less(tsB, idB, tsA, idA)
}

type backwardHeap struct {
	items []PageItem
}

func (h backwardHeap) Len() int { return len(h.items) }

func (h backwardHeap) Less(i, j int) bool {
	a, b := h.items[i].Event, h.items[j].Event
	return less(a.Timestamp, a.ID, b.Timestamp, b.ID)
}

func (h backwardHeap) Swap(i, j int) { h.items[i], h.items[j] = h.items[j], h.items[i] }

func (h *backwardHeap) Push(x any) {
	h.items = append(h.items, x.(PageItem))
}

func (h *backwardHeap) Pop() any {
	old := h.items
	n := len(old)
	item := old[n-1]
	h.items = old[:n-1]
	return item
}

func (fsq *FileScanQuerier) scanFileBackward(
	ctx context.Context,
	q Query,
	path string,
	h *backwardHeap,
	hasCursor bool,
	cursorTs time.Time,
	cursorID string,
) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening audit file %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()

	reader := newLargeLineReader(f)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		line, err := readLine(reader)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading audit file %s: %w", filepath.Base(path), err)
		}

		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			return fmt.Errorf("decoding event in %s: %w", filepath.Base(path), err)
		}

		considerBackward(h, q, event, hasCursor, cursorTs, cursorID)
	}

	return nil
}

func considerBackward(
	h *backwardHeap,
	q Query,
	event Event,
	hasCursor bool,
	cursorTs time.Time,
	cursorID string,
) {
	if !eventInWindow(event, q.Start, q.End) || !matchesFilters(q, event) {
		return
	}
	if hasCursor && !less(event.Timestamp, event.ID, cursorTs, cursorID) {
		return
	}

	item := PageItem{Event: event}
	if h.Len() < q.PageSize {
		heap.Push(h, item)
		return
	}

	root := h.items[0].Event
	if less(root.Timestamp, root.ID, event.Timestamp, event.ID) {
		heap.Pop(h)
		heap.Push(h, item)
	}
}

func drainBackwardHeap(h *backwardHeap) []Event {
	n := h.Len()
	if n == 0 {
		return nil
	}

	items := make([]Event, n)
	for i := n - 1; i >= 0; i-- {
		item := heap.Pop(h).(PageItem)
		items[i] = item.Event
	}
	return items
}

func buildBackwardPage(items []Event, pageSize int) EventPage {
	if len(items) == 0 {
		return EventPage{Items: []Event{}}
	}

	page := EventPage{Items: items}
	if len(items) == pageSize {
		oldest := items[len(items)-1]
		page.NextCursor = encodeCursor(oldest.Timestamp, oldest.ID)
	}
	return page
}

func (fsq *FileScanQuerier) recordRejected(ctx context.Context, mode string, err error) {
	fsq.queryTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("status", "rejected"),
		attribute.String("mode", mode),
	))
	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	fsq.logger.Warn("audit.query.rejected", zap.Error(err))
}

func (fsq *FileScanQuerier) recordError(ctx context.Context, mode string, err error) {
	fsq.queryTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("status", "error"),
		attribute.String("mode", mode),
	))
	span := trace.SpanFromContext(ctx)
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	fsq.logger.Error("audit.query.error", zap.Error(err))
}

func (fsq *FileScanQuerier) recordCompleted(ctx context.Context, mode string, q Query, files int, results int64, elapsed time.Duration) {
	fsq.queryTotal.Add(ctx, 1, metric.WithAttributes(
		attribute.String("status", "ok"),
		attribute.String("mode", mode),
	))
	fsq.queryDuration.Record(ctx, elapsed.Seconds())
	fsq.queryResults.Record(ctx, results)
	fsq.queryFilesScanned.Record(ctx, int64(files))

	fsq.logger.Info("audit.query.completed",
		zap.String("mode", mode),
		zap.Time("start", q.Start),
		zap.Time("end", q.End),
		zap.Int("filter_count", countActiveFilters(q)),
		zap.Int("files_scanned", files),
		zap.Int64("result_count", results),
		zap.Int64("elapsed_ms", elapsed.Milliseconds()),
	)
}

func countActiveFilters(q Query) int {
	n := 0
	if q.ActorType != "" {
		n++
	}
	if q.ActorID != "" {
		n++
	}
	if q.ActorName != "" {
		n++
	}
	if q.Action != "" {
		n++
	}
	if q.TargetType != "" {
		n++
	}
	if q.TargetID != "" {
		n++
	}
	if q.TargetName != "" {
		n++
	}
	if q.ResultStatus != "" {
		n++
	}
	if q.CorrelationID != "" {
		n++
	}
	if q.SourceService != "" {
		n++
	}
	return n
}

func candidateFiles(dir string, start, end time.Time) ([]string, error) {
	startDate := utcDate(start)
	endDate := utcDate(end)

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("reading audit dir: %w", err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		matches := auditFilePattern.FindStringSubmatch(entry.Name())
		if matches == nil {
			continue
		}

		fileDate := matches[1]
		if fileDate < startDate || fileDate > endDate {
			continue
		}

		files = append(files, filepath.Join(dir, entry.Name()))
	}

	return files, nil
}

func utcDate(t time.Time) string {
	return t.UTC().Format("20060102")
}

func eventInWindow(e Event, start, end time.Time) bool {
	ts := e.Timestamp.UTC()
	return !ts.Before(start.UTC()) && !ts.After(end.UTC())
}

func matchesFilters(q Query, e Event) bool {
	if q.ActorType != "" && e.Actor.Type != q.ActorType {
		return false
	}
	if q.ActorID != "" && e.Actor.ID != q.ActorID {
		return false
	}
	if q.ActorName != "" && e.Actor.Name != q.ActorName {
		return false
	}
	if q.Action != "" && e.Action != q.Action {
		return false
	}
	if q.TargetType != "" && e.Target.Type != q.TargetType {
		return false
	}
	if q.TargetID != "" && e.Target.ID != q.TargetID {
		return false
	}
	if q.TargetName != "" && e.Target.Name != q.TargetName {
		return false
	}
	if q.ResultStatus != "" && e.Result.Status != q.ResultStatus {
		return false
	}
	if q.CorrelationID != "" && e.CorrelationID != q.CorrelationID {
		return false
	}
	if q.SourceService != "" && e.Source.Service != q.SourceService {
		return false
	}
	return true
}

func newLargeLineReader(r io.Reader) *bufio.Reader {
	return bufio.NewReaderSize(r, maxScanTokenSize)
}

func readLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadBytes('\n')
	if err != nil {
		if err == io.EOF && len(line) > 0 {
			return bytesTrimNewline(line), nil
		}
		return nil, err
	}
	return bytesTrimNewline(line), nil
}

func bytesTrimNewline(b []byte) []byte {
	return []byte(strings.TrimSuffix(string(b), "\n"))
}
