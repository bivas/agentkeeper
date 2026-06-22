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

	t.Run("missing from", func(t *testing.T) {
		v := url.Values{"to": {"2026-06-21T12:00:00Z"}}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "missing_range")
	})

	t.Run("missing to", func(t *testing.T) {
		v := url.Values{"from": {"2026-06-21T10:00:00Z"}}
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

	t.Run("invalid from", func(t *testing.T) {
		v := url.Values{
			"from": {"not-a-date"},
			"to":   {"2026-06-21T12:00:00Z"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_timestamp")
	})

	t.Run("invalid to", func(t *testing.T) {
		v := url.Values{
			"from": {"2026-06-21T10:00:00Z"},
			"to":   {"2026/06/21"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_timestamp")
	})
}

func TestParseFilter_InvalidRange(t *testing.T) {
	maxWindow := 168 * time.Hour

	t.Run("to equals from", func(t *testing.T) {
		v := url.Values{
			"from": {"2026-06-21T10:00:00Z"},
			"to":   {"2026-06-21T10:00:00Z"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_range")
	})

	t.Run("to before from", func(t *testing.T) {
		v := url.Values{
			"from": {"2026-06-21T12:00:00Z"},
			"to":   {"2026-06-21T10:00:00Z"},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "invalid_range")
	})
}

func TestParseFilter_WindowTooLarge(t *testing.T) {
	maxWindow := 168 * time.Hour
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	t.Run("window exactly at cap passes", func(t *testing.T) {
		to := from.Add(maxWindow)
		v := url.Values{
			"from": {from.Format(time.RFC3339)},
			"to":   {to.Format(time.RFC3339)},
		}
		f, err := ParseFilter(v, maxWindow)
		require.NoError(t, err)
		assert.Equal(t, from, f.From)
		assert.Equal(t, to, f.To)
	})

	t.Run("window cap plus one fails", func(t *testing.T) {
		to := from.Add(maxWindow + time.Second)
		v := url.Values{
			"from": {from.Format(time.RFC3339)},
			"to":   {to.Format(time.RFC3339)},
		}
		_, err := ParseFilter(v, maxWindow)
		requireFilterError(t, err, "window_too_large")
	})
}

func TestParseFilter_ValidFullFilter(t *testing.T) {
	maxWindow := 168 * time.Hour
	from := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

	v := url.Values{
		"from":           {from.Format(time.RFC3339)},
		"to":             {to.Format(time.RFC3339)},
		"action":         {"secret.read"},
		"actor.id":       {"agent-1"},
		"actor.type":     {"agent"},
		"target.id":      {"secret-42"},
		"target.type":    {"secret"},
		"result.status":  {"success"},
		"source.service": {"secret-broker"},
		"correlationId":  {"req-789"},
		"unknown.param":  {"ignored"},
	}

	f, err := ParseFilter(v, maxWindow)
	require.NoError(t, err)
	assert.Equal(t, from, f.From)
	assert.Equal(t, to, f.To)
	assert.Equal(t, "secret.read", f.Action)
	assert.Equal(t, "agent-1", f.ActorID)
	assert.Equal(t, "agent", f.ActorType)
	assert.Equal(t, "secret-42", f.TargetID)
	assert.Equal(t, "secret", f.TargetType)
	assert.Equal(t, "success", f.ResultStatus)
	assert.Equal(t, "secret-broker", f.SourceService)
	assert.Equal(t, "req-789", f.CorrelationID)
}

func TestFilter_Matches_InclusiveTimeGate(t *testing.T) {
	from := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	f := Filter{From: from, To: to}

	assert.True(t, f.Matches(audit.Event{Timestamp: from}))
	assert.True(t, f.Matches(audit.Event{Timestamp: to}))
	assert.True(t, f.Matches(audit.Event{Timestamp: from.Add(time.Hour)}))
	assert.False(t, f.Matches(audit.Event{Timestamp: from.Add(-time.Second)}))
	assert.False(t, f.Matches(audit.Event{Timestamp: to.Add(time.Second)}))
}

func TestFilter_Matches_ScalarFields(t *testing.T) {
	base := Filter{
		From:          time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:            time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		Action:        "secret.read",
		ActorID:       "agent-1",
		ActorType:     "agent",
		TargetID:      "t-1",
		TargetType:    "secret",
		ResultStatus:  "success",
		SourceService: "broker",
		CorrelationID: "corr-1",
	}

	ev := audit.Event{
		Timestamp:     time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC),
		Action:        "secret.read",
		Actor:         audit.Actor{ID: "agent-1", Type: "agent"},
		Target:        audit.Target{ID: "t-1", Type: "secret"},
		Result:        audit.Result{Status: "success"},
		Source:        audit.Source{Service: "broker"},
		CorrelationID: "corr-1",
	}
	assert.True(t, base.Matches(ev))

	assert.False(t, base.Matches(audit.Event{
		Timestamp: ev.Timestamp,
		Action:    "other.action",
		Actor:     ev.Actor,
		Target:    ev.Target,
		Result:    ev.Result,
		Source:    ev.Source,
	}))
}

func TestFilter_Matches_EmptyFieldsIgnored(t *testing.T) {
	f := Filter{
		From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	ev := audit.Event{
		Timestamp: time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC),
		Action:    "anything",
	}
	assert.True(t, f.Matches(ev))
}

func TestFilter_Matches_ANDCombined(t *testing.T) {
	f := Filter{
		From:    time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		To:      time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC),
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

func requireFilterError(t *testing.T, err error, code string) {
	t.Helper()
	require.Error(t, err)
	var fe *FilterError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, code, fe.Code)
}
