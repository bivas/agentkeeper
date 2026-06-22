package sessions

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

const maxSessionListWindow = 7 * 24 * time.Hour

// WindowBounds pins the resolved time window for stable group paging.
type WindowBounds struct {
	Start time.Time
	End   time.Time
}

// PinnedFilters pins the resolved filters for stable group paging.
type PinnedFilters struct {
	Status   []string
	ClientID string
}

// GroupCursor is the opaque BFF pagination token (data-model.md).
type GroupCursor struct {
	DownstreamCursor    string
	LastEmittedClientID string
	Window              WindowBounds
	Filters             PinnedFilters
}

type groupCursorPayload struct {
	DownstreamCursor    string `json:"downstreamCursor"`
	LastEmittedClientID string `json:"lastEmittedClientId"`
	Window              struct {
		Start string `json:"start"`
		End   string `json:"end"`
	} `json:"window"`
	Filters struct {
		Status   []string `json:"status"`
		ClientID string   `json:"clientId,omitempty"`
	} `json:"filters"`
}

// EncodeGroupCursor serializes c as an opaque base64url JSON token.
func EncodeGroupCursor(c GroupCursor) (string, error) {
	var payload groupCursorPayload
	payload.DownstreamCursor = c.DownstreamCursor
	payload.LastEmittedClientID = c.LastEmittedClientID
	payload.Window.Start = c.Window.Start.UTC().Format(time.RFC3339)
	payload.Window.End = c.Window.End.UTC().Format(time.RFC3339)
	payload.Filters.Status = append([]string(nil), c.Filters.Status...)
	payload.Filters.ClientID = c.Filters.ClientID

	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode group cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// DecodeGroupCursor parses an opaque group cursor token.
func DecodeGroupCursor(s string) (GroupCursor, error) {
	if s == "" {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}

	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}

	var payload groupCursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}

	if payload.Window.Start == "" || payload.Window.End == "" || len(payload.Filters.Status) == 0 {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}

	start, err := time.Parse(time.RFC3339, payload.Window.Start)
	if err != nil {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}
	end, err := time.Parse(time.RFC3339, payload.Window.End)
	if err != nil {
		return GroupCursor{}, NewValidationError(FieldError{Field: "cursor", Message: "is malformed"})
	}

	return GroupCursor{
		DownstreamCursor:    payload.DownstreamCursor,
		LastEmittedClientID: payload.LastEmittedClientID,
		Window: WindowBounds{
			Start: start.UTC(),
			End:   end.UTC(),
		},
		Filters: PinnedFilters{
			Status:   append([]string(nil), payload.Filters.Status...),
			ClientID: payload.Filters.ClientID,
		},
	}, nil
}
