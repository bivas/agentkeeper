package audit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validEvent() Event {
	return Event{
		SchemaVersion: "1.0",
		Action:        "secret.read",
		Actor:         Actor{ID: "agent-001", Type: ActorTypeAgent},
		Target:        Target{ID: "secret-42", Type: TargetTypeSecret},
		Result:        Result{Status: ResultStatusSuccess},
		Source:        Source{Service: "secret-broker"},
	}
}

func TestValidate_ValidEvent(t *testing.T) {
	err := Validate(validEvent())
	assert.NoError(t, err)
}

func TestValidate_ValidEvent_AllOptionalFields(t *testing.T) {
	e := validEvent()
	e.Actor.Name = "SecretBot"
	e.Actor.Roles = []string{"reader", "writer"}
	e.Target.Name = "db-password"
	e.Result.Reason = ""
	e.Source.Instance = "pod-abc123"
	e.CorrelationID = "req-789"
	e.Metadata = map[string]string{"env": "production"}

	err := Validate(e)
	assert.NoError(t, err)
}

func TestValidate_MissingSchemaVersion(t *testing.T) {
	e := validEvent()
	e.SchemaVersion = ""
	err := Validate(e)
	requireValidationError(t, err, "schemaVersion")
}

func TestValidate_UnknownSchemaVersion(t *testing.T) {
	e := validEvent()
	e.SchemaVersion = "99.0"
	err := Validate(e)
	requireValidationError(t, err, "schemaVersion")
}

func TestValidate_MissingAction(t *testing.T) {
	e := validEvent()
	e.Action = ""
	err := Validate(e)
	requireValidationError(t, err, "action")
}

func TestValidate_ActionTooLong(t *testing.T) {
	e := validEvent()
	e.Action = string(make([]byte, MaxActionLength+1))
	err := Validate(e)
	requireValidationError(t, err, "action")
}

func TestValidate_MissingActorID(t *testing.T) {
	e := validEvent()
	e.Actor.ID = ""
	err := Validate(e)
	requireValidationError(t, err, "actor.id")
}

func TestValidate_MissingActorType(t *testing.T) {
	e := validEvent()
	e.Actor.Type = ""
	err := Validate(e)
	requireValidationError(t, err, "actor.type")
}

func TestValidate_InvalidActorType(t *testing.T) {
	e := validEvent()
	e.Actor.Type = "robot"
	err := Validate(e)
	requireValidationError(t, err, "actor.type")
}

func TestValidate_MissingTargetID(t *testing.T) {
	e := validEvent()
	e.Target.ID = ""
	err := Validate(e)
	requireValidationError(t, err, "target.id")
}

func TestValidate_MissingTargetType(t *testing.T) {
	e := validEvent()
	e.Target.Type = ""
	err := Validate(e)
	requireValidationError(t, err, "target.type")
}

func TestValidate_InvalidTargetType(t *testing.T) {
	e := validEvent()
	e.Target.Type = "database"
	err := Validate(e)
	requireValidationError(t, err, "target.type")
}

func TestValidate_MissingResultStatus(t *testing.T) {
	e := validEvent()
	e.Result.Status = ""
	err := Validate(e)
	requireValidationError(t, err, "result.status")
}

func TestValidate_InvalidResultStatus(t *testing.T) {
	e := validEvent()
	e.Result.Status = "unknown"
	err := Validate(e)
	requireValidationError(t, err, "result.status")
}

func TestValidate_MissingSourceService(t *testing.T) {
	e := validEvent()
	e.Source.Service = ""
	err := Validate(e)
	requireValidationError(t, err, "source.service")
}

func TestValidate_MultipleErrors(t *testing.T) {
	e := Event{} // all required fields missing
	err := Validate(e)
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	assert.GreaterOrEqual(t, len(ve.Fields), 5, "should report errors for multiple missing fields")
}

// requireValidationError asserts that err is a *ValidationError containing
// at least one FieldError whose Field matches the given field path.
func requireValidationError(t *testing.T, err error, field string) {
	t.Helper()
	require.Error(t, err)

	var ve *ValidationError
	require.ErrorAs(t, err, &ve, "expected *ValidationError")

	for _, fe := range ve.Fields {
		if fe.Field == field {
			return
		}
	}
	t.Errorf("expected ValidationError for field %q, got fields: %v", field, ve.Fields)
}
