package tenancy

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// crossRestaurantReads lists the methods (Receiver.Name) of this package allowed to open a
// transaction without a restaurant (db.InTenantTx): the team's reads across
// restaurants, which rely on the internal_read policies (doc 05 §2). Every
// other store call runs in db.InRestaurantTx, which refuses a scope without a
// restaurant (t7-4). Add a function here only with a reason.
var crossRestaurantReads = map[string]string{
	"Restaurants.List":      "the team's list of restaurants: rows come from the internal_read policy of the caller's access mode (D-08), no single restaurant",
	"Restaurants.Assignees": "the picker of team members: users hold no restaurant_id, the rows are the internal users who hold restaurants.access_all",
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
			name := qualifiedName(fn)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "InTenantTx" {
					return true
				}
				if _, allowed := crossRestaurantReads[name]; !allowed {
					t.Errorf("%s: %s calls db.InTenantTx; use db.InRestaurantTx or list it in crossRestaurantReads with a reason",
						fset.Position(sel.Pos()), name)
				}
				return true
			})
		}
	}
}

// qualifiedName is Receiver.Name for a method (pointer or not) and Name for a
// function, so one entry never covers a same-named method of another type.
func qualifiedName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	typ := fn.Recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	if id, ok := typ.(*ast.Ident); ok {
		return id.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}
