package query

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

// YieldFunc is invoked for each matching event during a read scan.
type YieldFunc func(ev audit.Event, raw []byte) error

// Reader streams matching audit events in chronological order.
type Reader interface {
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
		if err := r.scanFile(ctx, path, f, yield); err != nil {
			return err
		}
	}
	return nil
}

func (r *FileReader) scanFile(ctx context.Context, path string, f Filter, yield YieldFunc) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("opening %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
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
