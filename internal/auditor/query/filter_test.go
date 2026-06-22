package query

import (
	"net/url"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFilter_MissingRange(t *testing.T) {
	maxWindow := 168 * time.Hour

	t.Run("missing start", func(t *testing.T) {
		v := url.Values{"end": {"2026-06-21T12:00:00Z"}}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "missing_range")
	})

	t.Run("missing end", func(t *testing.T) {
		v := url.Values{"start": {"2026-06-21T10:00:00Z"}}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "missing_range")
	})

	t.Run("missing both", func(t *testing.T) {
		_, err := ParseFilter(url.Values{}, maxWindow)
		requireFilterError(t, err, "missing_range")
	})
}

func TestParseFilter_InvalidTimestamp(t *testing.T) {
	maxWindow := 168 * time.Hour

	t.Run("invalid start", func(t *testing.T) {
		v := url.Values{
			"start": {"not-a-date"},
			"end":   {"2026-06-21T12:00:00Z"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_timestamp")
	})

	t.Run("invalid end", func(t *testing.T) {
		v := url.Values{
			"start": {"2026-06-21T10:00:00Z"},
			"end":   {"2026/06/21"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_timestamp")
	})
}

func TestParseFilter_InvalidRange(t *testing.T) {
	maxWindow := 168 * time.Hour

	t.Run("end equals start", func(t *testing.T) {
		ts := "2026-06-21T10:00:00Z"
		v := url.Values{
			"start": {ts},
			"end":   {ts},
		}
		f, err := ParseFilter(v, maxWindow)
		require.NoError(t, err)
		assert.Equal(t, f.Start, f.End)
	})

	t.Run("end before start", func(t *testing.T) {
		v := url.Values{
			"start": {"2026-06-21T12:00:00Z"},
			"end":   {"2026-06-21T10:00:00Z"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_range")
	})
}

func TestParseFilter_WindowTooLarge(t *testing.T) {
	maxWindow := 168 * time.Hour
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	t.Run("window exactly at cap passes", func(t *testing.T) {
		end := start.Add(maxWindow)
		v := url.Values{
			"start": {start.Format(time.RFC3339)},
			"end":   {end.Format(time.RFC3339)},
		}
		f, err := ParseFilter(v, maxWindow)
		require.NoError(t, err)
		assert.Equal(t, start, f.Start)
		assert.Equal(t, end, f.End)
	})

	t.Run("window cap plus one fails", func(t *testing.T) {
		end := start.Add(maxWindow + time.Second)
		v := url.Values{
			"start": {start.Format(time.RFC3339)},
			"end":   {end.Format(time.RFC3339)},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "window_too_large")
	})
}

func TestParseFilter_ValidFullFilter(t *testing.T) {
	maxWindow := 168 * time.Hour
	start := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

	v := url.Values{
		"start":          {start.Format(time.RFC3339)},
		"end":            {end.Format(time.RFC3339)},
		"action":         {"secret.read"},
		"actor_id":       {"agent-1"},
		"actor_type":     {"agent"},
		"actor_name":     {"AgentOne"},
		"target_id":      {"secret-42"},
		"target_type":    {"secret"},
		"target_name":    {"SecretOne"},
		"result_status":  {"success"},
		"source_service": {"secret-broker"},
		"correlation_id": {"req-789"},
		"unknown.param":  {"ignored"},
	}

	f, err := ParseFilter(v, maxWindow)
	require.NoError(t, err)
	assert.Equal(t, start, f.Start)
	assert.Equal(t, end, f.End)
	assert.Equal(t, "secret.read", f.Action)
	assert.Equal(t, "agent-1", f.ActorID)
	assert.Equal(t, "agent", f.ActorType)
	assert.Equal(t, "AgentOne", f.ActorName)
	assert.Equal(t, "secret-42", f.TargetID)
	assert.Equal(t, "secret", f.TargetType)
	assert.Equal(t, "SecretOne", f.TargetName)
	assert.Equal(t, "success", f.ResultStatus)
	assert.Equal(t, "secret-broker", f.SourceService)
	assert.Equal(t, "req-789", f.CorrelationID)
}

func TestFilter_Matches_InclusiveTimeGate(t *testing.T) {
	start := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	f := Filter{Start: start, End: end}

	assert.True(t, f.Matches(audit.Event{Timestamp: start}))
	assert.True(t, f.Matches(audit.Event{Timestamp: end}))
	assert.True(t, f.Matches(audit.Event{Timestamp: start.Add(time.Hour)}))
	assert.False(t, f.Matches(audit.Event{Timestamp: start.Add(-time.Second)}))
	assert.False(t, f.Matches(audit.Event{Timestamp: end.Add(time.Second)}))
}

func TestFilter_Matches_ScalarFields(t *testing.T) {
	base := Filter{
		Start:         time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:           time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		Action:        "secret.read",
		ActorID:       "agent-1",
		ActorType:     "agent",
		ActorName:     "AgentOne",
		TargetID:      "t-1",
		TargetType:    "secret",
		TargetName:    "SecretOne",
		ResultStatus:  "success",
		SourceService: "broker",
		CorrelationID: "corr-1",
	}

	ev := audit.Event{
		Timestamp:     time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC),
		Action:        "secret.read",
		Actor:         audit.Actor{ID: "agent-1", Type: "agent", Name: "AgentOne"},
		Target:        audit.Target{ID: "t-1", Type: "secret", Name: "SecretOne"},
		Result:        audit.Result{Status: "success"},
		Source:        audit.Source{Service: "broker"},
		CorrelationID: "corr-1",
	}
	assert.True(t, base.Matches(ev))

	assert.False(t, base.Matches(audit.Event{
		Timestamp:     ev.Timestamp,
		Action:        "other.action",
		Actor:         ev.Actor,
		Target:        ev.Target,
		Result:        ev.Result,
		Source:        ev.Source,
		CorrelationID: ev.CorrelationID,
	}))
}

func TestFilter_Matches_EmptyFieldsIgnored(t *testing.T) {
	f := Filter{
		Start: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	ev := audit.Event{
		Timestamp: time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC),
		Action:    "anything",
	}
	assert.True(t, f.Matches(ev))
}

func TestFilter_Matches_ANDCombined(t *testing.T) {
	f := Filter{
		Start:   time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		End:     time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC),
		Action:  "secret.read",
		ActorID: "agent-1",
	}
	ts := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)

	match := audit.Event{
		Timestamp: ts,
		Action:    "secret.read",
		Actor:     audit.Actor{ID: "agent-1", Type: "agent"},
	}
	assert.True(t, f.Matches(match))

	wrongActor := match
	wrongActor.Actor.ID = "other"
	assert.False(t, f.Matches(wrongActor))

	wrongAction := match
	wrongAction.Action = "other"
	assert.False(t, f.Matches(wrongAction))
}

func TestFilter_Matches_ActorNameAndTargetName(t *testing.T) {
	f := Filter{
		Start:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		End:        time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		ActorName:  "AgentOne",
		TargetName: "SecretOne",
	}
	ts := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)

	matchEv := audit.Event{
		Timestamp: ts,
		Actor:     audit.Actor{ID: "a", Type: "agent", Name: "AgentOne"},
		Target:    audit.Target{ID: "t", Type: "secret", Name: "SecretOne"},
	}
	assert.True(t, f.Matches(matchEv))

	wrongActorName := matchEv
	wrongActorName.Actor.Name = "Other"
	assert.False(t, f.Matches(wrongActorName))

	wrongTargetName := matchEv
	wrongTargetName.Target.Name = "Other"
	assert.False(t, f.Matches(wrongTargetName))
}

func requireFilterError(t *testing.T, err error, code string) {
	t.Helper()
	require.Error(t, err)
	var fe *FilterError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, code, fe.Code)
}
