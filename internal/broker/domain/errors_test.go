package domain

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBrokerError_SetsFixedMessage(t *testing.T) {
	tests := []struct {
		category ErrorCategory
		wantMsg  string
	}{
		{ErrCategoryAuthentication, "Authentication failed"},
		{ErrCategoryAuthorization, "Access denied"},
		{ErrCategoryNotFound, "Secret not found"},
		{ErrCategoryInternal, "Internal server error"},
		{ErrCategoryDependencyUnavail, "Service dependency unavailable"},
		{ErrCategorySizeExceeded, "Secret exceeds maximum allowed size"},
		{ErrCategoryIdentityInvalid, "Caller identity invalid"},
	}
	for _, tt := range tests {
		t.Run(string(tt.category), func(t *testing.T) {
			err := NewBrokerError(tt.category, nil)
			assert.Equal(t, tt.wantMsg, err.Message)
			assert.Equal(t, tt.category, err.Category)
		})
	}
}

func TestBrokerError_ErrorString_WithCause(t *testing.T) {
	cause := errors.New("connection refused")
	err := NewBrokerError(ErrCategoryDependencyUnavail, cause)
	assert.Contains(t, err.Error(), "dependency_unavailable")
	assert.Contains(t, err.Error(), "Service dependency unavailable")
	assert.Contains(t, err.Error(), "connection refused")
}

func TestBrokerError_ErrorString_NoCause(t *testing.T) {
	err := NewBrokerError(ErrCategoryNotFound, nil)
	assert.Equal(t, "secret_not_found: Secret not found", err.Error())
}

func TestBrokerError_Unwrap(t *testing.T) {
	cause := errors.New("root cause")
	err := NewBrokerError(ErrCategoryInternal, cause)
	require.ErrorIs(t, err, cause)
}

func TestCategoryToHTTPStatus(t *testing.T) {
	tests := []struct {
		category   ErrorCategory
		wantStatus int
	}{
		{ErrCategoryAuthentication, http.StatusUnauthorized},
		{ErrCategoryAuthorization, http.StatusForbidden},
		{ErrCategoryNotFound, http.StatusNotFound},
		{ErrCategoryInternal, http.StatusInternalServerError},
		{ErrCategoryDependencyUnavail, http.StatusServiceUnavailable},
		{ErrCategorySizeExceeded, http.StatusRequestEntityTooLarge},
		{ErrCategoryIdentityInvalid, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		t.Run(string(tt.category), func(t *testing.T) {
			assert.Equal(t, tt.wantStatus, CategoryToHTTPStatus(tt.category))
		})
	}
}

func TestCategoryToHTTPStatus_Unknown(t *testing.T) {
	assert.Equal(t, http.StatusInternalServerError, CategoryToHTTPStatus("unknown_category"))
}
