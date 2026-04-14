package domain

import (
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const maxRoleNameLen = 64

// Role represents a named capability that can be assigned to clients.
type Role struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
}

// Validate checks all Role business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (r *Role) Validate() error {
	var fields []FieldError

	if r.Name == "" {
		fields = append(fields, FieldError{Field: "name", Message: "must not be empty"})
	} else {
		if utf8.RuneCountInString(r.Name) > maxRoleNameLen {
			fields = append(fields, FieldError{Field: "name", Message: "must not exceed 64 characters"})
		}
		if r.Name != lowercaseASCII(r.Name) {
			fields = append(fields, FieldError{Field: "name", Message: "must be lowercase"})
		}
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}

// lowercaseASCII returns s with all ASCII uppercase letters converted to lowercase.
func lowercaseASCII(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}
