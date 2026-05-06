package audit

import (
	"errors"
	"fmt"
	"strings"
)

// Sentinel errors returned by Auditor methods.
var (
	// ErrBatchTooLarge is returned when a batch exceeds the maximum allowed size (1000 events).
	ErrBatchTooLarge = errors.New("batch exceeds maximum allowed size")

	// ErrWriterUnavailable is returned when the writer cannot accept events (e.g. disk full).
	ErrWriterUnavailable = errors.New("writer unavailable")

	// ErrAuditorRejected is returned by the HTTP sink when the central auditor
	// rejects an event with a 4xx response (other than 408 / 429). Terminal —
	// callers MUST NOT retry. Per
	// specs/010-kind-up-dev/contracts/audit-http-sink.md §1 + §3.
	ErrAuditorRejected = errors.New("auditor rejected event (4xx)")

	// ErrEmissionFailed is returned by the HTTP sink when the bounded retry
	// schedule has been exhausted without a successful 2xx response (or the
	// caller's context cancelled mid-flight). Per
	// specs/010-kind-up-dev/contracts/audit-http-sink.md §2 + §3.
	ErrEmissionFailed = errors.New("audit HTTP emission failed after retries")
)

// FieldError describes a validation failure on a single field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (fe FieldError) Error() string {
	return fmt.Sprintf("%s: %s", fe.Field, fe.Message)
}

// ValidationError is a structured error containing one or more per-field failures.
type ValidationError struct {
	Fields []FieldError `json:"fields"`
}

func (ve *ValidationError) Error() string {
	msgs := make([]string, len(ve.Fields))
	for i, f := range ve.Fields {
		msgs[i] = f.Error()
	}
	return fmt.Sprintf("validation failed: %s", strings.Join(msgs, "; "))
}

// IsValidationError reports whether err (or any error in its chain) is a *ValidationError.
func IsValidationError(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}
