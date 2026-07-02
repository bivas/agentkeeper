package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/bivas/agentkeeper/internal/session/domain"
)

type listSessionItem struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
	RotatedAt      *string `json:"rotatedAt"`
}

type listSessionsResponse struct {
	Sessions   []listSessionItem `json:"sessions"`
	NextCursor string            `json:"nextCursor"`
}

// ListSessions returns a filterable, cursor-paginated list of sessions.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var filter domain.SessionFilter
	var parseErrs []domain.FieldError

	if startStr := q.Get("start"); startStr != "" {
		start, err := time.Parse(time.RFC3339, startStr)
		if err != nil {
			parseErrs = append(parseErrs, domain.FieldError{
				Field: "start", Message: "must be a valid RFC 3339 timestamp",
			})
		} else {
			filter.Start = start.UTC()
		}
	}

	if endStr := q.Get("end"); endStr != "" {
		end, err := time.Parse(time.RFC3339, endStr)
		if err != nil {
			parseErrs = append(parseErrs, domain.FieldError{
				Field: "end", Message: "must be a valid RFC 3339 timestamp",
			})
		} else {
			filter.End = end.UTC()
		}
	}

	if limitStr := q.Get("limit"); limitStr != "" {
		limit, err := strconv.Atoi(limitStr)
		if err != nil {
			parseErrs = append(parseErrs, domain.FieldError{
				Field: "limit", Message: "must be an integer",
			})
		} else {
			filter.Limit = limit
		}
	} else {
		filter.Limit = domain.DefaultPageSize
	}

	if cursorStr := q.Get("cursor"); cursorStr != "" {
		cursor, err := decodeCursor(cursorStr)
		if err != nil {
			parseErrs = append(parseErrs, domain.FieldError{
				Field: "cursor", Message: "is malformed",
			})
		} else {
			filter.Cursor = cursor
		}
	}

	if clientIDStr := q.Get("client_id"); clientIDStr != "" {
		clientID, err := uuid.Parse(clientIDStr)
		if err != nil {
			parseErrs = append(parseErrs, domain.FieldError{
				Field: "client_id", Message: "must be a valid UUID",
			})
		} else {
			filter.ClientID = &clientID
		}
	}

	if statusParams := q["status"]; len(statusParams) > 0 {
		statuses := make([]domain.SessionStatus, 0, len(statusParams))
		statusErrAdded := false
		for _, s := range statusParams {
			status := domain.SessionStatus(s)
			if !domain.IsValidSessionStatus(status) {
				if !statusErrAdded {
					parseErrs = append(parseErrs, domain.FieldError{
						Field: "status", Message: "must be one of: active, expired, revoked",
					})
					statusErrAdded = true
				}
			} else {
				statuses = append(statuses, status)
			}
		}
		if !statusErrAdded {
			filter.Statuses = statuses
		}
	}

	if len(parseErrs) > 0 {
		writeServiceError(w, domain.NewValidationError(parseErrs...))
		return
	}

	if err := filter.Validate(); err != nil {
		writeServiceError(w, err)
		return
	}

	page, err := h.sessions.List(r.Context(), filter)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	items := make([]listSessionItem, 0, len(page.Sessions))
	for _, s := range page.Sessions {
		item := listSessionItem{
			SessionID:      s.ID.String(),
			ClientID:       s.ClientID.String(),
			Status:         string(s.Status),
			CreatedAt:      s.CreatedAt.Format(time.RFC3339),
			ExpiresAt:      s.ExpiresAt.Format(time.RFC3339),
			LastActivityAt: s.LastActivityAt.Format(time.RFC3339),
		}
		if s.RevokedAt != nil {
			formatted := s.RevokedAt.Format(time.RFC3339)
			item.RevokedAt = &formatted
		}
		if s.RotatedAt != nil {
			formatted := s.RotatedAt.Format(time.RFC3339)
			item.RotatedAt = &formatted
		}
		items = append(items, item)
	}

	resp := listSessionsResponse{
		Sessions:   items,
		NextCursor: encodeCursor(page.NextCursor),
	}

	writeJSON(w, http.StatusOK, resp)
}
