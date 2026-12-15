package authz_test

import (
	"os"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
)

// matrixRows returns, for each subsection of doc 04 section 6 ("6.1", "6.2"),
// the first cell of every table row.
func matrixRows(t *testing.T) map[string]map[string]bool {
	t.Helper()
	b, err := os.ReadFile("../../../../docs/04-domain-model.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]map[string]bool{"6.1": {}, "6.2": {}}
	section := ""
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "### 6.1"):
			section = "6.1"
		case strings.HasPrefix(line, "### 6.2"):
			section = "6.2"
		case strings.HasPrefix(line, "## "):
			section = ""
		case section != "" && strings.HasPrefix(line, "| "):
			cell := strings.TrimSpace(strings.Split(line, "|")[1])
			rows[section][cell] = true
		}
	}
	return rows
}

// Internal capabilities name a row of 6.1; restaurant capabilities a row of 6.2.
func TestEveryCapabilityHasMatrixRow(t *testing.T) {
	rows := matrixRows(t)
	if len(rows["6.1"]) < 15 || len(rows["6.2"]) < 20 {
		t.Fatalf("read %d and %d matrix rows from doc 04 section 6", len(rows["6.1"]), len(rows["6.2"]))
	}
	want := map[string]string{authz.ScopeInternal: "6.1", authz.ScopeRestaurant: "6.2"}
	for _, c := range authz.All() {
		if c.MatrixRow == "" || !rows[want[c.Scope]][c.MatrixRow] {
			t.Errorf("%s (%s): MatrixRow %q is not a row of doc 04 section %s", c.Name, c.Scope, c.MatrixRow, want[c.Scope])
		}
	}
}

// Rows that are not capabilities: "Publish" (restaurant table) is internal
// only, and the UI language is a per-user setting of every signed-in user
// (D-101).
var rowsWithoutCapability = map[string]bool{
	"Capability": true,
	"Publish":    true,
	"Choose dashboard UI language (English / Kannada, D-28): a per-user setting of every signed-in user, internal users included, not a capability (D-101)": true,
}

// Every other row of doc 04 section 6 maps to at least one capability, so a
// new row cannot be added without code.
func TestEveryMatrixRowHasCapability(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range authz.All() {
		covered[c.MatrixRow] = true
	}
	rows := matrixRows(t)
	for _, section := range rows {
		for row := range section {
			if strings.HasPrefix(row, ":-") || strings.HasPrefix(row, "---") || rowsWithoutCapability[row] {
				continue
			}
			if !covered[row] {
				t.Errorf("doc 04 section 6 row %q has no capability", row)
			}
		}
	}
	for row := range rowsWithoutCapability {
		if row != "Capability" && !rows["6.1"][row] && !rows["6.2"][row] {
			t.Errorf("exempt row %q is not in doc 04 section 6", row)
		}
	}
}
