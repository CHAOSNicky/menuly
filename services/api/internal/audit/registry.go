// Package audit holds the domain event registry (doc 09 §3–4, checklist F1).
//
// Every domain event the application writes must be registered here with a
// JSON schema for its payload. Schemas must be closed objects
// ("additionalProperties": false) so that no unregistered field, and so no
// personal data by accident, reaches the audit log. CI runs Validate on the
// registry (the "event-registry check").
//
// T2 ships the registry and its check with no events; events are added from T4
// onward together with the code that writes them.
package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// Class says where an event is recorded (doc 09 §3).
type Class string

const (
	// ClassAudit events are persisted in audit_logs in the same transaction as the change.
	ClassAudit Class = "A"
	// ClassLog events are structured log lines and metrics.
	ClassLog Class = "B"
)

// Definition is one registered event.
type Definition struct {
	Name   string // e.g. "publication.activated"
	Class  Class
	Schema string // JSON Schema (draft 2020-12) for the payload
}

var definitions = []Definition{}

// Definitions returns the registered events.
func Definitions() []Definition {
	out := make([]Definition, len(definitions))
	copy(out, definitions)
	return out
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// Validate checks names, classes and schemas of the given definitions.
func Validate(defs []Definition) error {
	var errs []error
	seen := make(map[string]bool, len(defs))
	for _, d := range defs {
		if !namePattern.MatchString(d.Name) {
			errs = append(errs, fmt.Errorf("%q: name must be dotted lower_snake_case, e.g. publication.activated", d.Name))
		}
		if seen[d.Name] {
			errs = append(errs, fmt.Errorf("%q: registered more than once", d.Name))
		}
		seen[d.Name] = true
		if d.Class != ClassAudit && d.Class != ClassLog {
			errs = append(errs, fmt.Errorf("%q: class must be A or B", d.Name))
		}
		if err := validateSchema(d.Schema); err != nil {
			errs = append(errs, fmt.Errorf("%q: %w", d.Name, err))
		}
	}
	return errors.Join(errs...)
}

func validateSchema(schema string) error {
	var s map[string]any
	if err := json.Unmarshal([]byte(schema), &s); err != nil {
		return fmt.Errorf("schema is not valid JSON: %w", err)
	}
	if s["type"] != "object" {
		return errors.New(`schema must have "type": "object"`)
	}
	if ap, ok := s["additionalProperties"].(bool); !ok || ap {
		return errors.New(`schema must set "additionalProperties": false`)
	}
	if _, ok := s["properties"].(map[string]any); !ok {
		return errors.New(`schema must declare "properties"`)
	}
	return nil
}
