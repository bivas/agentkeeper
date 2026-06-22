package sessions

import "errors"

// ValidationError is a structured error containing one or more per-field failures.
type ValidationError struct {
	Fields []FieldError
}

func (ve *ValidationError) Error() string {
	if ve == nil || len(ve.Fields) == 0 {
		return "validation failed"
	}
	return ve.Fields[0].Field + ": " + ve.Fields[0].Message
}

// IsValidationError reports whether err is a *ValidationError.
func IsValidationError(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}

// NewValidationError creates a ValidationError from field errors.
func NewValidationError(fields ...FieldError) *ValidationError {
	return &ValidationError{Fields: fields}
}

// UpstreamError indicates a downstream fan-out failure surfaced to the caller.
type UpstreamError struct {
	Code       string
	StatusCode int
	Message    string
}

func (e *UpstreamError) Error() string {
	if e == nil {
		return "upstream error"
	}
	return e.Message
}

// IsUpstreamError reports whether err is an *UpstreamError.
func IsUpstreamError(err error) bool {
	var ue *UpstreamError
	return errors.As(err, &ue)
}

// NotFoundError indicates the requested session does not exist.
type NotFoundError struct {
	Code    string
	Message string
}

func (e *NotFoundError) Error() string {
	if e == nil {
		return "not found"
	}
	return e.Message
}

// IsNotFoundError reports whether err is a *NotFoundError.
func IsNotFoundError(err error) bool {
	var nfe *NotFoundError
	return errors.As(err, &nfe)
}
