// Package audit holds the domain event registry (doc 09 §3–4, checklist F1).
//
// Every domain event the application writes must be registered here with a
// JSON schema for its payload. Schemas must be closed objects
// ("additionalProperties": false) so that no unregistered field, and so no
// personal data by accident, reaches the audit log. CI runs Validate on the
// registry (the "event-registry check").
//
// Events are added together with the code that writes them (events.go).
package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/santhosh-tekuri/jsonschema/v6"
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
	Name     string // e.g. "publication.activated"
	Class    Class
	Platform bool // a platform event has no restaurant (restaurant_id stays NULL)
	// EitherScope marks an event recorded as a platform event for an internal
	// user and as a tenant event for a restaurant user (doc 09 "A (platform
	// when internal)"); Record then accepts it with or without a restaurant.
	EitherScope bool
	// AlsoLogged marks a class A event that is a class B log line when there
	// is no user to record it for (doc 09 "A/B", such as a reset request for
	// an unknown email); LogEvent accepts it with the same schema.
	AlsoLogged bool
	Version    int    // payload shape version, at least 1; bumped when the shape changes
	Schema     string // JSON Schema (draft 2020-12) for the payload
}

// Definitions returns the registered events.
func Definitions() []Definition {
	out := make([]Definition, len(definitions))
	copy(out, definitions)
	return out
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// Validate checks names, classes, versions and schemas of the given
// definitions, and compiles each schema.
func Validate(defs []Definition) error {
	_, err := compile(defs)
	return err
}

// compile validates defs and returns the compiled schema of each event.
func compile(defs []Definition) (map[string]*jsonschema.Schema, error) {
	var errs []error
	compiled := make(map[string]*jsonschema.Schema, len(defs))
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
		if d.Platform && d.EitherScope {
			errs = append(errs, fmt.Errorf("%q: Platform and EitherScope exclude each other", d.Name))
		}
		if d.AlsoLogged && d.Class != ClassAudit {
			errs = append(errs, fmt.Errorf("%q: AlsoLogged needs class A", d.Name))
		}
		if d.Version < 1 {
			errs = append(errs, fmt.Errorf("%q: version must be at least 1", d.Name))
		}
		if err := validateSchema(d.Schema); err != nil {
			errs = append(errs, fmt.Errorf("%q: %w", d.Name, err))
			continue
		}
		sch, err := compileSchema(d.Name, d.Schema)
		if err != nil {
			errs = append(errs, fmt.Errorf("%q: %w", d.Name, err))
			continue
		}
		compiled[d.Name] = sch
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return compiled, nil
}

// compileSchema compiles a JSON Schema document as draft 2020-12.
func compileSchema(name, schema string) (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(schema)))
	if err != nil {
		return nil, fmt.Errorf("schema is not valid JSON: %w", err)
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	url := "menuly://events/" + name + ".json"
	if err := c.AddResource(url, doc); err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	sch, err := c.Compile(url)
	if err != nil {
		return nil, fmt.Errorf("schema does not compile: %w", err)
	}
	return sch, nil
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
