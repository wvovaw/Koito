package sqlite

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSQLiteDoesNotImportCatalog(t *testing.T) {
	files := productionFiles(t)

	const forbidden = "github.com/gabehf/koito/internal/catalog"
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if path == forbidden {
				t.Errorf("%s imports %s", name, forbidden)
			}
		}
	}
}

func TestSQLiteDoesNotUseGooseGlobals(t *testing.T) {
	files := productionFiles(t)

	forbidden := map[string]bool{
		"SetBaseFS":           true,
		"SetDialect":          true,
		"SetGlobalMigrations": true,
		"SetLogger":           true,
		"SetSequential":       true,
		"SetTableName":        true,
		"SetVerbose":          true,
		"Up":                  true,
		"UpContext":           true,
		"UpTo":                true,
		"UpToContext":         true,
		"UpByOne":             true,
		"UpByOneContext":      true,
		"Down":                true,
		"DownContext":         true,
		"Reset":               true,
		"ResetContext":        true,
	}
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := sel.X.(*ast.Ident)
			if !ok || ident.Name != "goose" {
				return true
			}
			if forbidden[sel.Sel.Name] {
				t.Errorf("%s calls package-level goose.%s", name, sel.Sel.Name)
			}
			return true
		})
	}
}

func productionFiles(t *testing.T) []string {
	t.Helper()
	all, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, name := range all {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		files = append(files, name)
	}
	if len(files) == 0 {
		t.Fatal("no Go files found in package sqlite")
	}
	return files
}
