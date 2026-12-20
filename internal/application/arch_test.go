package application_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestApplicationDoesNotImportAdaptersOrTransport(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(thisFile), "..", "..")
	dir := filepath.Join(root, "internal", "application")

	forbidden := []string{
		"github.com/gabehf/koito/engine",
		"github.com/gabehf/koito/imagecache",
		"github.com/gabehf/koito/queue",
		"github.com/gabehf/koito/internal/catalog",
		"github.com/gabehf/koito/internal/cfg",
		"github.com/gabehf/koito/internal/db/sqlite",
		"github.com/gabehf/koito/internal/export",
		"github.com/gabehf/koito/internal/images",
		"github.com/gabehf/koito/internal/importer",
		"github.com/gabehf/koito/internal/logger",
		"github.com/gabehf/koito/internal/mbz",
		"github.com/gabehf/koito/internal/memkv",
		"github.com/gabehf/koito/internal/summary",
	}
	isForbidden := func(path string) bool {
		for _, prefix := range forbidden {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				return true
			}
		}
		return false
	}

	fset := token.NewFileSet()
	checked := 0
	sawPorts := false
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		checked++
		if filepath.Base(filepath.Dir(path)) == "ports" {
			sawPorts = true
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		for _, imp := range f.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", rel, err)
			}
			if isForbidden(importPath) {
				t.Errorf("%s imports forbidden package %s", rel, importPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk application package: %v", err)
	}
	if checked == 0 {
		t.Fatal("no production Go files found in internal/application")
	}
	if _, err := os.Stat(filepath.Join(dir, "ports")); err != nil {
		t.Fatalf("ports directory missing: %v", err)
	}
	if !sawPorts {
		t.Fatal("no production Go files found in internal/application/ports")
	}
}
