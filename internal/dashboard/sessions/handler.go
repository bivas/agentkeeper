package sessions

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

const headerRequestID = "X-Request-Id"

type groupedSessionsHandler struct {
	svc *Service
}

type fieldDetail struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error   string        `json:"error"`
	Message string        `json:"message"`
	Details []fieldDetail `json:"details,omitempty"`
}

func (h *groupedSessionsHandler) serveHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit := 0
	if limitStr := q.Get("limit"); limitStr != "" {
		parsed, err := strconv.Atoi(limitStr)
		if err != nil {
			writeHandlerValidation(w, []FieldError{{Field: "limit", Message: "must be an integer"}})
			return
		}
		limit = parsed
	}

	var limitPtr *int
	if q.Get("limit") != "" {
		limitPtr = &limit
	}

	clientID := q.Get("client_id")
	if clientID != "" && q.Get("group") == "false" {
		flatPage, err := h.svc.FlatRead(r.Context(), FlatReadInput{
			Start:     q.Get("start"),
			End:       q.Get("end"),
			Status:    q["status"],
			ClientID:  clientID,
			Limit:     limitPtr,
			Cursor:    q.Get("cursor"),
			RequestID: r.Header.Get(headerRequestID),
		})
		if err != nil {
			writeHandlerError(w, err)
			return
		}
		writeHandlerJSON(w, http.StatusOK, flatPage)
		return
	}

	page, err := h.svc.GroupedRead(r.Context(), GroupedReadInput{
		Start:     q.Get("start"),
		End:       q.Get("end"),
		Status:    q["status"],
		ClientID:  clientID,
		Limit:     limitPtr,
		Cursor:    q.Get("cursor"),
		RequestID: r.Header.Get(headerRequestID),
	})
	if err != nil {
		writeHandlerError(w, err)
		return
	}

	writeHandlerJSON(w, http.StatusOK, page)
}

type revokeSessionHandler struct {
	svc *Service
}

func (h *revokeSessionHandler) serveHTTP(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")

	resp, err := h.svc.Revoke(r.Context(), RevokeInput{
		SessionID: sessionID,
		RequestID: r.Header.Get(headerRequestID),
	})
	if err != nil {
		writeHandlerError(w, err)
		return
	}

	writeHandlerJSON(w, http.StatusOK, resp)
}

func writeHandlerJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeHandlerError(w http.ResponseWriter, err error) {
	var ve *ValidationError
	if errors.As(err, &ve) {
		writeHandlerValidation(w, ve.Fields)
		return
	}

	var nfe *NotFoundError
	if errors.As(err, &nfe) {
		writeHandlerJSON(w, http.StatusNotFound, errorResponse{Error: nfe.Code, Message: nfe.Message})
		return
	}

	var ue *UpstreamError
	if errors.As(err, &ue) {
		writeHandlerJSON(w, ue.StatusCode, errorResponse{Error: ue.Code, Message: ue.Message})
		return
	}

	writeHandlerJSON(w, http.StatusInternalServerError, errorResponse{
		Error:   "internal_error",
		Message: "Internal server error",
	})
}

func writeHandlerValidation(w http.ResponseWriter, fields []FieldError) {
	details := make([]fieldDetail, len(fields))
	for i, f := range fields {
		details[i] = fieldDetail(f)
	}
	writeHandlerJSON(w, http.StatusBadRequest, errorResponse{
		Error:   "validation_failed",
		Message: "Request validation failed",
		Details: details,
	})
}
