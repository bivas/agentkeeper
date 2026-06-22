package export

import (
	"bytes"
	"testing"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJSONLEncoder_RawLinePassthrough(t *testing.T) {
	enc := NewJSONLEncoder()
	raw := []byte(`{"id":"ev-1","timestamp":"2026-06-21T10:00:00Z","action":"secret.read"}`)

	var buf bytes.Buffer
	require.NoError(t, enc.WriteEvent(&buf, audit.Event{ID: "ev-1"}, raw))

	expected := append(append([]byte(nil), raw...), '\n')
	assert.Equal(t, expected, buf.Bytes())
}

func TestJSONLEncoder_WriteHeaderNoOp(t *testing.T) {
	enc := NewJSONLEncoder()
	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	assert.Empty(t, buf.Bytes())
}

func TestJSONLEncoder_EmptyInputEmptyBody(t *testing.T) {
	enc := NewJSONLEncoder()
	var buf bytes.Buffer
	require.NoError(t, enc.WriteHeader(&buf))
	require.NoError(t, enc.Flush(&buf))
	assert.Empty(t, buf.Bytes())
}
