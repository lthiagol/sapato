// Package archtest checks the project rules of CLAUDE.md and spec §10 that the
// compiler does not: package layering, no $HOME below cli/tui, error wrapping,
// and no TODO stubs.
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/lthiagol/sapato/"

// core packages hold the logic and take resolved paths (spec §10): they never import
// cli or tui and never read $HOME.
var core = []string{"config", "vault", "hashdir", "target", "ops"}

// forbidden lists, per package under internal/, the internal packages it may not import.
var forbidden = map[string][]string{
	"config":  {"vault", "hashdir", "target", "ops", "cli", "tui"},
	"hashdir": {"config", "vault", "target", "ops", "cli", "tui"},
	"target":  {"ops", "cli", "tui"},
	"vault":   {"target", "ops", "cli", "tui"},
	"ops":     {"cli", "tui"},
	"tui":     {"cli"},
}

type goFile struct {
	pkg  string // directory under internal/, e.g. "ops" or "tui/theme"
	path string
	ast  *ast.File
	fset *token.FileSet
}

// sources parses every non-test .go file under internal/ and cmd/.
func sources(t *testing.T) []goFile {
	t.Helper()
	var out []goFile
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, p, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel("../../internal", filepath.Dir(p))
			out = append(out, goFile{pkg: filepath.ToSlash(rel), path: p, ast: f, fset: fset})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func top(pkg string) string { return strings.SplitN(pkg, "/", 2)[0] }

func TestLayering(t *testing.T) {
	for _, f := range sources(t) {
		for _, imp := range f.ast.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			dep, ok := strings.CutPrefix(path, module+"internal/")
			if !ok {
				continue
			}
			for _, bad := range forbidden[top(f.pkg)] {
				if top(dep) == bad {
					t.Errorf("%s: internal/%s must not import internal/%s", f.fset.Position(imp.Pos()), f.pkg, dep)
				}
			}
		}
	}
}

func TestCoreNeverReadsHome(t *testing.T) {
	for _, f := range sources(t) {
		isCore := false
		for _, c := range core {
			isCore = isCore || f.pkg == c
		}
		if !isCore {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "os" {
				return true
			}
			switch sel.Sel.Name {
			case "UserHomeDir":
				t.Errorf("%s: internal/%s calls os.UserHomeDir; take the home dir as a parameter (spec §10)", f.fset.Position(call.Pos()), f.pkg)
			case "Getenv", "LookupEnv":
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Value == `"HOME"` {
					t.Errorf("%s: internal/%s reads $HOME; take the home dir as a parameter (spec §10)", f.fset.Position(call.Pos()), f.pkg)
				}
			}
			return true
		})
	}
}

// TestErrorfWraps flags fmt.Errorf calls that pass an error (an argument named err
// or ending in Err) without %w, which drops the chain errors.Is relies on.
func TestErrorfWraps(t *testing.T) {
	for _, f := range sources(t) {
		ast.Inspect(f.ast, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Errorf" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "fmt" {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || strings.Contains(lit.Value, "%w") {
				return true
			}
			for _, a := range call.Args[1:] {
				if id, ok := a.(*ast.Ident); ok && (id.Name == "err" || strings.HasSuffix(id.Name, "Err")) {
					t.Errorf("%s: fmt.Errorf passes %s without %%w", f.fset.Position(call.Pos()), id.Name)
				}
			}
			return true
		})
	}
}

var stub = regexp.MustCompile(`\b(TODO|FIXME|XXX)\b`)

func TestNoTodoStubs(t *testing.T) {
	for _, f := range sources(t) {
		for _, cg := range f.ast.Comments {
			if stub.MatchString(cg.Text()) {
				t.Errorf("%s: TODO/FIXME comment; no stubs for future tasks (CLAUDE.md)", f.fset.Position(cg.Pos()))
			}
		}
	}
}
