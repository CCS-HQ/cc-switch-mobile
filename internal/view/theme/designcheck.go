package theme

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// CheckDesign checks Go view files in dir do not hardcode raw colors outside theme/.
func CheckDesign(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	forbidden := map[string]bool{
		"Hex": true, "RGB": true, "RGBA": true, "Oklch": true,
		"LightTheme": true, "DarkTheme": true,
	}
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(dir, name)
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		lines := map[int]string{}
		if raw, err := os.ReadFile(path); err == nil {
			for i, l := range strings.Split(string(raw), "\n") {
				lines[i+1] = l
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != "ui" || !forbidden[sel.Sel.Name] {
				return true
			}
			pos := fset.Position(call.Pos())
			if strings.Contains(lines[pos.Line], "design-ok:") {
				return true
			}
			t.Errorf("%s:%d: hardcoded ui.%s; use theme tokens instead", path, pos.Line, sel.Sel.Name)
			return true
		})
	}
}
