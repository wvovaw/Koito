package importer

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "koito-importer-test")
	if err != nil {
		panic(err)
	}
	err = cfg.Load(func(key string) string {
		if key == cfg.CONFIG_DIR_ENV {
			return dir
		}
		return ""
	}, "test")
	if err != nil {
		_ = os.RemoveAll(dir)
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type failingImportStore struct {
	*sqlite.Sqlite
	err error
}

func (s failingImportStore) SaveListen(context.Context, db.SaveListenOpts) error {
	return s.err
}

func newImporterTestStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(`INSERT INTO users (username, password) VALUES ('test', 0x123)`))
	return store
}

func TestImportListenBrainzFile(t *testing.T) {
	store := newImporterTestStore(t)
	input := strings.Join([]string{
		`not valid json`,
		`{"listened_at":1749780612,"track_metadata":{"track_name":"Desert","artist_name":"OurR","release_name":"Desert","additional_info":{"duration_ms":245000,"submission_client":"listenbrainz web","release_group_mbid":"05446eff-76e8-4d80-b92e-2d0c575e8a87"}}}`,
		`{"listened_at":1749780795,"track_metadata":{"track_name":"The Loneliest Time","artist_name":"Carly Rae Jepsen","release_name":"The Loneliest Time","additional_info":{"duration":274,"media_player":"mp","submission_client":"listenbrainz web"}}}`,
	}, "\n")

	opts := ImportOptions{
		Store:         store,
		Mbzc:          &mbz.MbzErrorCaller{},
		ImageProvider: &images.MockFinder{},
		ImageCache:    imagecache.New(t.TempDir()),
	}
	err := ImportListenBrainzFile(context.Background(), opts, strings.NewReader(input), "test.jsonl")
	require.NoError(t, err)

	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	assert.Equal(t, 2, count)

	clientCount, err := store.Count("SELECT COUNT(*) FROM listens WHERE client = $1", "listenbrainz web")
	require.NoError(t, err)
	assert.Equal(t, 1, clientCount)

	clientCount, err = store.Count("SELECT COUNT(*) FROM listens WHERE client = $1", "mp")
	require.NoError(t, err)
	assert.Equal(t, 1, clientCount)

	timeCount, err := store.Count("SELECT COUNT(*) FROM listens WHERE listened_at = $1", time.Unix(1749780612, 0).Unix())
	require.NoError(t, err)
	assert.Equal(t, 1, timeCount)

	durationCount, err := store.Count("SELECT COUNT(*) FROM tracks_with_title WHERE title = $1 AND duration = $2", "Desert", 245)
	require.NoError(t, err)
	assert.Equal(t, 1, durationCount)
}

func TestImportListenBrainzFileSkipsInvalidJSON(t *testing.T) {
	store := newImporterTestStore(t)
	opts := ImportOptions{
		Store:         store,
		Mbzc:          &mbz.MbzErrorCaller{},
		ImageProvider: &images.MockFinder{},
		ImageCache:    imagecache.New(t.TempDir()),
	}
	err := ImportListenBrainzFile(context.Background(), opts, strings.NewReader("{broken\n"), "test.jsonl")
	require.NoError(t, err)

	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestImportListenBrainzFileSubmitError(t *testing.T) {
	store := newImporterTestStore(t)
	failing := failingImportStore{Sqlite: store, err: errors.New("save failed")}
	input := `{"listened_at":1749780612,"track_metadata":{"track_name":"Desert","artist_name":"OurR"}}`

	opts := ImportOptions{
		Store:         failing,
		Mbzc:          &mbz.MbzErrorCaller{},
		ImageProvider: &images.MockFinder{},
		ImageCache:    imagecache.New(t.TempDir()),
	}
	err := ImportListenBrainzFile(context.Background(), opts, strings.NewReader(input), "test.jsonl")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ImportListenBrainzFile")
	assert.ErrorContains(t, err, "save failed")
}
