package application_test

import (
	"go/ast"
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

func TestImagesPackageHasNoGlobalImageState(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Join(filepath.Dir(thisFile), "..", "images")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				switch fn.Name.Name {
				case "GetArtistImage", "GetAlbumImage", "Initialize", "Shutdown":
					t.Errorf("internal/images/%s declares package-level func %s", name, fn.Name.Name)
				}
			}
			if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, id := range vs.Names {
						if id.Name == "imgsrc" || id.Name == "once" {
							t.Errorf("internal/images/%s declares package-level var %s", name, id.Name)
						}
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "sync" && sel.Sel.Name == "Once" {
				t.Errorf("internal/images/%s uses sync.Once", name)
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no production Go files found in internal/images")
	}
}

func TestMemkvHasNoPackageStoreOrInit(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Join(filepath.Dir(thisFile), "..", "memkv")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "init" {
				t.Errorf("internal/memkv/%s declares package-level init()", name)
			}
			if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, id := range vs.Names {
						if id.Name == "Store" {
							t.Errorf("internal/memkv/%s declares package-level var Store", name)
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no production Go files found in internal/memkv")
	}
}

func TestProductionCodeHasNoGlobalMemkvStoreOrBackfillFlag(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "vendor": true, "apps": true,
		"docs": true, "bin": true, "build": true, "testdata": true,
	}
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		checked++
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := node.X.(*ast.Ident); ok && x.Name == "memkv" && node.Sel.Name == "Store" {
					t.Errorf("%s references memkv.Store", rel)
				}
				if node.Sel.Name == "ArtistResolutionBackfillRunning" {
					t.Errorf("%s references ArtistResolutionBackfillRunning", rel)
				}
			case *ast.Ident:
				if node.Name == "artistResolutionBackfillActive" {
					t.Errorf("%s references artistResolutionBackfillActive", rel)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	if checked == 0 {
		t.Fatal("no production Go files found")
	}
}

func TestLegacyCatalogPackageRemoved(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	dir := filepath.Join(root, "internal", "catalog")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
			t.Errorf("legacy internal/catalog production file %s still exists", entry.Name())
		}
	}
}

func TestLegacyImporterAndExportPackagesRemoved(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	for _, pkg := range []string{"importer", "export"} {
		dir := filepath.Join(root, "internal", pkg)
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatalf("read dir %s: %v", dir, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
				t.Errorf("legacy internal/%s file %s still exists", pkg, entry.Name())
			}
		}
	}
}

func TestLbzPackageIsDTOOnlyAndDoesNotImportApplication(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	dir := filepath.Join(root, "internal", "lbz")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	const forbidden = "github.com/gabehf/koito/internal/application"
	fset := token.NewFileSet()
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
				t.Errorf("internal/lbz/%s imports %s", name, forbidden)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no production Go files found in internal/lbz")
	}
}
