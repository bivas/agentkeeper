package sessions

// DownstreamSession mirrors a session-manager GET /v1/sessions item (data-model.md).
type DownstreamSession struct {
	SessionID      string  `json:"sessionId"`
	ClientID       string  `json:"clientId"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"createdAt"`
	ExpiresAt      string  `json:"expiresAt"`
	LastActivityAt string  `json:"lastActivityAt"`
	RevokedAt      *string `json:"revokedAt"`
}

// ClientSessionGroup is one aggregated summary row per client (data-model.md).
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
