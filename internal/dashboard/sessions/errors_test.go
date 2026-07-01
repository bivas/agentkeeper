package sessions

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidationError_Error(t *testing.T) {
	var nilErr *ValidationError
	assert.Equal(t, "validation failed", nilErr.Error())
	assert.Equal(t, "validation failed", (&ValidationError{}).Error())
	assert.Equal(t, "start: must be valid", NewValidationError(FieldError{Field: "start", Message: "must be valid"}).Error())
}

func TestUpstreamError_Error(t *testing.T) {
	var nilErr *UpstreamError
	assert.Equal(t, "upstream error", nilErr.Error())
	assert.Equal(t, "gateway down", (&UpstreamError{Message: "gateway down"}).Error())
}

func TestNotFoundError_Error(t *testing.T) {
	var nilErr *NotFoundError
	assert.Equal(t, "not found", nilErr.Error())
	assert.Equal(t, "missing", (&NotFoundError{Message: "missing"}).Error())
}

func TestDownstreamError_Error(t *testing.T) {
	var nilErr *DownstreamError
	assert.Equal(t, "<nil>", nilErr.Error())
	assert.Equal(t, "downstream 502: upstream_error", (&DownstreamError{StatusCode: 502, Code: "upstream_error"}).Error())
}
