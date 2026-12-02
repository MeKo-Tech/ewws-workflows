package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// extractGo lists the test functions of a Go test file: top-level
// `func TestX(t *testing.T)` as "TestX", and suite methods
// `func (s *Suite) TestX()` as "Suite.TestX". A test with a Skip/SkipNow/
// Skipf call among its top-level statements is reported as disabled; a skip
// inside a condition (`if testing.Short() { t.Skip() }`) is not.
func extractGo(src []byte) ([]found, error) {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}

	var out []found

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isTestName(fn.Name.Name) {
			continue
		}

		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			name = recvTypeName(fn.Recv.List[0].Type) + "." + name
		}

		f := found{Name: name, Line: fset.Position(fn.Pos()).Line}

		if fn.Body == nil || len(fn.Body.List) == 0 {
			f.Empty = true
		} else {
			for _, stmt := range fn.Body.List {
				if isSkipCall(stmt) {
					f.Disabled = fmt.Sprintf("skipped unconditionally (line %d)", fset.Position(stmt.Pos()).Line)

					break
				}
			}
		}

		out = append(out, f)
	}

	return out, nil
}

func isTestName(name string) bool {
	rest, ok := strings.CutPrefix(name, "Test")
	if !ok {
		return false
	}

	// TestMain is setup, and "Testing" is not a test: the rune after the
	// prefix must not be lower case (same rule as `go test`).
	if name == "TestMain" {
		return false
	}

	return rest == "" || rest[0] < 'a' || rest[0] > 'z'
}

func recvTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return recvTypeName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvTypeName(t.X)
	case *ast.IndexListExpr:
		return recvTypeName(t.X)
	}

	return "?"
}

func isSkipCall(stmt ast.Stmt) bool {
	es, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}

	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return false
	}

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	switch sel.Sel.Name {
	case "Skip", "SkipNow", "Skipf":
		return true
	}

	return false
}
