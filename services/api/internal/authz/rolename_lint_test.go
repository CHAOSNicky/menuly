package authz_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
)

// Invariant 12 (D-07): code checks capabilities, never role names. No string
// literal equal to a system role key is compared with == or != or used as a
// switch case anywhere under internal/ except in package authz.
func TestNoRoleNameComparisons(t *testing.T) {
	keys := map[string]bool{}
	for _, r := range authz.SystemRoles {
		keys[r.Key] = true
	}
	isRoleLit := func(e ast.Expr) (string, bool) {
		lit, ok := e.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(lit.Value)
		return s, err == nil && keys[s]
	}

	fset := token.NewFileSet()
	scanned := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if filepath.Base(path) == "authz" && filepath.Base(filepath.Dir(path)) == "internal" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		scanned++
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BinaryExpr:
				if n.Op == token.EQL || n.Op == token.NEQ {
					for _, side := range []ast.Expr{n.X, n.Y} {
						if s, ok := isRoleLit(side); ok {
							t.Errorf("%s: role key %q compared with %s; check a capability instead", fset.Position(n.Pos()), s, n.Op)
						}
					}
				}
			case *ast.CaseClause:
				for _, e := range n.List {
					if s, ok := isRoleLit(e); ok {
						t.Errorf("%s: role key %q used as a switch case; check a capability instead", fset.Position(e.Pos()), s)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 10 {
		t.Fatalf("scanned only %d files; the walk is broken", scanned)
	}
}
