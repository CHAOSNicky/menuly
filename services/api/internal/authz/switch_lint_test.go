package authz_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var goRawString = regexp.MustCompile("`[^`]*`")

// internalJoin is the join of an internal user's own roles, which no switch
// touches and which may stand beside a membership in one statement.
var internalJoin = regexp.MustCompile(`internal_role_assignments (\w+)\s+JOIN role_capabilities (\w+) ON \w+\.role_id = \w+\.role_id`)

// bypasses reports the SQL statements that read a member's capabilities from
// role_capabilities, past the role switches (the view member_capabilities).
func bypasses(statements []string) []string {
	var out []string
	for _, s := range statements {
		if strings.Contains(s, "restaurant_memberships") &&
			strings.Count(s, "role_capabilities") > len(internalJoin.FindAllString(s, -1)) {
			out = append(out, s)
		}
	}
	return out
}

func TestNoMemberCapabilityBypassesSwitches(t *testing.T) {
	const own = "internal_role_assignments ira JOIN role_capabilities rc ON rc.role_id = ira.role_id"
	if len(bypasses([]string{"SELECT 1 FROM restaurant_memberships m JOIN role_capabilities rc ON true"})) != 1 ||
		len(bypasses([]string{"SELECT 1 FROM restaurant_memberships m, " + own + " JOIN role_capabilities x ON x.role_id = m.role_id"})) != 1 ||
		len(bypasses([]string{"SELECT 1 FROM restaurant_memberships m, " + own})) != 0 {
		t.Fatal("the check does not tell a member's capabilities from an internal user's")
	}
	checked := 0
	for _, root := range []string{"..", "../../cmd"} {
		tree := os.DirFS(root)
		err := fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/store/") {
				return err
			}
			var statements []string
			switch filepath.Ext(path) {
			case ".sql":
				b, err := fs.ReadFile(tree, path)
				if err != nil {
					return err
				}
				statements = strings.Split(string(b), "-- name:")
			case ".go":
				b, err := fs.ReadFile(tree, path)
				if err != nil {
					return err
				}
				statements = goRawString.FindAllString(string(b), -1)
			default:
				return nil
			}
			checked++
			for _, s := range bypasses(statements) {
				t.Errorf("%s/%s reads member capabilities past the switches: %.200s", root, path, s)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if checked < 30 {
		t.Fatalf("checked only %d files", checked)
	}
}
