package identity_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
)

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
		got, err := identity.ValidateEmail(in)
		if ok != (err == nil) {
			t.Errorf("ValidateEmail(%q): %v", in, err)
		}
		if err != nil && !errors.Is(err, identity.ErrInvalidEmail) {
			t.Errorf("ValidateEmail(%q): %v", in, err)
		}
		if ok && got != strings.TrimSpace(in) {
			t.Errorf("ValidateEmail(%q) = %q", in, got)
		}
	}
}
