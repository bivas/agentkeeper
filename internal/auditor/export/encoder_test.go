package export

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFormat_Accepted(t *testing.T) {
	t.Run("csv", func(t *testing.T) {
		f, err := ParseFormat("csv")
		require.NoError(t, err)
		assert.Equal(t, FormatCSV, f)
	})

	t.Run("jsonl", func(t *testing.T) {
		f, err := ParseFormat("jsonl")
		require.NoError(t, err)
		assert.Equal(t, FormatJSONL, f)
	})
}

func TestParseFormat_Rejected(t *testing.T) {
	for _, input := range []string{"", "xml", "JSONL", "CSV"} {
		t.Run(input, func(t *testing.T) {
			_, err := ParseFormat(input)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrUnsupportedFormat)
		})
	}
}

func TestExportFormat_ContentType(t *testing.T) {
	assert.Equal(t, "text/csv; charset=utf-8", FormatCSV.ContentType())
	assert.Equal(t, "application/x-ndjson", FormatJSONL.ContentType())
}

func TestExportFormat_FileExtension(t *testing.T) {
	assert.Equal(t, "csv", FormatCSV.FileExtension())
	assert.Equal(t, "jsonl", FormatJSONL.FileExtension())
}
