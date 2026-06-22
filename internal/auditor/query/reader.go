package query

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

// maxLineBytes is the JSONL scanner token limit. Ingest accepts events up to 1 MiB;
// 2 MiB leaves headroom above bufio's default 64 KiB cap.
const maxLineBytes = 2 * 1024 * 1024

func newEventLineScanner(r io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	return scanner
}

// YieldFunc is invoked for each matching event during a read scan.
type YieldFunc func(ev audit.Event, raw []byte) error

// Reader streams matching audit events in chronological order.
type Reader interface {
	// Probe checks whether the audit store is accessible without reading any events.
	// It returns a non-nil error if the store is unavailable (e.g. missing or
	// inaccessible output directory), allowing callers to return 503 before
	// committing response headers.
	Probe(ctx context.Context) error
	Read(ctx context.Context, f Filter, yield YieldFunc) error
}

const auditFilePattern = "audit-*.jsonl"

// FileReader scans append-only JSONL audit files under outputDir.
type FileReader struct {
	outputDir string
	logger    *zap.Logger
}

// NewFileReader constructs a FileReader over the given audit output directory.
func NewFileReader(outputDir string, logger *zap.Logger) *FileReader {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &FileReader{outputDir: outputDir, logger: logger}
}

// Probe verifies that the output directory is accessible. Returns a non-nil error
// if the directory does not exist or cannot be stat'd.
func (r *FileReader) Probe(_ context.Context) error {
	if _, err := os.Stat(r.outputDir); err != nil {
		return fmt.Errorf("audit store unavailable: %w", err)
	}
	return nil
}

// Read scans matching events in file-name order, invoking yield for each match.
//
// Memory contract: working set is O(1) per event — one bufio.Scanner line buffer,
// one decoded audit.Event, and one raw-line copy passed to yield. The reader never
// accumulates the full result set. Per-event allocation bounds are asserted in
// TestFileReader_ReadAllocationBound and BenchmarkFileReader_Read.
func (r *FileReader) Read(ctx context.Context, f Filter, yield YieldFunc) error {
	files, err := filepath.Glob(filepath.Join(r.outputDir, auditFilePattern))
	if err != nil {
		return fmt.Errorf("listing audit files: %w", err)
	}
	sort.Strings(files)

	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if fileDateOutsideWindow(path, f) {
			continue
		}
		if err := r.scanFile(ctx, path, f, yield); err != nil {
			return err
		}
	}
	return nil
}

// parseAuditFileDate extracts the YYYYMMDD calendar date from audit-YYYYMMDD-NNNN.jsonl.
func parseAuditFileDate(path string) (time.Time, bool) {
	base := filepath.Base(path)
	if !strings.HasPrefix(base, "audit-") || !strings.HasSuffix(base, ".jsonl") {
		return time.Time{}, false
	}
	stem := strings.TrimSuffix(strings.TrimPrefix(base, "audit-"), ".jsonl")
	datePart, _, ok := strings.Cut(stem, "-")
	if !ok || len(datePart) != 8 {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102", datePart)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// fileDateOutsideWindow reports whether the file's calendar day cannot contain any
// event in [f.Start, f.End]. Per-event timestamp matching remains authoritative.
func fileDateOutsideWindow(path string, f Filter) bool {
	fileDate, ok := parseAuditFileDate(path)
	if !ok {
		return false
	}
	startDay := time.Date(f.Start.UTC().Year(), f.Start.UTC().Month(), f.Start.UTC().Day(), 0, 0, 0, 0, time.UTC)
	endDay := time.Date(f.End.UTC().Year(), f.End.UTC().Month(), f.End.UTC().Day(), 0, 0, 0, 0, time.UTC)
	return fileDate.Before(startDay) || fileDate.After(endDay)
}

func (r *FileReader) scanFile(ctx context.Context, path string, f Filter, yield YieldFunc) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer func() {
		if cerr := file.Close(); cerr != nil {
			r.logger.Warn("audit.export.file_close_failed",
				zap.String("file", path),
				zap.Error(cerr),
			)
		}
	}()

	scanner := newEventLineScanner(file)
	lineNum := 0
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		lineNum++
		raw := scanner.Bytes()
		if len(raw) == 0 {
			continue
		}

		var ev audit.Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			r.logger.Warn("audit.export.bad_line_skipped",
				zap.String("file", path),
				zap.Int("line", lineNum),
				zap.Error(err),
			)
			continue
		}

		if !f.Matches(ev) {
			continue
		}

		rawCopy := append([]byte(nil), raw...)
		if err := yield(ev, rawCopy); err != nil {
			return err
		}
	}

	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			r.logger.Error("audit.export.line_too_long",
				zap.String("file", path),
				zap.Int("line", lineNum+1),
				zap.Int("max_line_bytes", maxLineBytes),
				zap.Error(err),
			)
			return fmt.Errorf("reading %s: line exceeds %d byte limit: %w", path, maxLineBytes, err)
		}
		if strings.Contains(err.Error(), "unexpected EOF") {
			r.logger.Warn("audit.export.bad_line_skipped",
				zap.String("file", path),
				zap.Int("line", lineNum+1),
				zap.Error(err),
			)
			return nil
		}
		return fmt.Errorf("reading %s: %w", path, err)
	}
	return nil
}
