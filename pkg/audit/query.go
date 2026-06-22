package audit

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Default paging and window limits for event queries.
const (
	DefaultPageSize = 50
	MaxPageSize     = 500
	MaxQueryWindow  = 7 * 24 * time.Hour
)

// Query validation errors returned by Query.Validate and the cursor codec.
var (
	ErrTimeRangeRequired = errors.New("time range required")
	ErrInvalidTimeRange  = errors.New("invalid time range")
	ErrWindowTooLarge    = errors.New("time range exceeds 7 days")
	ErrConflictingCursor = errors.New("cursor and after_id are mutually exclusive")
	ErrInvalidCursor     = errors.New("invalid or stale cursor")
)

// Query is the validated input to a Querier.
type Query struct {
	Start, End time.Time

	ActorType, ActorID, ActorName    string
	Action                           string
	TargetType, TargetID, TargetName string
	ResultStatus                     string
	CorrelationID                    string
	SourceService                    string

	PageSize int
	Cursor   string
	AfterID  string
}

// EventPage is one page of query results.
type EventPage struct {
	Items      []Event
	NextCursor string
	ElapsedMS  int64
}

// PageItem wraps an event for bounded-heap paging (Phase 3+).
type PageItem struct {
	Event Event
}

// Querier reads stored audit events. Implementations must be safe for concurrent use.
type Querier interface {
	Query(ctx context.Context, q Query) (EventPage, error)
}

// Forward reports whether the query is in forward (live-tail) mode.
func (q Query) Forward() bool {
	return q.AfterID != ""
}

// HumanizeWindow renders d as a human-readable duration string for use in error
// messages. Positive whole multiples of 24h → "N day"/"N days"; whole multiples
// of 1h → "N hour"/"N hours"; everything else falls back to d.String().
// Examples: 168h → "7 days", 24h → "1 day", 1h → "1 hour", 90m → "1h30m0s".
func HumanizeWindow(d time.Duration) string {
	if d <= 0 {
		return d.String()
	}
	if days := d / (24 * time.Hour); days*(24*time.Hour) == d {
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	if hours := d / time.Hour; hours*time.Hour == d {
		if hours == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", hours)
	}
	return d.String()
}

// Validate enforces domain rules and clamps PageSize. maxWindow is the configured
// query.max_window cap; values <= 0 fall back to MaxQueryWindow.
func (q *Query) Validate(maxWindow time.Duration) error {
	if q.Start.IsZero() || q.End.IsZero() {
		return ErrTimeRangeRequired
	}
	if q.Start.After(q.End) {
		return ErrInvalidTimeRange
	}
	if maxWindow <= 0 { // canonical guard: callers should pass a positive value
		maxWindow = MaxQueryWindow
	}
	if q.End.Sub(q.Start) > maxWindow {
		return ErrWindowTooLarge
	}
	if q.Cursor != "" && q.AfterID != "" {
		return ErrConflictingCursor
	}
	if q.Cursor != "" {
		if _, _, err := decodeCursor(q.Cursor); err != nil {
			return err
		}
	}
	if q.AfterID != "" {
		if _, _, err := decodeCursor(q.AfterID); err != nil {
			return err
		}
	}

	switch {
	case q.PageSize <= 0:
		q.PageSize = DefaultPageSize
	case q.PageSize > MaxPageSize:
		q.PageSize = MaxPageSize
	}

	return nil
}

func encodeCursor(ts time.Time, id string) string {
	payload := fmt.Sprintf("%s|%s", ts.UTC().Format(time.RFC3339Nano), id)
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func decodeCursor(tok string) (time.Time, string, error) {
	if tok == "" {
		return time.Time{}, "", ErrInvalidCursor
	}

	data, err := base64.RawURLEncoding.DecodeString(tok)
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}

	parts := strings.SplitN(string(data), "|", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return time.Time{}, "", ErrInvalidCursor
	}

	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}

	return ts.UTC(), parts[1], nil
}

func less(tsA time.Time, idA string, tsB time.Time, idB string) bool {
	if tsA.Before(tsB) {
		return true
	}
	if tsA.After(tsB) {
		return false
	}
	return idA < idB
}
