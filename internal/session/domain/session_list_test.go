package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validSessionFilter() SessionFilter {
	now := time.Now().UTC()
	return SessionFilter{
		Start: now.Add(-24 * time.Hour),
		End:   now,
		Limit: DefaultPageSize,
	}
}

func TestSessionFilter_Validate_Valid(t *testing.T) {
	f := validSessionFilter()
	assert.NoError(t, f.Validate())
}

func TestSessionFilter_Validate_MissingStart(t *testing.T) {
	f := validSessionFilter()
	f.Start = time.Time{}

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "start", ve.Fields[0].Field)
	assert.Equal(t, "is required", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_MissingEnd(t *testing.T) {
	f := validSessionFilter()
	f.End = time.Time{}

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "end", ve.Fields[0].Field)
	assert.Equal(t, "is required", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_MissingStartAndEnd(t *testing.T) {
	f := validSessionFilter()
	f.Start = time.Time{}
	f.End = time.Time{}

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 2)
	assert.Equal(t, "start", ve.Fields[0].Field)
	assert.Equal(t, "end", ve.Fields[1].Field)
}

func TestSessionFilter_Validate_EndBeforeStart(t *testing.T) {
	f := validSessionFilter()
	f.Start = time.Now().UTC()
	f.End = f.Start.Add(-time.Hour)

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "end", ve.Fields[0].Field)
	assert.Equal(t, "must be at or after start", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_EndEqualStart(t *testing.T) {
	now := time.Now().UTC()
	f := validSessionFilter()
	f.Start = now
	f.End = now

	assert.NoError(t, f.Validate())
}

func TestSessionFilter_Validate_WindowExceeds7Days(t *testing.T) {
	f := validSessionFilter()
	f.Start = time.Now().UTC().Add(-8 * 24 * time.Hour)
	f.End = time.Now().UTC()

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "end", ve.Fields[0].Field)
	assert.Equal(t, "time range must not exceed 7 days", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_WindowExactly7Days(t *testing.T) {
	end := time.Now().UTC()
	f := validSessionFilter()
	f.End = end
	f.Start = end.Add(-MaxListWindow)

	assert.NoError(t, f.Validate())
}

func TestSessionFilter_Validate_InvalidStatus(t *testing.T) {
	f := validSessionFilter()
	f.Statuses = []SessionStatus{"bogus"}

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "status", ve.Fields[0].Field)
	assert.Equal(t, "must be one of: active, expired, revoked", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_ValidStatuses(t *testing.T) {
	f := validSessionFilter()
	f.Statuses = []SessionStatus{SessionStatusActive, SessionStatusExpired, SessionStatusRevoked}

	assert.NoError(t, f.Validate())
}

func TestSessionFilter_Validate_LimitZeroRejected(t *testing.T) {
	f := validSessionFilter()
	f.Limit = 0

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "limit", ve.Fields[0].Field)
	assert.Equal(t, "must be between 1 and 200", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_LimitTooHigh(t *testing.T) {
	f := validSessionFilter()
	f.Limit = MaxPageSize + 1

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "limit", ve.Fields[0].Field)
	assert.Equal(t, "must be between 1 and 200", ve.Fields[0].Message)
}

func TestSessionFilter_Validate_LimitTooLow(t *testing.T) {
	f := validSessionFilter()
	f.Limit = -1

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 1)
	assert.Equal(t, "limit", ve.Fields[0].Field)
}

func TestSessionFilter_Validate_LimitAtBounds(t *testing.T) {
	f := validSessionFilter()
	f.Limit = 1
	assert.NoError(t, f.Validate())

	f = validSessionFilter()
	f.Limit = MaxPageSize
	assert.NoError(t, f.Validate())
}

func TestSessionFilter_Validate_AggregatedErrors(t *testing.T) {
	f := SessionFilter{
		Statuses: []SessionStatus{"invalid"},
		Limit:    500,
	}

	err := f.Validate()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.GreaterOrEqual(t, len(ve.Fields), 4)

	fieldNames := make(map[string]bool, len(ve.Fields))
	for _, fe := range ve.Fields {
		fieldNames[fe.Field] = true
	}
	assert.True(t, fieldNames["start"])
	assert.True(t, fieldNames["end"])
	assert.True(t, fieldNames["status"])
	assert.True(t, fieldNames["limit"])
}

func TestSessionFilter_Validate_OptionalFieldsIgnored(t *testing.T) {
	clientID := uuid.New()
	cursorID := uuid.New()
	now := time.Now().UTC()

	f := validSessionFilter()
	f.ClientID = &clientID
	f.Cursor = &SessionCursor{
		ClientID:  clientID,
		CreatedAt: now,
		ID:        cursorID,
	}

	assert.NoError(t, f.Validate())
}
