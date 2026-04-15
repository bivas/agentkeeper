package audit

import "time"

// Event represents a single security-relevant action in the audit trail.
// Callers populate business fields; the system generates ID and Timestamp on acceptance.
type Event struct {
	ID            string            `json:"id"`
	Timestamp     time.Time         `json:"timestamp"`
	SchemaVersion string            `json:"schemaVersion"`
	Action        string            `json:"action"`
	Actor         Actor             `json:"actor"`
	Target        Target            `json:"target"`
	Result        Result            `json:"result"`
	Source        Source            `json:"source"`
	CorrelationID string            `json:"correlationId,omitempty"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

// Actor is the entity that performed the audited action.
type Actor struct {
	ID    string   `json:"id"`
	Type  string   `json:"type"`
	Name  string   `json:"name,omitempty"`
	Roles []string `json:"roles,omitempty"`
}

// Valid actor types.
const (
	ActorTypeClient   = "client"
	ActorTypeAgent    = "agent"
	ActorTypeOperator = "operator"
	ActorTypeSystem   = "system"
)

// Target is the resource acted upon.
type Target struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
}

// Valid target types.
const (
	TargetTypeSecret   = "secret"
	TargetTypeClient   = "client"
	TargetTypeSession  = "session"
	TargetTypeRole     = "role"
	TargetTypeProvider = "provider"
	TargetTypeAPIKey   = "api_key"
)

// Result is the outcome of the audited action.
type Result struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// Valid result statuses.
const (
	ResultStatusSuccess = "success"
	ResultStatusDenied  = "denied"
	ResultStatusError   = "error"
)

// Source identifies the service that emitted the event.
type Source struct {
	Service  string `json:"service"`
	Instance string `json:"instance,omitempty"`
}

// MaxActionLength is the maximum allowed length for the Action field.
const MaxActionLength = 256

// KnownSchemaVersions lists the schema versions accepted by the validator.
var KnownSchemaVersions = map[string]bool{
	"1.0": true,
}

// validActorTypes enumerates allowed Actor.Type values.
var validActorTypes = map[string]bool{
	ActorTypeClient:   true,
	ActorTypeAgent:    true,
	ActorTypeOperator: true,
	ActorTypeSystem:   true,
}

// validTargetTypes enumerates allowed Target.Type values.
var validTargetTypes = map[string]bool{
	TargetTypeSecret:   true,
	TargetTypeClient:   true,
	TargetTypeSession:  true,
	TargetTypeRole:     true,
	TargetTypeProvider: true,
	TargetTypeAPIKey:   true,
}

// validResultStatuses enumerates allowed Result.Status values.
var validResultStatuses = map[string]bool{
	ResultStatusSuccess: true,
	ResultStatusDenied:  true,
	ResultStatusError:   true,
}

// IsValidActorType reports whether t is a known actor type.
func IsValidActorType(t string) bool { return validActorTypes[t] }

// IsValidTargetType reports whether t is a known target type.
func IsValidTargetType(t string) bool { return validTargetTypes[t] }

// IsValidResultStatus reports whether s is a known result status.
func IsValidResultStatus(s string) bool { return validResultStatuses[s] }
