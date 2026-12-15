package authz_test

import (
	"os"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
)

// matrixRows returns the first cell of every table row in doc 04 section 6.
func matrixRows(t *testing.T) map[string]bool {
	t.Helper()
	b, err := os.ReadFile("../../../../docs/04-domain-model.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]bool{}
	inSection := false
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "## 6."):
			inSection = true
		case strings.HasPrefix(line, "## 7."):
			inSection = false
		case inSection && strings.HasPrefix(line, "| "):
			cell := strings.TrimSpace(strings.Split(line, "|")[1])
			rows[cell] = true
		}
	}
	return rows
}

func TestEveryCapabilityHasMatrixRow(t *testing.T) {
	rows := matrixRows(t)
	if len(rows) < 30 {
		t.Fatalf("read only %d matrix rows from doc 04 section 6", len(rows))
	}
	for _, c := range authz.All() {
		if c.MatrixRow == "" || !rows[c.MatrixRow] {
			t.Errorf("%s: MatrixRow %q is not a row of doc 04 section 6", c.Name, c.MatrixRow)
		}
	}
}

// Every capability row of doc 04 section 6 maps to at least one capability, so
// a new row cannot be added without code.
func TestEveryMatrixRowHasCapability(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range authz.All() {
		covered[c.MatrixRow] = true
	}
	for row := range matrixRows(t) {
		if row == "Capability" || strings.HasPrefix(row, ":-") || strings.HasPrefix(row, "---") {
			continue
		}
		// "Publish" (restaurant table) is internal only: no restaurant capability.
		if row == "Publish" {
			continue
		}
		if !covered[row] {
			t.Errorf("doc 04 section 6 row %q has no capability", row)
		}
	}
}
