// Package domain holds dashboard BFF domain types and port interfaces.
package domain

// ClientSummary is the lean list projection for GET /api/users (US1).
type ClientSummary struct {
	ID                       string `json:"id"`
	DisplayName              string `json:"displayName"`
	Status                   string `json:"status"`
	CreatedAt                string `json:"createdAt"`
	UpdatedAt                string `json:"updatedAt"`
	ActiveSessionCount       int    `json:"activeSessionCount"`
	ActiveSessionCountCapped bool   `json:"activeSessionCountCapped"`
}

// ClientCore is the client record without embedded collections.
type ClientCore struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
	DeletedAt   *string           `json:"deletedAt,omitempty"`
}

// RoleRef is a role assignment reference on a client profile.
type RoleRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

// PathRule is a client path-rule entry.
type PathRule struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

// APIKeySummary is a non-secret API key list item.
type APIKeySummary struct {
	ID              string  `json:"id"`
	ClientID        string  `json:"clientId"`
	KeyPrefix       string  `json:"keyPrefix"`
	Status          string  `json:"status"`
	CreatedAt       string  `json:"createdAt"`
	ExpiresAt       *string `json:"expiresAt,omitempty"`
	LastValidatedAt *string `json:"lastValidatedAt,omitempty"`
}

// ClientDetail is the composite hub view for GET /api/users/{clientId} (US2).
type ClientDetail struct {
	Client                   ClientCore      `json:"client"`
	Roles                    []RoleRef       `json:"roles"`
	PathRules                []PathRule      `json:"pathRules"`
	APIKeys                  []APIKeySummary `json:"apiKeys"`
	ActiveSessionCount       int             `json:"activeSessionCount"`
	ActiveSessionCountCapped bool            `json:"activeSessionCountCapped"`
}

// APIKeyCreated is returned once by POST .../api-keys (US5).
type APIKeyCreated struct {
	ID        string  `json:"id"`
	ClientID  string  `json:"clientId"`
	Key       string  `json:"key"`
	KeyPrefix string  `json:"keyPrefix"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"createdAt"`
	ExpiresAt *string `json:"expiresAt,omitempty"`
}

// CredentialCreated is returned once by POST .../credentials (US5).
type CredentialCreated struct {
	CredentialID string `json:"credentialId"`
	ClientID     string `json:"clientId"`
	Secret       string `json:"secret"`
	CreatedAt    string `json:"createdAt"`
}

// ClientCreated is the acknowledgement for POST /api/users (US3).
type ClientCreated struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

// RoleAssignment is the acknowledgement for POST .../roles (US4).
type RoleAssignment struct {
	ClientID string `json:"clientId"`
	RoleID   string `json:"roleId"`
}

// PathRuleCreated is the acknowledgement for POST .../path-rules (US4).
type PathRuleCreated struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

// SessionsRevoked is the acknowledgement for POST .../sessions/revoke-all (US6).
type SessionsRevoked struct {
	ClientID     string `json:"clientId"`
	RevokedCount int    `json:"revokedCount"`
}

// ClientProfile is the client-admin anchor profile (client + roles + path rules).
type ClientProfile struct {
	Client    ClientCore
	Roles     []RoleRef
	PathRules []PathRule
}

// ListClientsQuery carries validated list parameters forwarded to client-admin.
type ListClientsQuery struct {
	PageSize  int
	Cursor    string
	Offset    *int
	Statuses  []string
	NameQuery string
	SortBy    string
	SortDir   string
}

// ClientListPage is a paginated client summary list.
type ClientListPage struct {
	Clients    []ClientSummary
	NextCursor string
}

// Operator-intent action verbs (audit-events.md §2.1).
const (
	ActionClientCreate     = "client.create"
	ActionClientDelete     = "client.delete"
	ActionRoleAssign       = "role.assign"
	ActionRoleRevoke       = "role.revoke"
	ActionPathRuleGrant    = "path_rule.grant"
	ActionPathRuleRevoke   = "path_rule.revoke"
	ActionAPIKeyCreate     = "api_key.create"
	ActionAPIKeyRevoke     = "api_key.revoke"
	ActionCredentialCreate = "credential.create"
	ActionSessionRevokeAll = "session.revoke_all"
)

// Non-secret operator-intent metadata keys (audit-events.md §2.1, research R9).
const (
	MetaKeyPrefix       = "prefix"
	MetaKeyCredentialID = "credential_id"
	MetaKeyRoleID       = "role_id"
	MetaKeyPathRuleID   = "path_rule_id"
	MetaKeyRevokedCount = "revoked_count"
	MetaKeyDisplayName  = "displayName"
	MetaKeyPattern      = "pattern"
)
