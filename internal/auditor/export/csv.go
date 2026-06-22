package export

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
)

var csvHeader = []string{
	"id", "timestamp", "schemaVersion", "action",
	"actor.id", "actor.type", "actor.name", "actor.roles",
	"target.id", "target.type", "target.name",
	"result.status", "result.reason",
	"source.service", "source.instance",
	"correlationId", "metadata",
}

type csvEncoder struct {
	writer *csv.Writer
}

// NewCSVEncoder returns an RFC 4180 CSV encoder with the FR-126 column mapping.
func NewCSVEncoder() Encoder {
	return &csvEncoder{}
}

func (e *csvEncoder) bind(w io.Writer) {
	if e.writer == nil {
		e.writer = csv.NewWriter(w)
	}
}

func (e *csvEncoder) WriteHeader(w io.Writer) error {
	e.bind(w)
	return e.writer.Write(csvHeader)
}

func (e *csvEncoder) WriteEvent(w io.Writer, ev audit.Event, _ []byte) error {
	e.bind(w)
	return e.writer.Write(eventToCSVRow(ev))
}

func (e *csvEncoder) Flush(_ io.Writer) error {
	if e.writer == nil {
		return nil
	}
	e.writer.Flush()
	return e.writer.Error()
}

func eventToCSVRow(ev audit.Event) []string {
	metaCell := "{}"
	if len(ev.Metadata) > 0 {
		b, err := json.Marshal(ev.Metadata)
		if err == nil {
			metaCell = string(b)
		}
	}

	return []string{
		ev.ID,
		ev.Timestamp.UTC().Format(time.RFC3339Nano),
		ev.SchemaVersion,
		ev.Action,
		ev.Actor.ID,
		ev.Actor.Type,
		ev.Actor.Name,
		strings.Join(ev.Actor.Roles, ";"),
		ev.Target.ID,
		ev.Target.Type,
		ev.Target.Name,
		ev.Result.Status,
		ev.Result.Reason,
		ev.Source.Service,
		ev.Source.Instance,
		ev.CorrelationID,
		metaCell,
	}
}
