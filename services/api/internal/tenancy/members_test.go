package tenancy

import (
	"errors"
	"strings"
	"testing"
)

func TestAssignableRolesNeverIncludeOwner(t *testing.T) {
	for role, want := range map[string]bool{"manager": true, "staff": true, "owner": false, "support": false, "": false, "Manager": false} {
		if got := AssignableRole(role); got != want {
			t.Errorf("AssignableRole(%q) = %v, want %v", role, got, want)
		}
	}
}

func TestValidateEmail(t *testing.T) {
	for in, ok := range map[string]bool{
		"a@example.test":                 true,
		"  a.b+c@example.test  ":         true,
		"":                               false,
		"a":                              false,
		"Name <a@example.test>":          false,
		"a@example.test, b@example.test": false,
		"a b@example.test":               false,
		strings.Repeat("a", 320) + "@example.test": false,
	} {
		got, err := ValidateEmail(in)
		if ok != (err == nil) {
			t.Errorf("ValidateEmail(%q): %v", in, err)
		}
		if err != nil && !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("ValidateEmail(%q): %v", in, err)
		}
		if ok && got != strings.TrimSpace(in) {
			t.Errorf("ValidateEmail(%q) = %q", in, got)
		}
	}
}
