//nolint:revive // transport package intentionally named http
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

func writeJSON(w http.ResponseWriter, logger *zap.Logger, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.Error("failed to encode JSON response", zap.Int("status", status), zap.Error(err))
	}
}

type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

type singleEventResponse struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
}

type batchEventResponse struct {
	Accepted int                `json:"accepted"`
	Rejected int                `json:"rejected"`
	Results  []batchResultEntry `json:"results"`
}

type batchResultEntry struct {
	Index     int       `json:"index"`
	ID        string    `json:"id,omitempty"`
	Timestamp time.Time `json:"timestamp,omitempty"`
	Status    string    `json:"status"`
	Error     any       `json:"error,omitempty"`
}

type healthResponse struct {
	Status        string `json:"status"`
	WriterReady   bool   `json:"writerReady"`
	CurrentFile   string `json:"currentFile"`
	FileSizeBytes int64  `json:"fileSizeBytes"`
}

type eventPageResponse struct {
	Items      []audit.Event `json:"items"`
	NextCursor string        `json:"next_cursor"`
	ElapsedMS  int64         `json:"elapsed_ms"`
}

func writeValidationError(w http.ResponseWriter, logger *zap.Logger, ve *audit.ValidationError) {
	writeJSON(w, logger, http.StatusBadRequest, errorResponse{
		Error:   "validation_failed",
		Message: "Event validation failed",
		Details: ve.Fields,
	})
}

func writeServiceUnavailable(w http.ResponseWriter, logger *zap.Logger) {
	writeJSON(w, logger, http.StatusServiceUnavailable, errorResponse{
		Error:   "service_unavailable",
		Message: "Audit writer cannot accept events",
	})
}

func writeBadRequest(w http.ResponseWriter, logger *zap.Logger, code, message string) {
	writeJSON(w, logger, http.StatusBadRequest, errorResponse{
		Error:   code,
		Message: message,
	})
}

func writeExportUnsupportedFormat(w http.ResponseWriter, logger *zap.Logger) {
	writeBadRequest(w, logger, "unsupported_format", "format must be one of: csv, jsonl")
}

func writeExportStoreUnavailable(w http.ResponseWriter, logger *zap.Logger) {
	writeJSON(w, logger, http.StatusServiceUnavailable, errorResponse{
		Error:   "service_unavailable",
		Message: "audit store cannot be read",
	})
}

func writeExportFilterError(w http.ResponseWriter, logger *zap.Logger, code, message string) {
	writeBadRequest(w, logger, code, message)
}
