package export

import (
	"errors"
	"io"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// Format identifies a supported export encoding.
type Format int

const (
	// FormatCSV is comma-separated values export.
	FormatCSV Format = iota
	// FormatJSONL is newline-delimited JSON export.
	FormatJSONL
)

// ErrUnsupportedFormat is returned when the format parameter is not csv or jsonl.
var ErrUnsupportedFormat = errors.New("unsupported format")

// ParseFormat parses the format query parameter value.
func ParseFormat(s string) (Format, error) {
	switch s {
	case "csv":
		return FormatCSV, nil
	case "jsonl":
		return FormatJSONL, nil
	default:
		return 0, ErrUnsupportedFormat
	}
}

// ContentType returns the HTTP Content-Type for the format.
func (f Format) ContentType() string {
	switch f {
	case FormatCSV:
		return "text/csv; charset=utf-8"
	case FormatJSONL:
		return "application/x-ndjson"
	default:
		return "application/octet-stream"
	}
}

// FileExtension returns the file extension (without dot) for the format.
func (f Format) FileExtension() string {
	switch f {
	case FormatCSV:
		return "csv"
	case FormatJSONL:
		return "jsonl"
	default:
		return "bin"
	}
}

// Encoder writes export output for a single format.
type Encoder interface {
	WriteHeader(w io.Writer) error
	WriteEvent(w io.Writer, ev audit.Event, raw []byte) error
	Flush(w io.Writer) error
}

// NewEncoder returns the encoder for the given format.
func NewEncoder(format Format) (Encoder, error) {
	switch format {
	case FormatJSONL:
		return NewJSONLEncoder(), nil
	case FormatCSV:
		return NewCSVEncoder(), nil
	default:
		return nil, ErrUnsupportedFormat
	}
}
