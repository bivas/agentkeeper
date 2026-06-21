//go:build system

package system

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

const (
	defaultOperatorNameHeader  = "X-Agentkeeper-Operator-Name"
	defaultOperatorEmailHeader = "X-Agentkeeper-Operator-Email"
)

// withOperatorHeaders sets the default operator identity headers on req.
func withOperatorHeaders(req *http.Request, name, email string) {
	if name != "" {
		req.Header.Set(defaultOperatorNameHeader, name)
	}
	if email != "" {
		req.Header.Set(defaultOperatorEmailHeader, email)
	}
}

// readAuditEventsFromDir parses all JSONL audit files under auditDir.
func readAuditEventsFromDir(t *testing.T, auditDir string) []audit.Event {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(auditDir, "audit-*.jsonl"))
	require.NoError(t, err)

	var events []audit.Event
	for _, f := range files {
		raw, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if line == "" {
				continue
			}
			var evt audit.Event
			require.NoError(t, json.Unmarshal([]byte(line), &evt))
			events = append(events, evt)
		}
	}
	return events
}

// latestAuditActor returns the actor from the most recently emitted audit event.
func latestAuditActor(t *testing.T, events []audit.Event) audit.Actor {
	t.Helper()
	require.NotEmpty(t, events, "expected at least one audit event")
	return events[len(events)-1].Actor
}

// findLatestAuditEventByAction returns the last event matching action.
func findLatestAuditEventByAction(events []audit.Event, action string) *audit.Event {
	var latest *audit.Event
	for i := range events {
		if events[i].Action == action {
			latest = &events[i]
		}
	}
	return latest
}

func assertOperatorActor(t *testing.T, actor audit.Actor, name string) {
	t.Helper()
	require.Equal(t, audit.ActorTypeOperator, actor.Type)
	require.Equal(t, name, actor.Name)
	require.Equal(t, name, actor.ID)
}

func assertSystemActor(t *testing.T, actor audit.Actor) {
	t.Helper()
	require.Equal(t, audit.ActorTypeSystem, actor.Type)
	require.Empty(t, actor.Name)
	require.Equal(t, audit.ActorTypeSystem, actor.ID)
}
