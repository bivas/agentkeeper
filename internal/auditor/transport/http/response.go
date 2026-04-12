//nolint:revive // transport package intentionally named http
package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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

func writeValidationError(w http.ResponseWriter, ve *audit.ValidationError) {
	writeJSON(w, http.StatusBadRequest, errorResponse{
		Error:   "validation_failed",
		Message: "Event validation failed",
		Details: ve.Fields,
	})
}

func writeServiceUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, errorResponse{
		Error:   "service_unavailable",
		Message: "Audit writer cannot accept events",
	})
}

func writeBadRequest(w http.ResponseWriter, code, message string) {
	writeJSON(w, http.StatusBadRequest, errorResponse{
		Error:   code,
		Message: message,
	})
}
