package sessions

// DownstreamSession mirrors a session-manager GET /v1/sessions item (data-model.md).
//
// APIKeyPrefix is not currently returned by session-manager's /v1/sessions response
// (sessions are keyed by a random session token, not linked to an api_keys row), so
// this always decodes to nil for now. It is kept as an explicit nullable field so the
// flat per-client contract (sessions-consumption.md §2, "blank when absent") is honored
// without fabricating a value, and so the field lights up for free once session-manager
// starts returning it.
type DownstreamSession struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RotatedAt      *string `json:"rotatedAt"`
	RevokedAt      *string `json:"revokedAt"`
	APIKeyPrefix   *string `json:"apiKeyPrefix"`
}

// ClientSessionItem is one row of GET /api/sessions?client_id={id}&group=false — the
// flat, ungrouped per-client session list (contracts/sessions-consumption.md §2).
type ClientSessionItem struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	APIKeyPrefix   *string `json:"apiKeyPrefix"`
}

// ClientSessionsPage is the flat per-client session-list response envelope.
type ClientSessionsPage struct {
	Sessions   []ClientSessionItem `json:"sessions"`
	NextCursor string              `json:"nextCursor"`
}

// ClientSessionGroup is one aggregated summary row per client (data-model.md).
//
// LatestRotationAt is empty-string-as-absent by contract (AGG-2 / FR-009):
// "" means no session in the group has ever rotated, and the field is always
// present (never omitted) so the response shape stays stable for existing
// consumers (FR-008/SC-003) — unlike the domain/DB layer's *time.Time nil
// convention for the same underlying data.
type ClientSessionGroup struct {
	ClientID          string `json:"clientId"`
	ClientName        string `json:"clientName"`
	SessionCount      int    `json:"sessionCount"`
	EarliestCreatedAt string `json:"earliestCreatedAt"`
	LatestExpiresAt   string `json:"latestExpiresAt"`
	LatestActivityAt  string `json:"latestActivityAt"`
	LatestRotationAt  string `json:"latestRotationAt"`
}

// GroupedSessionsPage is the grouped-read response envelope (data-model.md).
type GroupedSessionsPage struct {
	Groups     []ClientSessionGroup `json:"groups"`
	NextCursor string               `json:"nextCursor"`
}

// RevokeResult classifies the outcome of a revoke fan-out (data-model.md).
type RevokeResult string

const (
	// RevokeResultSuccess indicates a fresh or idempotent downstream revoke.
	RevokeResultSuccess RevokeResult = "success"
	// RevokeResultNotFound indicates the session id was unknown downstream.
	RevokeResultNotFound RevokeResult = "not_found"
	// RevokeResultInvalid indicates the BFF rejected the request before fan-out.
	RevokeResultInvalid RevokeResult = "invalid"
	// RevokeResultUpstreamError indicates downstream transport or 5xx failure.
	RevokeResultUpstreamError RevokeResult = "upstream_error"
)

// RevokeOutcome is the mapped result of fanning out to session-manager DELETE /v1/sessions/{id}.
type RevokeOutcome struct {
	SessionID        string
	Status           string
	DownstreamStatus int
	Outcome          RevokeResult
	Idempotent       bool
}

// RevokeResponse is the successful BFF revoke payload.
type RevokeResponse struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
}
