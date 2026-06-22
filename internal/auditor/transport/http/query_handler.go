//nolint:revive // transport package intentionally named http
package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"go.uber.org/zap"
)

// HandleQuery handles GET /v1/events for backward and forward event queries.
func (h *Handler) HandleQuery(w http.ResponseWriter, r *http.Request) {
	q, err := h.parseQueryRequest(r)
	if err != nil {
		if h.writeQueryError(w, err) {
			return
		}
		h.logger.Error("unexpected query parse error", zap.Error(err))
		writeJSON(w, h.logger, http.StatusInternalServerError, errorResponse{
			Error:   "internal_error",
			Message: "Unexpected server error",
		})
		return
	}

	page, err := h.querier.Query(r.Context(), q)
	if err != nil {
		if h.writeQueryError(w, err) {
			return
		}
		h.logger.Error("unexpected query error", zap.Error(err))
		writeJSON(w, h.logger, http.StatusInternalServerError, errorResponse{
			Error:   "internal_error",
			Message: "Unexpected server error",
		})
		return
	}

	if page.Items == nil {
		page.Items = []audit.Event{}
	}

	writeJSON(w, h.logger, http.StatusOK, eventPageResponse{
		Items:      page.Items,
		NextCursor: page.NextCursor,
		ElapsedMS:  page.ElapsedMS,
	})
}

type queryParseError struct {
	code    string
	message string
}

func (e queryParseError) Error() string {
	return e.message
}

func (h *Handler) parseQueryRequest(r *http.Request) (audit.Query, error) {
	q := r.URL.Query()

	startRaw := q.Get("start")
	endRaw := q.Get("end")
	if startRaw == "" || endRaw == "" {
		return audit.Query{}, queryParseError{
			code:    "time_range_required",
			message: "start and end query parameters are required",
		}
	}

	start, err := time.Parse(time.RFC3339, startRaw)
	if err != nil {
		return audit.Query{}, queryParseError{
			code:    "invalid_time_range",
			message: "start must be a valid RFC3339 timestamp",
		}
	}
	end, err := time.Parse(time.RFC3339, endRaw)
	if err != nil {
		return audit.Query{}, queryParseError{
			code:    "invalid_time_range",
			message: "end must be a valid RFC3339 timestamp",
		}
	}

	query := audit.Query{
		Start:         start.UTC(),
		End:           end.UTC(),
		ActorType:     q.Get("actor_type"),
		ActorID:       q.Get("actor_id"),
		ActorName:     q.Get("actor_name"),
		Action:        q.Get("action"),
		TargetType:    q.Get("target_type"),
		TargetID:      q.Get("target_id"),
		TargetName:    q.Get("target_name"),
		ResultStatus:  q.Get("result_status"),
		CorrelationID: q.Get("correlation_id"),
		SourceService: q.Get("source_service"),
		Cursor:        q.Get("cursor"),
		AfterID:       q.Get("after_id"),
		PageSize:      audit.DefaultPageSize,
	}

	if pageSizeRaw := q.Get("page_size"); pageSizeRaw != "" {
		pageSize, err := strconv.Atoi(pageSizeRaw)
		if err != nil {
			return audit.Query{}, queryParseError{
				code:    "invalid_page_size",
				message: "page_size must be an integer",
			}
		}
		query.PageSize = pageSize
	}

	if err := query.Validate(h.maxWindow); err != nil {
		return audit.Query{}, err
	}

	return query, nil
}

func (h *Handler) writeQueryError(w http.ResponseWriter, err error) bool {
	var qe queryParseError
	if errors.As(err, &qe) {
		writeBadRequest(w, h.logger, qe.code, qe.message)
		return true
	}

	switch {
	case errors.Is(err, audit.ErrTimeRangeRequired):
		writeBadRequest(w, h.logger, "time_range_required", "start and end query parameters are required")
	case errors.Is(err, audit.ErrInvalidTimeRange):
		writeBadRequest(w, h.logger, "invalid_time_range", "start must be before or equal to end")
	case errors.Is(err, audit.ErrWindowTooLarge):
		writeBadRequest(w, h.logger, "window_too_large", fmt.Sprintf("time range must not exceed %s", audit.HumanizeWindow(h.maxWindow)))
	case errors.Is(err, audit.ErrConflictingCursor):
		writeBadRequest(w, h.logger, "conflicting_cursor", "cursor and after_id are mutually exclusive")
	case errors.Is(err, audit.ErrInvalidCursor):
		writeBadRequest(w, h.logger, "invalid_cursor", "invalid or stale cursor")
	case errors.Is(err, context.Canceled):
		h.logger.Warn("query canceled by client")
		writeJSON(w, h.logger, 499, errorResponse{
			Error:   "request_canceled",
			Message: "Request was canceled by the client",
		})
	case errors.Is(err, context.DeadlineExceeded):
		h.logger.Warn("query deadline exceeded", zap.Error(err))
		writeJSON(w, h.logger, http.StatusGatewayTimeout, errorResponse{
			Error:   "request_timeout",
			Message: "Request exceeded its deadline",
		})
	default:
		return false
	}
	return true
}
