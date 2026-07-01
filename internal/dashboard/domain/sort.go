package domain

import "strings"

var validClientListSortBy = map[string]struct{}{
	"displayName":  {},
	"display_name": {},
	"status":       {},
	"createdAt":    {},
	"created_at":   {},
	"updatedAt":    {},
	"updated_at":   {},
}

// NormalizeClientListSortBy returns the sortBy value when allow-listed, or empty when invalid.
func NormalizeClientListSortBy(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if _, ok := validClientListSortBy[raw]; ok {
		return raw
	}
	return ""
}

// NormalizeClientListSortDir returns asc/desc; unknown values default to asc.
func NormalizeClientListSortDir(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "desc":
		return "desc"
	default:
		return "asc"
	}
}
