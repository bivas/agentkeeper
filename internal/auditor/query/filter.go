package query

import (
	"fmt"
	"net/url"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// Filter holds parsed query criteria for audit event reads.
type Filter struct {
	From          time.Time
	To            time.Time
	Action        string
	ActorID       string
	ActorType     string
	TargetID      string
	TargetType    string
	ResultStatus  string
	SourceService string
	CorrelationID string
}

// FilterError is a typed parse error carrying a machine-readable code for HTTP mapping.
type FilterError struct {
	Code    string
	Message string
}

func (e *FilterError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// ParseFilter parses filter query parameters and validates the required time window.
func ParseFilter(values url.Values, maxWindow time.Duration) (Filter, error) {
	fromStr := values.Get("from")
	toStr := values.Get("to")
	if fromStr == "" || toStr == "" {
		return Filter{}, &FilterError{
			Code:    "missing_range",
			Message: "both from and to are required (RFC3339)",
		}
	}

	from, err := time.Parse(time.RFC3339, fromStr)
	if err != nil {
		return Filter{}, &FilterError{
			Code:    "invalid_timestamp",
			Message: "from/to must be RFC3339 timestamps",
		}
	}

	to, err := time.Parse(time.RFC3339, toStr)
	if err != nil {
		return Filter{}, &FilterError{
			Code:    "invalid_timestamp",
			Message: "from/to must be RFC3339 timestamps",
		}
	}

	if !to.After(from) {
		return Filter{}, &FilterError{
			Code:    "invalid_range",
			Message: "to must be after from",
		}
	}

	if to.Sub(from) > maxWindow {
		return Filter{}, &FilterError{
			Code:    "window_too_large",
			Message: fmt.Sprintf("time window exceeds maximum of %s", maxWindow),
		}
	}

	return Filter{
		From:          from,
		To:            to,
		Action:        values.Get("action"),
		ActorID:       values.Get("actor.id"),
		ActorType:     values.Get("actor.type"),
		TargetID:      values.Get("target.id"),
		TargetType:    values.Get("target.type"),
		ResultStatus:  values.Get("result.status"),
		SourceService: values.Get("source.service"),
		CorrelationID: values.Get("correlationId"),
	}, nil
}

// Matches reports whether the event satisfies all non-empty filter fields (AND-combined).
func (f Filter) Matches(e audit.Event) bool {
	if e.Timestamp.Before(f.From) || e.Timestamp.After(f.To) {
		return false
	}
	if f.Action != "" && e.Action != f.Action {
		return false
	}
	if f.ActorID != "" && e.Actor.ID != f.ActorID {
		return false
	}
	if f.ActorType != "" && e.Actor.Type != f.ActorType {
		return false
	}
	if f.TargetID != "" && e.Target.ID != f.TargetID {
		return false
	}
	if f.TargetType != "" && e.Target.Type != f.TargetType {
		return false
	}
	if f.ResultStatus != "" && e.Result.Status != f.ResultStatus {
		return false
	}
	if f.SourceService != "" && e.Source.Service != f.SourceService {
		return false
	}
	if f.CorrelationID != "" && e.CorrelationID != f.CorrelationID {
		return false
	}
	return true
}
