package audit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validQueryRange() (time.Time, time.Time) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	return start, end
}

// T005: Query.Validate() unit tests.
func TestQuery_Validate_MissingRange(t *testing.T) {
	start, end := validQueryRange()

	tests := []struct {
		name  string
		query Query
	}{
		{
			name:  "zero start",
			query: Query{End: end},
		},
		{
			name:  "zero end",
			query: Query{Start: start},
		},
		{
			name:  "both zero",
			query: Query{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.query.Validate(MaxQueryWindow)
			require.ErrorIs(t, err, ErrTimeRangeRequired)
		})
	}
}

func TestQuery_Validate_InvalidTimeRange(t *testing.T) {
	start, end := validQueryRange()
	q := Query{Start: end, End: start}

	err := q.Validate(MaxQueryWindow)
	require.ErrorIs(t, err, ErrInvalidTimeRange)
}

func TestQuery_Validate_WindowTooLarge(t *testing.T) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(MaxQueryWindow + time.Second)

	q := Query{Start: start, End: end}
	err := q.Validate(MaxQueryWindow)
	require.ErrorIs(t, err, ErrWindowTooLarge)
}

func TestQuery_Validate_ConflictingCursor(t *testing.T) {
	start, end := validQueryRange()
	q := Query{
		Start:   start,
		End:     end,
		Cursor:  "cursor-token",
		AfterID: "after-token",
	}

	err := q.Validate(MaxQueryWindow)
	require.ErrorIs(t, err, ErrConflictingCursor)
}

func TestQuery_Validate_PageSizeClamp(t *testing.T) {
	start, end := validQueryRange()

	t.Run("zero defaults to 50", func(t *testing.T) {
		q := Query{Start: start, End: end, PageSize: 0}
		require.NoError(t, q.Validate(MaxQueryWindow))
		assert.Equal(t, DefaultPageSize, q.PageSize)
	})

	t.Run("negative defaults to 50", func(t *testing.T) {
		q := Query{Start: start, End: end, PageSize: -1}
		require.NoError(t, q.Validate(MaxQueryWindow))
		assert.Equal(t, DefaultPageSize, q.PageSize)
	})

	t.Run("over max clamped to 500", func(t *testing.T) {
		q := Query{Start: start, End: end, PageSize: 600}
		require.NoError(t, q.Validate(MaxQueryWindow))
		assert.Equal(t, MaxPageSize, q.PageSize)
	})

	t.Run("within range unchanged", func(t *testing.T) {
		q := Query{Start: start, End: end, PageSize: 100}
		require.NoError(t, q.Validate(MaxQueryWindow))
		assert.Equal(t, 100, q.PageSize)
	})
}

func TestQuery_Validate_StartEqualsEndAllowed(t *testing.T) {
	ts := time.Date(2026, 6, 21, 10, 0, 0, 0, time.UTC)
	q := Query{Start: ts, End: ts}
	require.NoError(t, q.Validate(MaxQueryWindow))
}

func TestQuery_Validate_ConfigurableMaxWindow(t *testing.T) {
	start := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	customWindow := 72 * time.Hour

	t.Run("within custom cap passes", func(t *testing.T) {
		q := Query{Start: start, End: start.Add(customWindow)}
		require.NoError(t, q.Validate(customWindow))
	})

	t.Run("over custom cap fails", func(t *testing.T) {
		q := Query{Start: start, End: start.Add(customWindow + time.Second)}
		require.ErrorIs(t, q.Validate(customWindow), ErrWindowTooLarge)
	})
}

func TestQuery_Forward(t *testing.T) {
	assert.False(t, Query{}.Forward())
	assert.True(t, Query{AfterID: "marker"}.Forward())
}

// T006: cursor codec unit tests.
func TestEncodeDecodeCursor_RoundTrip(t *testing.T) {
	ts := time.Date(2026, 6, 15, 12, 30, 45, 123456789, time.UTC)
	id := "550e8400-e29b-41d4-a716-446655440000"

	tok := encodeCursor(ts, id)
	require.NotEmpty(t, tok)

	gotTS, gotID, err := decodeCursor(tok)
	require.NoError(t, err)
	assert.True(t, ts.Equal(gotTS))
	assert.Equal(t, id, gotID)
}

func TestDecodeCursor_Invalid(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "malformed base64", token: "!!!not-base64!!!"},
		{name: "missing separator", token: encodeCursor(time.Now(), "id")[:10]},
		{name: "bad timestamp", token: "dGJ8aWQ"}, // "tb|id" in base64
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := decodeCursor(tt.token)
			require.ErrorIs(t, err, ErrInvalidCursor)
		})
	}

	t.Run("bad timestamp payload", func(t *testing.T) {
		// Valid base64 but unparseable timestamp.
		_, _, err := decodeCursor("bm90LWEtdGltZXN0YW1wfGlk")
		require.ErrorIs(t, err, ErrInvalidCursor)
	})
}

func TestLess_CompositeTotalOrder(t *testing.T) {
	ts := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	tsLater := ts.Add(time.Hour)

	assert.True(t, less(ts, "a", tsLater, "b"))
	assert.False(t, less(tsLater, "a", ts, "b"))

	assert.True(t, less(ts, "aaa", ts, "bbb"))
	assert.False(t, less(ts, "bbb", ts, "aaa"))
	assert.False(t, less(ts, "same", ts, "same"))
}
