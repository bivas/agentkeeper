package domain

import "strings"

// ClientSortBy is an allow-listed client list sort column (API / query param value).
type ClientSortBy string

// Allow-listed client list sort columns.
const (
	ClientSortByDisplayName ClientSortBy = "display_name"
	ClientSortByStatus      ClientSortBy = "status"
	ClientSortByCreatedAt   ClientSortBy = "created_at"
	ClientSortByUpdatedAt   ClientSortBy = "updated_at"
)

// ClientSortDir is the sort direction for client list queries.
type ClientSortDir string

// Client sort directions.
const (
	ClientSortDirAsc  ClientSortDir = "asc"
	ClientSortDirDesc ClientSortDir = "desc"
)

// ParseClientSortBy maps an external sortBy value to an allow-listed column.
// Returns false when the value is empty or not allow-listed.
func ParseClientSortBy(raw string) (ClientSortBy, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "created_at", "createdat":
		return ClientSortByCreatedAt, raw != ""
	case "display_name", "displayname":
		return ClientSortByDisplayName, true
	case "status":
		return ClientSortByStatus, true
	case "updated_at", "updatedat":
		return ClientSortByUpdatedAt, true
	default:
		return "", false
	}
}

// ParseClientSortDir normalizes sort direction; unknown values default to asc.
func ParseClientSortDir(raw string) ClientSortDir {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "desc":
		return ClientSortDirDesc
	default:
		return ClientSortDirAsc
	}
}

// NormalizedClientSort returns the effective sort column and direction for a list query.
func (q ListClientsQuery) NormalizedClientSort() (ClientSortBy, ClientSortDir) {
	sortBy := ClientSortByCreatedAt
	if parsed, ok := ParseClientSortBy(q.SortBy); ok {
		sortBy = parsed
	}
	return sortBy, ParseClientSortDir(q.SortDir)
}

// UsesCustomClientSort reports whether the query requests non-default ordering.
func (q ListClientsQuery) UsesCustomClientSort() bool {
	raw := strings.TrimSpace(q.SortBy)
	if raw == "" {
		return false
	}
	parsed, ok := ParseClientSortBy(raw)
	if !ok {
		return false
	}
	if parsed != ClientSortByCreatedAt {
		return true
	}
	return ParseClientSortDir(q.SortDir) == ClientSortDirDesc
}

// ClientSortSQLColumn maps an allow-listed sort column to a literal SQL identifier.
func ClientSortSQLColumn(sortBy ClientSortBy) (string, bool) {
	switch sortBy {
	case ClientSortByDisplayName:
		return "display_name", true
	case ClientSortByStatus:
		return "status", true
	case ClientSortByCreatedAt:
		return "created_at", true
	case ClientSortByUpdatedAt:
		return "updated_at", true
	default:
		return "", false
	}
}
