package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultPageSize is the list page size when the caller omits limit.
	DefaultPageSize = 50
	// MaxPageSize is the upper bound for limit on list requests.
	MaxPageSize = 200
)

// MaxListWindow is the maximum allowed span between Start and End on a list query.
var MaxListWindow = 7 * 24 * time.Hour

// SessionFilter holds validated query criteria for listing sessions.
type SessionFilter struct {
	Start    time.Time
	End      time.Time
	ClientID *uuid.UUID
	Statuses []SessionStatus
	Limit    int
	Cursor   *SessionCursor
}

// SessionCursor is the keyset anchor identifying the last row of the previous page.
type SessionCursor struct {
	ClientID  uuid.UUID
	CreatedAt time.Time
	ID        uuid.UUID
}

// SessionPage is a bounded page of sessions plus an optional next-page anchor.
type SessionPage struct {
	Sessions   []*Session
	NextCursor *SessionCursor
}

// Validate checks all SessionFilter business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (f *SessionFilter) Validate() error {
	var fields []FieldError

	if f.Start.IsZero() {
		fields = append(fields, FieldError{Field: "start", Message: "is required"})
	}
	if f.End.IsZero() {
		fields = append(fields, FieldError{Field: "end", Message: "is required"})
	}

	if !f.Start.IsZero() && !f.End.IsZero() {
		if f.End.Before(f.Start) {
			fields = append(fields, FieldError{Field: "end", Message: "must be at or after start"})
		} else if f.End.Sub(f.Start) > MaxListWindow {
			fields = append(fields, FieldError{Field: "end", Message: "time range must not exceed 7 days"})
		}
	}

	for _, status := range f.Statuses {
		if !IsValidSessionStatus(status) {
			fields = append(fields, FieldError{Field: "status", Message: "must be one of: active, expired, revoked"})
			break
		}
	}

	if f.Limit == 0 {
		f.Limit = DefaultPageSize
	}
	if f.Limit < 1 || f.Limit > MaxPageSize {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}
