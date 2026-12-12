package audit

import "testing"

// TestRegistryIsValid is the CI event-registry check.
func TestRegistryIsValid(t *testing.T) {
	if err := Validate(Definitions()); err != nil {
		t.Fatal(err)
	}
}

const closedSchema = `{"type":"object","additionalProperties":false,"properties":{"x":{"type":"string"}}}`

func TestValidateAcceptsWellFormedEvent(t *testing.T) {
	err := Validate([]Definition{{Name: "publication.activated", Class: ClassAudit, Schema: closedSchema}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejects(t *testing.T) {
	cases := map[string][]Definition{
		"bad name":        {{Name: "PublicationActivated", Class: ClassAudit, Schema: closedSchema}},
		"single segment":  {{Name: "publication", Class: ClassAudit, Schema: closedSchema}},
		"duplicate":       {{Name: "a.b", Class: ClassAudit, Schema: closedSchema}, {Name: "a.b", Class: ClassLog, Schema: closedSchema}},
		"bad class":       {{Name: "a.b", Class: "C", Schema: closedSchema}},
		"invalid json":    {{Name: "a.b", Class: ClassAudit, Schema: `{`}},
		"not object":      {{Name: "a.b", Class: ClassAudit, Schema: `{"type":"string"}`}},
		"open schema":     {{Name: "a.b", Class: ClassAudit, Schema: `{"type":"object","properties":{}}`}},
		"no properties":   {{Name: "a.b", Class: ClassAudit, Schema: `{"type":"object","additionalProperties":false}`}},
		"explicitly open": {{Name: "a.b", Class: ClassAudit, Schema: `{"type":"object","additionalProperties":true,"properties":{}}`}},
	}
	for name, defs := range cases {
		t.Run(name, func(t *testing.T) {
			if Validate(defs) == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
