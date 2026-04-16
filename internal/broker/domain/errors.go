package domain

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrorCategory classifies broker errors for fixed client-facing messages.
type ErrorCategory string

// Broker error categories for client-facing error classification.
const (
	ErrCategoryAuthentication    ErrorCategory = "authentication_failed"
	ErrCategoryAuthorization     ErrorCategory = "authorization_denied"
	ErrCategoryValidation        ErrorCategory = "validation_error"
	ErrCategoryNotFound          ErrorCategory = "secret_not_found"
	ErrCategoryInternal          ErrorCategory = "internal_error"
	ErrCategoryDependencyUnavail ErrorCategory = "dependency_unavailable"
	ErrCategorySizeExceeded      ErrorCategory = "size_exceeded"
	ErrCategoryIdentityInvalid   ErrorCategory = "identity_invalid"
)

var categoryMessages = map[ErrorCategory]string{
	ErrCategoryAuthentication:    "Authentication failed",
	ErrCategoryAuthorization:     "Access denied",
	ErrCategoryValidation:        "Invalid secret path",
	ErrCategoryNotFound:          "Secret not found",
	ErrCategoryInternal:          "Internal server error",
	ErrCategoryDependencyUnavail: "Service dependency unavailable",
	ErrCategorySizeExceeded:      "Secret exceeds maximum allowed size",
	ErrCategoryIdentityInvalid:   "Caller identity invalid",
}

var categoryHTTPStatus = map[ErrorCategory]int{
	ErrCategoryAuthentication:    http.StatusUnauthorized,
	ErrCategoryAuthorization:     http.StatusForbidden,
	ErrCategoryValidation:        http.StatusBadRequest,
	ErrCategoryNotFound:          http.StatusNotFound,
	ErrCategoryInternal:          http.StatusInternalServerError,
	ErrCategoryDependencyUnavail: http.StatusServiceUnavailable,
	ErrCategorySizeExceeded:      http.StatusRequestEntityTooLarge,
	ErrCategoryIdentityInvalid:   http.StatusServiceUnavailable,
}

// BrokerError is a categorized error with a fixed client-facing message.
// Cause is internal and never serialized to clients.
type BrokerError struct {
	Category ErrorCategory
	Message  string
	Cause    error
}

// NewBrokerError creates a BrokerError with the fixed message for the category.
func NewBrokerError(category ErrorCategory, cause error) *BrokerError {
	msg, ok := categoryMessages[category]
	if !ok {
		msg = "Internal server error"
	}
	return &BrokerError{
		Category: category,
		Message:  msg,
		Cause:    cause,
	}
}

func (e *BrokerError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Category, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Category, e.Message)
}

func (e *BrokerError) Unwrap() error {
	return e.Cause
}

// CategoryToHTTPStatus maps an ErrorCategory to the appropriate HTTP status code.
func CategoryToHTTPStatus(cat ErrorCategory) int {
	if status, ok := categoryHTTPStatus[cat]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// Sentinel errors for dependency unavailability.
var (
	ErrSessionManagerUnavailable = errors.New("session-manager unavailable")
	ErrClientAdminUnavailable    = errors.New("client-admin unavailable")
)

// ErrKeyRejected indicates the session-manager definitively rejected
// the API key (HTTP 401/403/404/410). Distinguished from transient
// infrastructure errors so callers can audit revocation vs. retryable failures.
var ErrKeyRejected = errors.New("api key rejected")
