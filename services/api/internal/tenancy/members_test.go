package tenancy

import (
	"testing"
)

func TestAssignableRolesNeverIncludeOwner(t *testing.T) {
	for role, want := range map[string]bool{"manager": true, "staff": true, "owner": false, "support": false, "": false, "Manager": false} {
		if got := AssignableRole(role); got != want {
			t.Errorf("AssignableRole(%q) = %v, want %v", role, got, want)
		}
	}
}
