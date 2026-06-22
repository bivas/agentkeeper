package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var wantCSVHeader = []string{
	"id", "timestamp", "schemaVersion", "action",
	"actor.id", "actor.type", "actor.name", "actor.roles",
	"target.id", "target.type", "target.name",
	"result.status", "result.reason",
	"source.service", "source.instance",
	"correlationId", "metadata",
}

func TestCSVEncoder_HeaderColumnOrder(t *testing.T) {
	enc := NewCSVEncoder()
	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	require.NoError(t, enc.Flush(&buf))

	records, err := csv.NewReader(&buf).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, wantCSVHeader, records[0])
}

func TestCSVEncoder_RolesJoinedBySemicolon(t *testing.T) {
	enc := NewCSVEncoder()
	ev := fullSampleEvent(t)
	ev.Actor.Roles = []string{"admin", "auditor"}

	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	require.NoError(t, enc.WriteEvent(&buf, ev, nil))
	require.NoError(t, enc.Flush(&buf))

	row := parseCSVDataRow(t, &buf)
	assert.Equal(t, "admin;auditor", row[7])
}

func TestCSVEncoder_MetadataJSONEncoded(t *testing.T) {
	t.Run("with metadata", func(t *testing.T) {
		enc := NewCSVEncoder()
		ev := fullSampleEvent(t)
		ev.Metadata = map[string]string{"ip": "10.0.0.1", "env": "prod"}

		var buf bytes.Buffer
		require.NoError(t, enc.WriteHeader(&buf))
		require.NoError(t, enc.WriteEvent(&buf, ev, nil))
		require.NoError(t, enc.Flush(&buf))

		row := parseCSVDataRow(t, &buf)
		var meta map[string]string
		require.NoError(t, json.Unmarshal([]byte(row[16]), &meta))
		assert.Equal(t, ev.Metadata, meta)
	})

	t.Run("nil metadata is empty object", func(t *testing.T) {
		enc := NewCSVEncoder()
		ev := fullSampleEvent(t)
		ev.Metadata = nil

		var buf bytes.Buffer
		require.NoError(t, enc.WriteHeader(&buf))
		require.NoError(t, enc.WriteEvent(&buf, ev, nil))
		require.NoError(t, enc.Flush(&buf))

		row := parseCSVDataRow(t, &buf)
		assert.Equal(t, "{}", row[16])
	})

	t.Run("empty map metadata is empty object", func(t *testing.T) {
		enc := NewCSVEncoder()
		ev := fullSampleEvent(t)
		ev.Metadata = map[string]string{}

		var buf bytes.Buffer
		require.NoError(t, enc.WriteHeader(&buf))
		require.NoError(t, enc.WriteEvent(&buf, ev, nil))
		require.NoError(t, enc.Flush(&buf))

		row := parseCSVDataRow(t, &buf)
		assert.Equal(t, "{}", row[16])
	})
}

func TestCSVEncoder_RFC4180Escaping(t *testing.T) {
	enc := NewCSVEncoder()
	ev := fullSampleEvent(t)
	ev.Result.Reason = `insufficient, permissions`
	ev.Target.Name = "line1\nline2"
	ev.CorrelationID = `quote"here`

	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	require.NoError(t, enc.WriteEvent(&buf, ev, nil))
	require.NoError(t, enc.Flush(&buf))

	raw := buf.String()
	assert.Contains(t, raw, `"insufficient, permissions"`)
	assert.Contains(t, raw, `"line1`+strings.Join([]string{"", "line2"}, "\n")+`"`)
	assert.Contains(t, raw, `"quote""here"`)

	row := parseCSVDataRow(t, &buf)
	assert.Equal(t, ev.Result.Reason, row[12])
	assert.Equal(t, ev.Target.Name, row[10])
	assert.Equal(t, ev.CorrelationID, row[15])
}

func TestCSVEncoder_ZeroEventsHeaderOnly(t *testing.T) {
	enc := NewCSVEncoder()
	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	require.NoError(t, enc.Flush(&buf))

	records, err := csv.NewReader(&buf).ReadAll()
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, wantCSVHeader, records[0])
}

func fullSampleEvent(t *testing.T) audit.Event {
	t.Helper()
	ts, err := time.Parse(time.RFC3339Nano, "2026-06-21T10:30:00Z")
	require.NoError(t, err)
	return audit.Event{
		ID:            "550e8400-e29b-41d4-a716-446655440000",
		Timestamp:     ts,
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor: audit.Actor{
			ID:    "agent-001",
			Type:  "agent",
			Name:  "ExportBot",
			Roles: []string{"reader"},
		},
		Target: audit.Target{
			ID:   "secret-42",
			Type: "secret",
			Name: "db-password",
		},
		Result: audit.Result{
			Status: "success",
			Reason: "ok",
		},
		Source: audit.Source{
			Service:  "secret-broker",
			Instance: "pod-1",
		},
		CorrelationID: "req-42",
		Metadata:      map[string]string{"key": "val"},
	}
}

func parseCSVDataRow(t *testing.T, buf *bytes.Buffer) []string {
	t.Helper()
	records, err := csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(records), 2, "expected header + at least one data row")
	assert.Equal(t, wantCSVHeader, records[0])
	return records[1]
}
