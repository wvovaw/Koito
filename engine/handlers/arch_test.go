package handlers_test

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

func TestMigratedCatalogHandlersDoNotImportAdaptersOrRepositories(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(thisFile)

	migrated := []string{
		"get_unresolved_artists.go",
		"post_listens.go",
		"lbz_submit_listen.go",
		"merge.go",
		"delete.go",
		"delete_artist.go",
		"delete_album.go",
		"delete_track.go",
		"redirects.go",
		"post_artist.go",
		"post_album.go",
		"post_track.go",
		"patch_artist.go",
		"patch_album.go",
		"patch_track.go",
		"stats.go",
		"get_top_artists.go",
		"get_top_albums.go",
		"get_top_tracks.go",
		"get_summary.go",
		"get_listen_activity.go",
		"get_listens.go",
		"get_first_activity.go",
		"artist_countries.go",
		"get_artist.go",
		"get_artist_resolution_candidates.go",
		"get_album.go",
		"get_track.go",
		"get_interest.go",
		"now_playing.go",
		"search.go",
		"auth.go",
		"apikeys.go",
		"replace_image.go",
		"image_handler.go",
		"export.go",
		"handlers.go",
		"errors.go",
		"lbz_validate.go",
	}

	forbidden := []string{
		"github.com/gabehf/koito/imagecache",
		"github.com/gabehf/koito/internal/catalog",
		"github.com/gabehf/koito/internal/db",
		"github.com/gabehf/koito/internal/export",
		"github.com/gabehf/koito/internal/images",
		"github.com/gabehf/koito/internal/importer",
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
	for _, name := range migrated {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("migrated handler file %s missing: %v", name, err)
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range f.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if isForbidden(importPath) {
				t.Errorf("%s imports forbidden package %s", name, importPath)
			}
		}
	}
}
