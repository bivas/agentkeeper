//nolint:revive // transport package intentionally named http
package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/bivas/agentkeeper/internal/auditor/export"
	"github.com/bivas/agentkeeper/internal/auditor/query"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.uber.org/zap"
)

var exportMeter = otel.Meter("agentkeeper/auditor/export")

var (
	exportRequestsTotal metric.Int64Counter
	exportRowsTotal     metric.Int64Counter
	exportDurationHist  metric.Float64Histogram
)

func init() {
	exportRequestsTotal, _ = exportMeter.Int64Counter(
		"audit_export_requests_total",
		metric.WithDescription("Total audit export requests by format and outcome"),
		metric.WithUnit("{request}"),
	)
	exportRowsTotal, _ = exportMeter.Int64Counter(
		"audit_export_rows_total",
		metric.WithDescription("Total audit events emitted by export format"),
		metric.WithUnit("{row}"),
	)
	exportDurationHist, _ = exportMeter.Float64Histogram(
		"audit_export_duration_seconds",
		metric.WithDescription("End-to-end audit export stream duration in seconds"),
		metric.WithUnit("s"),
	)
}

// ExportHandler serves GET /v1/events/export (streaming export).
type ExportHandler struct {
	reader    query.Reader
	maxWindow time.Duration
	logger    *zap.Logger
}

// NewExportHandler constructs an ExportHandler backed by the given reader.
// maxWindow is the configured query.max_window cap; values <= 0 fall back to
// audit.MaxQueryWindow (defense-in-depth; Validate is the canonical guard).
func NewExportHandler(reader query.Reader, maxWindow time.Duration, logger *zap.Logger) *ExportHandler {
	if logger == nil {
		logger = zap.NewNop()
	}
	if maxWindow <= 0 {
		maxWindow = audit.MaxQueryWindow
	}
	return &ExportHandler{
		reader:    reader,
		maxWindow: maxWindow,
		logger:    logger,
	}
}

// HandleExport streams matching audit events as a downloadable attachment.
func (h *ExportHandler) HandleExport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	start := time.Now()
	reqID := middleware.GetReqID(ctx)
	formatParam := r.URL.Query().Get("format")
	formatLabel := formatParam
	if formatLabel == "" {
		formatLabel = "unknown"
	}

	format, err := export.ParseFormat(formatParam)
	if err != nil {
		h.logExportRejected(formatLabel, "unsupported_format", reqID, r.URL.Query())
		writeExportUnsupportedFormat(w, h.logger)
		recordExportRequest(formatLabel, "rejected", start)
		return
	}

	formatLabel = format.FileExtension()

	filter, err := query.ParseFilter(r.URL.Query(), h.maxWindow)
	if err != nil {
		var fe *query.FilterError
		if errors.As(err, &fe) {
			h.logExportRejected(formatLabel, fe.Code, reqID, r.URL.Query())
			writeExportFilterError(w, h.logger, fe.Code, fe.Message)
			recordExportRequest(formatLabel, "rejected", start)
			return
		}
		h.logger.Error("audit.export.rejected",
			zap.String("reason", "internal"),
			zap.String("request_id", reqID),
			zap.Error(err),
		)
		writeBadRequest(w, h.logger, "invalid_request", err.Error())
		recordExportRequest(formatLabel, "rejected", start)
		return
	}

	enc, err := export.NewEncoder(format)
	if err != nil {
		h.logExportRejected(formatLabel, "unsupported_format", reqID, r.URL.Query())
		writeExportUnsupportedFormat(w, h.logger)
		recordExportRequest(formatLabel, "rejected", start)
		return
	}

	if probeErr := h.reader.Probe(ctx); probeErr != nil {
		h.logger.Error("audit.export.rejected",
			zap.String("format", formatLabel),
			zap.String("reason", "store_unavailable"),
			zap.String("request_id", reqID),
			zap.Error(probeErr),
		)
		writeExportStoreUnavailable(w, h.logger)
		recordExportRequest(formatLabel, "rejected", start)
		return
	}

	h.logger.Info("audit.export.started",
		zap.String("format", formatLabel),
		zap.Time("start", filter.Start),
		zap.Time("end", filter.End),
		zap.Any("filter", filterSummary(filter)),
		zap.String("request_id", reqID),
	)

	w.Header().Set("Content-Type", format.ContentType())
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audit-export.%s"`, format.FileExtension()))
	w.WriteHeader(http.StatusOK)

	cw := newCountingWriter(w)
	var rows int64

	if err := enc.WriteHeader(cw); err != nil {
		h.logExportReadError(formatLabel, reqID, err)
		recordExportRequest(formatLabel, "error", start)
		return
	}
	if format == export.FormatCSV {
		if err := enc.Flush(cw); err != nil {
			h.logExportReadError(formatLabel, reqID, err)
			recordExportRequest(formatLabel, "error", start)
			return
		}
	}
	flushResponse(w)

	readErr := h.reader.Read(ctx, filter, func(ev audit.Event, raw []byte) error {
		if err := enc.WriteEvent(cw, ev, raw); err != nil {
			return err
		}
		if format == export.FormatCSV {
			if err := enc.Flush(cw); err != nil {
				return err
			}
		}
		flushResponse(w)
		rows++
		return nil
	})

	if flushErr := enc.Flush(cw); flushErr != nil && readErr == nil {
		readErr = flushErr
	}

	duration := time.Since(start)

	if readErr != nil {
		h.logExportReadError(formatLabel, reqID, readErr)
		recordExportRequest(formatLabel, "error", start)
		return
	}

	h.logger.Info("audit.export.completed",
		zap.String("format", formatLabel),
		zap.Int64("rows", rows),
		zap.Int64("bytes", cw.n),
		zap.Duration("duration", duration),
		zap.String("request_id", reqID),
	)
	recordExportAccepted(formatLabel, rows, duration)
}

func (h *ExportHandler) logExportRejected(format, reason, reqID string, q map[string][]string) {
	h.logger.Warn("audit.export.rejected",
		zap.String("format", format),
		zap.String("reason", reason),
		zap.Any("query", q),
		zap.String("request_id", reqID),
	)
}

func (h *ExportHandler) logExportReadError(format, reqID string, err error) {
	h.logger.Error("audit.export.read_error",
		zap.String("format", format),
		zap.String("request_id", reqID),
		zap.Error(err),
	)
}

func filterSummary(f query.Filter) map[string]string {
	summary := map[string]string{
		"start": f.Start.Format(time.RFC3339),
		"end":   f.End.Format(time.RFC3339),
	}
	if f.Action != "" {
		summary["action"] = f.Action
	}
	if f.ActorID != "" {
		summary["actor_id"] = f.ActorID
	}
	if f.ActorType != "" {
		summary["actor_type"] = f.ActorType
	}
	if f.ActorName != "" {
		summary["actor_name"] = f.ActorName
	}
	if f.TargetID != "" {
		summary["target_id"] = f.TargetID
	}
	if f.TargetType != "" {
		summary["target_type"] = f.TargetType
	}
	if f.TargetName != "" {
		summary["target_name"] = f.TargetName
	}
	if f.ResultStatus != "" {
		summary["result_status"] = f.ResultStatus
	}
	if f.SourceService != "" {
		summary["source_service"] = f.SourceService
	}
	if f.CorrelationID != "" {
		summary["correlation_id"] = f.CorrelationID
	}
	return summary
}

// countingWriter wraps an http.ResponseWriter and counts the total bytes written
// so that audit.export.completed logs the actual emitted size rather than the
// raw JSON source length (which is incorrect for CSV output).
type countingWriter struct {
	http.ResponseWriter
	n int64
}

func newCountingWriter(w http.ResponseWriter) *countingWriter {
	return &countingWriter{ResponseWriter: w}
}

func (cw *countingWriter) Write(b []byte) (int, error) {
	n, err := cw.ResponseWriter.Write(b)
	cw.n += int64(n)
	return n, err
}

// flushResponse pushes buffered bytes to the client when the writer supports it.
func flushResponse(w http.ResponseWriter) {
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func recordExportRequest(format, outcome string, start time.Time) {
	if exportRequestsTotal != nil {
		exportRequestsTotal.Add(context.Background(), 1, metric.WithAttributes(
			attribute.String("format", format),
			attribute.String("outcome", outcome),
		))
	}
	if exportDurationHist != nil && outcome != "rejected" {
		exportDurationHist.Record(context.Background(), time.Since(start).Seconds(), metric.WithAttributes(
			attribute.String("format", format),
		))
	}
}

func recordExportAccepted(format string, rows int64, duration time.Duration) {
	if exportRequestsTotal != nil {
		exportRequestsTotal.Add(context.Background(), 1, metric.WithAttributes(
			attribute.String("format", format),
			attribute.String("outcome", "accepted"),
		))
	}
	if exportRowsTotal != nil && rows > 0 {
		exportRowsTotal.Add(context.Background(), rows, metric.WithAttributes(
			attribute.String("format", format),
		))
	}
	if exportDurationHist != nil {
		exportDurationHist.Record(context.Background(), duration.Seconds(), metric.WithAttributes(
			attribute.String("format", format),
		))
	}
}
