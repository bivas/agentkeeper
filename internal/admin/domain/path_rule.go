package domain

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// PatternType classifies a PathRule pattern.
type PatternType string

// PatternType enum values.
const (
	PatternTypeExact          PatternType = "exact"
	PatternTypePrefixWildcard PatternType = "prefix_wildcard"
)

const maxPatternLen = 512

// patternCharRegex validates that a pattern contains only allowed characters.
// Allowed: alphanumeric, dash, underscore, slash, dot, asterisk.
var patternCharRegex = regexp.MustCompile(`^[a-zA-Z0-9\-_/.*]+$`)

// PathRule represents a client-level authorization rule granting access to a
// logical secret path or path prefix.
type PathRule struct {
	ID          uuid.UUID
	ClientID    uuid.UUID
	Pattern     string
	PatternType PatternType
	Effect      string
	CreatedAt   time.Time
	CreatedBy   string
}

// DerivePatternType returns the PatternType for a given pattern string.
// Patterns ending with "/*" are prefix_wildcard; all others are exact.
func DerivePatternType(pattern string) PatternType {
	if strings.HasSuffix(pattern, "/*") {
		return PatternTypePrefixWildcard
	}
	return PatternTypeExact
}

// Validate checks all PathRule business rules and returns a *ValidationError
// containing every detected violation (or nil).
func (pr *PathRule) Validate() error {
	var fields []FieldError

	if pr.Pattern == "" {
		fields = append(fields, FieldError{Field: "pattern", Message: "must not be empty"})
	} else {
		if utf8.RuneCountInString(pr.Pattern) > maxPatternLen {
			fields = append(fields, FieldError{Field: "pattern", Message: "must not exceed 512 characters"})
		}
		if !patternCharRegex.MatchString(pr.Pattern) {
			fields = append(fields, FieldError{Field: "pattern", Message: "contains invalid characters"})
		} else if err := validateWildcard(pr.Pattern); err != "" {
			fields = append(fields, FieldError{Field: "pattern", Message: err})
		}
	}

	if pr.PatternType == "" {
		fields = append(fields, FieldError{Field: "patternType", Message: "must not be empty"})
	} else if pr.Pattern != "" && pr.PatternType != DerivePatternType(pr.Pattern) {
		fields = append(fields, FieldError{Field: "patternType", Message: "must match derived pattern type for the given pattern"})
	}

	if pr.Effect != "allow" {
		fields = append(fields, FieldError{Field: "effect", Message: "must be \"allow\""})
	}

	if len(fields) > 0 {
		return NewValidationError(fields...)
	}
	return nil
}

// validateWildcard checks that '*' only appears as the final character after '/'.
func validateWildcard(pattern string) string {
	idx := strings.Index(pattern, "*")
	if idx == -1 {
		return ""
	}
	if idx != len(pattern)-1 {
		return "wildcard '*' must be the last character"
	}
	if idx == 0 || pattern[idx-1] != '/' {
		return "wildcard '*' must follow a '/'"
	}
	return ""
}
