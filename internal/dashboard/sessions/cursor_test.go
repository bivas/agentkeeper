package sessions

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroupCursor_EncodeDecode_RoundTrip(t *testing.T) {
	start := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC)

	original := GroupCursor{
		DownstreamCursor:    "downstream-page-2",
		LastEmittedClientID: "00000000-0000-0000-0000-000000000002",
		Window: WindowBounds{
			Start: start,
			End:   end,
		},
		Filters: PinnedFilters{
			Status:   []string{"active"},
			ClientID: "550e8400-e29b-41d4-a716-446655440000",
		},
	}

	encoded, err := EncodeGroupCursor(original)
	require.NoError(t, err)
	require.NotEmpty(t, encoded)

	decoded, err := DecodeGroupCursor(encoded)
	require.NoError(t, err)
	assert.Equal(t, original.DownstreamCursor, decoded.DownstreamCursor)
	assert.Equal(t, original.LastEmittedClientID, decoded.LastEmittedClientID)
	assert.True(t, original.Window.Start.Equal(decoded.Window.Start))
	assert.True(t, original.Window.End.Equal(decoded.Window.End))
	assert.Equal(t, original.Filters.Status, decoded.Filters.Status)
	assert.Equal(t, original.Filters.ClientID, decoded.Filters.ClientID)
}

func TestDecodeGroupCursor_MalformedReturnsValidationError(t *testing.T) {
	tests := []struct {
		name   string
		cursor string
	}{
		{name: "empty", cursor: ""},
		{name: "not_base64", cursor: "!!!"},
		{name: "invalid_json", cursor: "eyJpbnZhbGlkInRydWV9"},
		{name: "missing_fields", cursor: base64.RawURLEncoding.EncodeToString([]byte(`{"downstreamCursor":"x"}`))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeGroupCursor(tt.cursor)
			require.Error(t, err)
			require.True(t, IsValidationError(err))
			ve := err.(*ValidationError)
			require.Len(t, ve.Fields, 1)
			assert.Equal(t, "cursor", ve.Fields[0].Field)
		})
	}
}
