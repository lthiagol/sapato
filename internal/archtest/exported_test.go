package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// untestedOK lists exported functions without a direct test when this check was
// added. Remove an entry once it has a test; the check fails on stale entries.
var untestedOK = []string{
	"config.ValidAgentName",
	"config.ValidateIcons",
	"config.ValidateTheme",
	"vault.ValidateCompat",
}

// interfaceMethods are reached through an interface, not called by name in tests.
var interfaceMethods = []string{"Error", "Unwrap", "String", "Is", "As"}

// TestExportedFuncsHaveTests checks the CLAUDE.md rule: every exported function in
// ops, vault, target, hashdir and config is named by a test in its package.
func TestExportedFuncsHaveTests(t *testing.T) {
	var missing []string
	for _, pkg := range []string{"ops", "vault", "target", "hashdir", "config"} {
		files, err := filepath.Glob(filepath.Join("../../internal", pkg, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		exported := map[string]token.Position{}
		named := map[string]bool{}
		for _, path := range files {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(path, "_test.go") {
				ast.Inspect(f, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						named[id.Name] = true
					}
					return true
				})
				continue
			}
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || !fd.Name.IsExported() {
					continue
				}
				name := fd.Name.Name
				if fd.Recv != nil {
					typ := fd.Recv.List[0].Type
					if s, ok := typ.(*ast.StarExpr); ok {
						typ = s.X
					}
					id, ok := typ.(*ast.Ident)
					if !ok || !id.IsExported() || slices.Contains(interfaceMethods, name) {
						continue
					}
					name = id.Name + "." + name
				}
				exported[pkg+"."+name] = fset.Position(fd.Pos())
			}
		}
		for full, pos := range exported {
			if !named[full[strings.LastIndex(full, ".")+1:]] {
				missing = append(missing, full)
				if !slices.Contains(untestedOK, full) {
					t.Errorf("%s: %s has no test in internal/%s", pos, full, pkg)
				}
			}
		}
	}
	for _, ok := range untestedOK {
		if !slices.Contains(missing, ok) {
			t.Errorf("untestedOK lists %s, which now has a test or is gone: remove it", ok)
		}
	}
}
