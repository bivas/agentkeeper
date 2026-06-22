// Package http exposes HTTP handlers for audit event ingestion and health.
//
//nolint:revive // transport package intentionally named http
package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

const (
	maxSingleBodyBytes = 1 << 20  // 1 MiB
	maxBatchBodyBytes  = 10 << 20 // 10 MiB
)

// Handler provides HTTP endpoints for audit event ingestion and query.
type Handler struct {
	auditor   audit.Auditor
	querier   audit.Querier
	maxWindow time.Duration
	logger    *zap.Logger
}

// NewHandler creates a Handler backed by the given Auditor and Querier.
// maxWindow is the configured query.max_window cap shared with export; values <= 0
// fall back to audit.MaxQueryWindow.
func NewHandler(a audit.Auditor, q audit.Querier, maxWindow time.Duration, logger *zap.Logger) *Handler {
	if maxWindow <= 0 {
		maxWindow = audit.MaxQueryWindow
	}
	return &Handler{auditor: a, querier: q, maxWindow: maxWindow, logger: logger}
}

// HandleEvent handles POST /v1/events for single event ingestion.
func (h *Handler) HandleEvent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSingleBodyBytes)

	var event audit.Event
	if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
		if isMaxBytesError(err) {
			writeBadRequest(w, h.logger, "payload_too_large", "Request body exceeds 1 MiB limit")
			return
		}
		writeBadRequest(w, h.logger, "invalid_json", "Malformed JSON in request body")
		return
	}

	wr, err := h.auditor.Write(r.Context(), event)
	if err != nil {
		var ve *audit.ValidationError
		switch {
		case errors.As(err, &ve):
			writeValidationError(w, h.logger, ve)
		case errors.Is(err, audit.ErrWriterUnavailable):
			writeServiceUnavailable(w, h.logger)
		default:
			h.logger.Error("unexpected write error", zap.Error(err))
			writeJSON(w, h.logger, http.StatusInternalServerError, errorResponse{
				Error:   "internal_error",
				Message: "Unexpected server error",
			})
		}
		return
	}

	writeJSON(w, h.logger, http.StatusAccepted, singleEventResponse{
		ID:        wr.ID,
		Timestamp: wr.Timestamp,
	})
}

// HandleBatch handles POST /v1/events/batch for batch event ingestion.
func (h *Handler) HandleBatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBatchBodyBytes)

	var req struct {
		Events []audit.Event `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		if isMaxBytesError(err) {
			writeBadRequest(w, h.logger, "payload_too_large", "Request body exceeds 10 MiB limit")
			return
		}
		writeBadRequest(w, h.logger, "invalid_json", "Malformed JSON in request body")
		return
	}

	if len(req.Events) > 1000 {
		writeBadRequest(w, h.logger, "batch_too_large", "Batch exceeds maximum of 1000 events")
		return
	}

	results, err := h.auditor.WriteBatch(r.Context(), req.Events)
	if err != nil {
		switch {
		case errors.Is(err, audit.ErrBatchTooLarge):
			writeBadRequest(w, h.logger, "batch_too_large", "Batch exceeds maximum of 1000 events")
		case errors.Is(err, audit.ErrWriterUnavailable):
			writeServiceUnavailable(w, h.logger)
		default:
			h.logger.Error("unexpected batch write error", zap.Error(err))
			writeJSON(w, h.logger, http.StatusInternalServerError, errorResponse{
				Error:   "internal_error",
				Message: "Unexpected server error",
			})
		}
		return
	}

	accepted, rejected := 0, 0
	entries := make([]batchResultEntry, len(results))
	for i, res := range results {
		if res.Accepted {
			accepted++
			entries[i] = batchResultEntry{
				Index:     res.Index,
				ID:        res.ID,
				Timestamp: res.Timestamp,
				Status:    "accepted",
			}
		} else {
			rejected++
			entry := batchResultEntry{
				Index:  res.Index,
				Status: "rejected",
			}
			var ve *audit.ValidationError
			if errors.As(res.Error, &ve) && len(ve.Fields) > 0 {
				entry.Error = ve.Fields[0]
			} else if res.Error != nil {
				entry.Error = map[string]string{"message": res.Error.Error()}
			}
			entries[i] = entry
		}
	}

	status := http.StatusAccepted
	if rejected > 0 && accepted > 0 {
		status = 207 // Multi-Status: mixed accepted/rejected
	} else if rejected > 0 && accepted == 0 {
		status = http.StatusBadRequest
	}

	writeJSON(w, h.logger, status, batchEventResponse{
		Accepted: accepted,
		Rejected: rejected,
		Results:  entries,
	})
}

func isMaxBytesError(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.As(err, &maxBytesErr)
}
