package tenancy

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// crossRestaurantReads lists the functions of this package allowed to open a
// transaction without a restaurant (db.InTenantTx): the team's reads across
// restaurants, which rely on the internal_read policies (doc 05 §2). Every
// other store call runs in db.InRestaurantTx, which refuses a scope without a
// restaurant (t7-4). Add a function here only with a reason.
var crossRestaurantReads = map[string]string{
	"List":      "the team's list of restaurants: rows come from the internal_read policy of the caller's access mode (D-08), no single restaurant",
	"Assignees": "the picker of team members: users hold no restaurant_id, the rows are the internal users who hold restaurants.access_all",
}

func TestTenancyUsesRestaurantTx(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob: %v (%d files)", err, len(files))
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "InTenantTx" {
					return true
				}
				if _, allowed := crossRestaurantReads[fn.Name.Name]; !allowed {
					t.Errorf("%s: %s calls db.InTenantTx; use db.InRestaurantTx or list it in crossRestaurantReads with a reason",
						fset.Position(sel.Pos()), fn.Name.Name)
				}
				return true
			})
		}
	}
}
