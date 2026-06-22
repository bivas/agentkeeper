package export

import (
	"io"

	"github.com/bivas/agentkeeper/pkg/audit"
)

type jsonlEncoder struct{}

// NewJSONLEncoder returns a lossless JSONL encoder that passthroughs raw on-disk lines.
func NewJSONLEncoder() Encoder {
	return &jsonlEncoder{}
}

func (e *jsonlEncoder) WriteHeader(_ io.Writer) error {
	return nil
}

func (e *jsonlEncoder) WriteEvent(w io.Writer, _ audit.Event, raw []byte) error {
	if _, err := w.Write(raw); err != nil {
		return err
	}
	_, err := w.Write([]byte{'\n'})
	return err
}

func (e *jsonlEncoder) Flush(_ io.Writer) error {
	return nil
}
