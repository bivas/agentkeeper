package query

import (
	"fmt"
	"net/url"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// Filter holds parsed query criteria for audit event reads.
//
// Canonical query-string parameter names (shared by GET /v1/events and GET /v1/events/export;
// defined by the 016-events-query-endpoint contract and enforced here as the single source of truth):
//   - time window:  start, end
//   - actor:        actor_id, actor_type, actor_name
//   - action:       action
//   - target:       target_id, target_type, target_name
//   - result:       result_status
//   - source:       source_service
//   - correlation:  correlation_id
type Filter struct {
	Start         time.Time
	End           time.Time
	Action        string
	ActorID       string
	ActorType     string
	ActorName     string
	TargetID      string
	TargetType    string
	TargetName    string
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
// Parameter names follow the 016-events-query-endpoint canonical contract.
func ParseFilter(values url.Values, maxWindow time.Duration) (Filter, error) {
	startStr := values.Get("start")
	endStr := values.Get("end")
	if startStr == "" || endStr == "" {
		return Filter{}, &FilterError{
			Code:    "missing_range",
			Message: "both start and end are required (RFC3339)",
		}
	}

	start, err := time.Parse(time.RFC3339, startStr)
	if err != nil {
		return Filter{}, &FilterError{
			Code:    "invalid_timestamp",
			Message: "start/end must be RFC3339 timestamps",
		}
	}

	end, err := time.Parse(time.RFC3339, endStr)
	if err != nil {
		return Filter{}, &FilterError{
			Code:    "invalid_timestamp",
			Message: "start/end must be RFC3339 timestamps",
		}
	}

	if start.After(end) {
		return Filter{}, &FilterError{
			Code:    "invalid_range",
			Message: "start must not be after end",
		}
	}

	if end.Sub(start) > maxWindow {
		return Filter{}, &FilterError{
			Code:    "window_too_large",
			Message: fmt.Sprintf("time range must not exceed %s", audit.HumanizeWindow(maxWindow)),
		}
	}

	return Filter{
		Start:         start,
		End:           end,
		Action:        values.Get("action"),
		ActorID:       values.Get("actor_id"),
		ActorType:     values.Get("actor_type"),
		ActorName:     values.Get("actor_name"),
		TargetID:      values.Get("target_id"),
		TargetType:    values.Get("target_type"),
		TargetName:    values.Get("target_name"),
		ResultStatus:  values.Get("result_status"),
		SourceService: values.Get("source_service"),
		CorrelationID: values.Get("correlation_id"),
	}, nil
}

// Matches reports whether the event satisfies all non-empty filter fields (AND-combined).
func (f Filter) Matches(e audit.Event) bool {
	if e.Timestamp.Before(f.Start) || e.Timestamp.After(f.End) {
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
	if f.ActorName != "" && e.Actor.Name != f.ActorName {
		return false
	}
	if f.TargetID != "" && e.Target.ID != f.TargetID {
		return false
	}
	if f.TargetType != "" && e.Target.Type != f.TargetType {
		return false
	}
	if f.TargetName != "" && e.Target.Name != f.TargetName {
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
