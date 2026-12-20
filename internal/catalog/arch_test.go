package catalog_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestProductionPackagesDoNotImportCfg(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	packages := []string{
		"internal/db/sqlite",
		"internal/mbz",
		"internal/images",
		"internal/catalog",
		"imagecache",
		"internal/logger",
	}

	const forbidden = "github.com/gabehf/koito/internal/cfg"
	fset := token.NewFileSet()
	for _, pkg := range packages {
		t.Run(pkg, func(t *testing.T) {
			dir := filepath.Join(root, filepath.FromSlash(pkg))
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("read dir %s: %v", dir, err)
			}
			checked := 0
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
					continue
				}
				checked++
				f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ImportsOnly)
				if err != nil {
					t.Fatalf("parse %s: %v", name, err)
				}
				for _, imp := range f.Imports {
					path, err := strconv.Unquote(imp.Path.Value)
					if err != nil {
						t.Fatalf("unquote import in %s: %v", name, err)
					}
					if path == forbidden {
						t.Errorf("%s/%s imports %s", pkg, name, forbidden)
					}
				}
			}
			if checked == 0 {
				t.Fatalf("no production Go files found in %s", pkg)
			}
		})
	}
}
