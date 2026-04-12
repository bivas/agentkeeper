package audit

import "fmt"

// Validate checks an Event against the canonical audit event schema.
// It returns a *ValidationError with per-field details if validation fails, or nil if valid.
func Validate(e Event) error {
	var errs []FieldError

	if e.SchemaVersion == "" {
		errs = append(errs, FieldError{Field: "schemaVersion", Message: "required"})
	} else if !KnownSchemaVersions[e.SchemaVersion] {
		errs = append(errs, FieldError{Field: "schemaVersion", Message: fmt.Sprintf("unknown version %q", e.SchemaVersion)})
	}

	if e.Action == "" {
		errs = append(errs, FieldError{Field: "action", Message: "required"})
	} else if len(e.Action) > MaxActionLength {
		errs = append(errs, FieldError{Field: "action", Message: fmt.Sprintf("exceeds max length %d", MaxActionLength)})
	}

	errs = validateActor(e.Actor, errs)
	errs = validateTarget(e.Target, errs)
	errs = validateResult(e.Result, errs)
	errs = validateSource(e.Source, errs)

	if len(errs) > 0 {
		return &ValidationError{Fields: errs}
	}
	return nil
}

func validateActor(a Actor, errs []FieldError) []FieldError {
	if a.ID == "" {
		errs = append(errs, FieldError{Field: "actor.id", Message: "required"})
	}
	if a.Type == "" {
		errs = append(errs, FieldError{Field: "actor.type", Message: "required"})
	} else if !IsValidActorType(a.Type) {
		errs = append(errs, FieldError{Field: "actor.type", Message: fmt.Sprintf("invalid actor type %q", a.Type)})
	}
	return errs
}

func validateTarget(t Target, errs []FieldError) []FieldError {
	if t.ID == "" {
		errs = append(errs, FieldError{Field: "target.id", Message: "required"})
	}
	if t.Type == "" {
		errs = append(errs, FieldError{Field: "target.type", Message: "required"})
	} else if !IsValidTargetType(t.Type) {
		errs = append(errs, FieldError{Field: "target.type", Message: fmt.Sprintf("invalid target type %q", t.Type)})
	}
	return errs
}

func validateResult(r Result, errs []FieldError) []FieldError {
	if r.Status == "" {
		errs = append(errs, FieldError{Field: "result.status", Message: "required"})
	} else if !IsValidResultStatus(r.Status) {
		errs = append(errs, FieldError{Field: "result.status", Message: fmt.Sprintf("invalid result status %q", r.Status)})
	}
	return errs
}

func validateSource(s Source, errs []FieldError) []FieldError {
	if s.Service == "" {
		errs = append(errs, FieldError{Field: "source.service", Message: "required"})
	}
	return errs
}
