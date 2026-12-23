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
	return parseMatrix(string(b))
}

// parseMatrix reads only the tables of built tasks: any other heading, such as
// 6.3, ends the section.
func parseMatrix(doc string) map[string]map[string]bool {
	rows := map[string]map[string]bool{"6.1": {}, "6.2": {}}
	section := ""
	for _, line := range strings.Split(doc, "\n") {
		switch {
		case strings.HasPrefix(line, "### 6.1"):
			section = "6.1"
		case strings.HasPrefix(line, "### 6.2"):
			section = "6.2"
		case strings.HasPrefix(line, "## "), strings.HasPrefix(line, "### "):
			section = ""
		case section != "" && strings.HasPrefix(line, "| "):
			cell := strings.TrimSpace(strings.Split(line, "|")[1])
			rows[section][cell] = true
		}
	}
	return rows
}

func TestMatrixReadsOnlyBuiltSections(t *testing.T) {
	rows := parseMatrix("### 6.1 A\n| one |\n### 6.2 B\n| two |\n### 6.3 Later\n| three |\n")
	if !rows["6.1"]["one"] || !rows["6.2"]["two"] || len(rows["6.1"])+len(rows["6.2"]) != 2 {
		t.Fatalf("rows = %v", rows)
	}
	b, err := os.ReadFile("../../../../docs/04-domain-model.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	if !strings.Contains(doc, "\n### 6.3 Rows of tasks not built yet") || strings.Contains(doc, "\n## 6A.") {
		t.Fatal("doc 04 section 6 does not hold 6.3, or still holds 6A")
	}
}

// Internal capabilities name a row of 6.1; restaurant capabilities a row of 6.2.
func TestEveryCapabilityHasMatrixRow(t *testing.T) {
	rows := matrixRows(t)
	if len(rows["6.1"]) < 15 || len(rows["6.2"]) < 20 {
		t.Fatalf("read %d and %d matrix rows from doc 04 section 6", len(rows["6.1"]), len(rows["6.2"]))
	}
	want := map[string]string{authz.ScopeInternal: "6.1", authz.ScopeRestaurant: "6.2"}
	for _, c := range authz.All() {
		if c.Retired {
			continue
		}
		if c.MatrixRow == "" || !rows[want[c.Scope]][c.MatrixRow] {
			t.Errorf("%s (%s): MatrixRow %q is not a row of doc 04 section %s", c.Name, c.Scope, c.MatrixRow, want[c.Scope])
		}
	}
}

// Rows that are not capabilities: the UI language is a per-user setting of
// every signed-in user (D-101).
var rowsWithoutCapability = map[string]bool{
	"Capability": true,
	"Choose dashboard UI language (English / Kannada / Hindi / Tamil, D-139): a per-user setting of every signed-in user, internal users included, not a capability (D-101)": true,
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
