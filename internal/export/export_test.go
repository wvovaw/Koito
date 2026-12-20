package export_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/export"
	"github.com/gabehf/koito/internal/importer"
	"github.com/gabehf/koito/internal/models"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "koito-export-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp config dir: %v\n", err)
		os.Exit(1)
	}
	getenv := func(key string) string {
		if key == cfg.CONFIG_DIR_ENV {
			return dir
		}
		return ""
	}
	if err := cfg.Load(getenv, "test"); err != nil {
		fmt.Fprintf(os.Stderr, "cfg.Load: %v\n", err)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	for _, sub := range []string{"import", "import_complete"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "create %s dir: %v\n", sub, err)
			_ = os.RemoveAll(dir)
			os.Exit(1)
		}
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type fakeExportStore struct {
	items []*db.ExportItem
	calls []db.GetExportPageOpts
	err   error
}

func (s *fakeExportStore) GetExportPage(_ context.Context, opts db.GetExportPageOpts) ([]*db.ExportItem, error) {
	s.calls = append(s.calls, opts)
	if s.err != nil {
		return nil, s.err
	}
	result := make([]*db.ExportItem, 0, opts.Limit)
	for _, item := range s.items {
		if item.UserID != opts.UserID {
			continue
		}
		after := item.ListenedAt.After(opts.ListenedAt)
		sameTimeNextTrack := item.ListenedAt.Equal(opts.ListenedAt) && item.TrackID > opts.TrackID
		if !after && !sameTimeNextTrack {
			continue
		}
		result = append(result, item)
		if int32(len(result)) == opts.Limit {
			break
		}
	}
	return result, nil
}

func TestExportData_Empty(t *testing.T) {
	store := &fakeExportStore{}
	user := &models.User{ID: 7, Username: "alice"}
	var out bytes.Buffer

	require.NoError(t, export.ExportData(context.Background(), user, store, &out))
	require.True(t, json.Valid(out.Bytes()))

	var got export.KoitoExport
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, "1", got.Version)
	assert.Equal(t, "alice", got.User)
	assert.Empty(t, got.Listens)
	assert.False(t, got.ExportedAt.IsZero())

	require.NotEmpty(t, store.calls)
	assert.Equal(t, int32(7), store.calls[0].UserID)
	assert.Equal(t, int32(1000), store.calls[0].Limit)
	assert.Equal(t, int32(0), store.calls[0].TrackID)
	assert.Equal(t, int64(0), store.calls[0].ListenedAt.Unix())
}

func TestExportData_MultiPage(t *testing.T) {
	const total = 2005
	base := time.Unix(1700000000, 0).UTC()
	items := make([]*db.ExportItem, 0, total)
	expectedClients := make([]string, total)
	expectedTimes := make([]string, total)
	for i := range total {
		listenedAt := base.Add(time.Duration(i/3) * time.Second)
		client := fmt.Sprintf("client-%04d", i)
		expectedClients[i] = client
		expectedTimes[i] = listenedAt.Format(time.RFC3339)
		items = append(items, &db.ExportItem{
			UserID:        1,
			ListenedAt:    listenedAt,
			TrackID:       int32(i + 1),
			Client:        &client,
			TrackDuration: int32(100 + i%50),
			TrackAliases:  []models.Alias{{Alias: fmt.Sprintf("track-%04d", i), Source: "Canonical", Primary: true}},
		})
	}
	store := &fakeExportStore{items: items}
	user := &models.User{ID: 1, Username: "alice"}
	var out bytes.Buffer

	require.NoError(t, export.ExportData(context.Background(), user, store, &out))

	var got export.KoitoExport
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, "1", got.Version)
	assert.Equal(t, "alice", got.User)
	require.Len(t, got.Listens, total)

	gotClients := make([]string, total)
	gotTimes := make([]string, total)
	for i := range got.Listens {
		gotClients[i] = got.Listens[i].Client
		gotTimes[i] = got.Listens[i].ListenedAt.UTC().Format(time.RFC3339)
	}
	assert.Equal(t, expectedClients, gotClients)
	assert.Equal(t, expectedTimes, gotTimes)

	require.Len(t, store.calls, 4)
	assert.Equal(t, int64(0), store.calls[0].ListenedAt.Unix())
	assert.Equal(t, int32(0), store.calls[0].TrackID)
	assert.Equal(t, int32(1000), store.calls[0].Limit)
	assert.Equal(t, base.Add(333*time.Second).Unix(), store.calls[1].ListenedAt.Unix())
	assert.Equal(t, int32(1000), store.calls[1].TrackID)
	assert.Equal(t, base.Add(666*time.Second).Unix(), store.calls[2].ListenedAt.Unix())
	assert.Equal(t, int32(2000), store.calls[2].TrackID)
	assert.Equal(t, base.Add(668*time.Second).Unix(), store.calls[3].ListenedAt.Unix())
	assert.Equal(t, int32(2005), store.calls[3].TrackID)
}

var errWriteFailed = errors.New("write failed")

type failingWriter struct {
	fail func([]byte) bool
}

func (w failingWriter) Write(p []byte) (int, error) {
	if w.fail == nil || w.fail(p) {
		return 0, errWriteFailed
	}
	return len(p), nil
}

func TestExportData_Errors(t *testing.T) {
	user := &models.User{ID: 1, Username: "alice"}
	item := &db.ExportItem{UserID: 1, ListenedAt: time.Unix(1700000000, 0).UTC(), TrackID: 1}
	storeErr := errors.New("store failed")
	tests := []struct {
		name    string
		store   db.ExportStore
		out     io.Writer
		wantErr error
	}{
		{
			name:    "store error",
			store:   &fakeExportStore{err: storeErr},
			out:     &bytes.Buffer{},
			wantErr: storeErr,
		},
		{
			name:    "opening write error",
			store:   &fakeExportStore{items: []*db.ExportItem{item}},
			out:     failingWriter{},
			wantErr: errWriteFailed,
		},
		{
			name:  "item indent write error",
			store: &fakeExportStore{items: []*db.ExportItem{item}},
			out: failingWriter{fail: func(p []byte) bool {
				return string(p) == "    "
			}},
			wantErr: errWriteFailed,
		},
		{
			name:  "closing write error",
			store: &fakeExportStore{items: []*db.ExportItem{item}},
			out: failingWriter{fail: func(p []byte) bool {
				return string(p) == "\n  ]\n}\n"
			}},
			wantErr: errWriteFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := export.ExportData(context.Background(), user, tt.store, tt.out)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func openExportSourceStore(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	removeExportSourceDB()
	store, err := sqlite.New(cfg.ConfigDir())
	require.NoError(t, err)
	t.Cleanup(func() {
		store.Close(context.Background())
		removeExportSourceDB()
	})
	return store
}

func removeExportSourceDB() {
	dir := cfg.ConfigDir()
	for _, name := range []string{"koito.db", "koito.db-wal", "koito.db-shm"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	// GetExportPage runs sub-queries while rows are open, so it deadlocks on
	// NewInMemory's single connection; use the file-backed store in the same
	// temp config dir instead.
	source := openExportSourceStore(t)

	user, err := source.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "password123"})
	require.NoError(t, err)
	require.EqualValues(t, 1, user.ID)

	artistMBID := uuid.New()
	albumMBID := uuid.New()
	trackMBID := uuid.New()

	artist, err := source.SaveArtist(ctx, db.SaveArtistOpts{
		Name:          "Artist One",
		MusicBrainzID: artistMBID,
		Aliases:       []string{"Artist Alias"},
	})
	require.NoError(t, err)
	album, err := source.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:         "Album One",
		MusicBrainzID: albumMBID,
		ArtistIDs:     []int32{artist.ID},
		Aliases:       []string{"Album Alias"},
	})
	require.NoError(t, err)
	track, err := source.SaveTrack(ctx, db.SaveTrackOpts{
		Title:          "Track One",
		AlbumID:        album.ID,
		ArtistIDs:      []int32{artist.ID},
		RecordingMbzID: trackMBID,
		Duration:       180,
		Aliases:        []string{"Track Alias"},
	})
	require.NoError(t, err)
	require.NoError(t, source.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID,
		Time:    time.Unix(1700000000, 0).UTC(),
		UserID:  user.ID,
		Client:  "web",
	}))
	require.NoError(t, source.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID,
		Time:    time.Unix(1700000100, 0).UTC(),
		UserID:  user.ID,
		Client:  "mobile",
	}))

	var exported bytes.Buffer
	require.NoError(t, export.ExportData(ctx, user, source, &exported))
	var parsed export.KoitoExport
	require.NoError(t, json.Unmarshal(exported.Bytes(), &parsed))
	require.Len(t, parsed.Listens, 2)

	filename := "roundtrip-" + uuid.NewString() + ".json"
	require.NoError(t, os.WriteFile(filepath.Join(cfg.ConfigDir(), "import", filename), exported.Bytes(), 0o644))

	target, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { target.Close(ctx) })
	// ImportKoitoFile stores imported listens under user ID 1.
	targetUser, err := target.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "password123"})
	require.NoError(t, err)
	require.EqualValues(t, 1, targetUser.ID)

	require.NoError(t, importer.ImportKoitoFile(ctx, target, filename))

	gotArtist, err := target.GetArtist(ctx, db.GetArtistOpts{MusicBrainzID: artistMBID})
	require.NoError(t, err)
	assert.Equal(t, "Artist One", gotArtist.Name)
	assert.Contains(t, gotArtist.Aliases, "Artist Alias")

	gotAlbum, err := target.GetAlbum(ctx, db.GetAlbumOpts{MusicBrainzID: albumMBID})
	require.NoError(t, err)
	assert.Equal(t, "Album One", gotAlbum.Title)

	gotTrack, err := target.GetTrack(ctx, db.GetTrackOpts{MusicBrainzID: trackMBID})
	require.NoError(t, err)
	assert.Equal(t, "Track One", gotTrack.Title)
	assert.Equal(t, int32(180), gotTrack.Duration)
	assert.Equal(t, gotAlbum.ID, gotTrack.AlbumID)

	gotTrackAliases, err := target.GetAllTrackAliases(ctx, gotTrack.ID)
	require.NoError(t, err)
	importedAlias, canonicalAlias := false, false
	for _, a := range gotTrackAliases {
		switch a.Alias {
		case "Track Alias":
			importedAlias = true
			assert.Equal(t, "Import", a.Source)
			assert.False(t, a.Primary)
		case "Track One":
			canonicalAlias = true
			assert.Equal(t, "Canonical", a.Source)
			assert.True(t, a.Primary)
		}
	}
	assert.True(t, importedAlias, "imported track alias must be stored")
	assert.True(t, canonicalAlias, "canonical track alias must be stored")

	listens, err := target.GetListensPaginated(ctx, db.GetItemsOpts{
		Limit:     10,
		Page:      1,
		Timeframe: db.Timeframe{Period: db.PeriodAllTime},
	})
	require.NoError(t, err)
	require.Len(t, listens.Items, 2)
	assert.True(t, listens.Items[0].Time.Equal(time.Unix(1700000100, 0)))
	assert.True(t, listens.Items[1].Time.Equal(time.Unix(1700000000, 0)))
	assert.Equal(t, "Track One", listens.Items[0].Track.Title)

	count, err := target.Count(`SELECT COUNT(*) FROM listens WHERE user_id = 1`)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	for _, want := range parsed.Listens {
		var client string
		err := target.QueryRow(
			`SELECT client FROM listens WHERE user_id = 1 AND track_id = ? AND listened_at = ?`,
			gotTrack.ID, want.ListenedAt.Unix(),
		).Scan(&client)
		require.NoError(t, err)
		assert.Equal(t, want.Client, client)
	}

	_, err = os.Stat(filepath.Join(cfg.ConfigDir(), "import", filename))
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(cfg.ConfigDir(), "import_complete", filename))
	assert.NoError(t, err)
}
