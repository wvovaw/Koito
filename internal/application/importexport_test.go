package application_test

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

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

type exportFakeRepository struct {
	*fakeCatalogRepository
	exportItems []*db.ExportItem
	exportCalls []db.GetExportPageOpts
	exportErr   error
}

func newExportFakeRepository() *exportFakeRepository {
	return &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository()}
}

func (r *exportFakeRepository) GetExportPage(_ context.Context, opts db.GetExportPageOpts) ([]*db.ExportItem, error) {
	r.exportCalls = append(r.exportCalls, opts)
	if r.exportErr != nil {
		return nil, r.exportErr
	}
	out := make([]*db.ExportItem, 0, opts.Limit)
	for _, item := range r.exportItems {
		if item.UserID != opts.UserID {
			continue
		}
		after := item.ListenedAt.After(opts.ListenedAt)
		sameTimeNextTrack := item.ListenedAt.Equal(opts.ListenedAt) && item.TrackID > opts.TrackID
		if !after && !sameTimeNextTrack {
			continue
		}
		out = append(out, item)
		if int32(len(out)) == opts.Limit {
			break
		}
	}
	return out, nil
}

type recordingListenSubmitter struct {
	opts        []application.SubmitListenOpts
	err         error
	panicOnCall bool
}

func (s *recordingListenSubmitter) SubmitListen(_ context.Context, opts application.SubmitListenOpts) error {
	if s.panicOnCall {
		panic("submit panic")
	}
	s.opts = append(s.opts, opts)
	return s.err
}

func newImportExportTestService(
	t *testing.T,
	cfg application.ImportExportConfig,
	submitter application.ListenSubmitter,
	repo ports.ImportExportRepository,
	clock ports.Clock,
) *application.ImportExportService {
	t.Helper()
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = t.TempDir()
	}
	require.NoError(t, os.MkdirAll(filepath.Join(cfg.ConfigDir, "import"), 0o755))
	if submitter == nil {
		submitter = &recordingListenSubmitter{}
	}
	if repo == nil {
		repo = newExportFakeRepository()
	}
	return application.NewImportExportService(application.ImportExportDeps{
		Repository: repo,
		Catalog:    submitter,
		Config:     cfg,
		Clock:      clock,
	})
}

func TestExportData_Empty(t *testing.T) {
	exportedAt := time.Date(2026, 12, 20, 10, 30, 0, 0, time.UTC)
	repo := newExportFakeRepository()
	user := &models.User{ID: 7, Username: "alice"}
	var out bytes.Buffer

	svc := application.NewImportExportService(application.ImportExportDeps{
		Repository: repo,
		Clock:      fakeClock{now: exportedAt},
	})
	require.NoError(t, svc.ExportData(context.Background(), user, &out))
	require.True(t, json.Valid(out.Bytes()))

	var got application.KoitoExport
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, "1", got.Version)
	assert.Equal(t, "alice", got.User)
	assert.Empty(t, got.Listens)
	assert.Equal(t, exportedAt, got.ExportedAt.UTC())

	require.NotEmpty(t, repo.exportCalls)
	assert.Equal(t, int32(7), repo.exportCalls[0].UserID)
	assert.Equal(t, int32(1000), repo.exportCalls[0].Limit)
	assert.Equal(t, int32(0), repo.exportCalls[0].TrackID)
	assert.Equal(t, int64(0), repo.exportCalls[0].ListenedAt.Unix())
}

func TestExportData_OnlyAuthenticatedUsersListens(t *testing.T) {
	repo := newExportFakeRepository()
	repo.exportItems = []*db.ExportItem{
		{UserID: 1, ListenedAt: time.Unix(1700000000, 0).UTC(), TrackID: 1},
		{UserID: 2, ListenedAt: time.Unix(1700000001, 0).UTC(), TrackID: 2},
		{UserID: 1, ListenedAt: time.Unix(1700000002, 0).UTC(), TrackID: 3},
	}
	user := &models.User{ID: 1, Username: "alice"}
	var out bytes.Buffer

	svc := application.NewImportExportService(application.ImportExportDeps{
		Repository: repo,
		Clock:      fakeClock{now: time.Unix(1700000003, 0).UTC()},
	})
	require.NoError(t, svc.ExportData(context.Background(), user, &out))

	var got application.KoitoExport
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	require.Len(t, got.Listens, 2)
	for _, item := range got.Listens {
		assert.NotEqual(t, time.Unix(1700000001, 0).UTC(), item.ListenedAt.UTC())
	}
	require.NotEmpty(t, repo.exportCalls)
	for _, call := range repo.exportCalls {
		assert.Equal(t, user.ID, call.UserID)
	}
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
		trackMBID := uuid.New()
		items = append(items, &db.ExportItem{
			UserID:         1,
			ListenedAt:     listenedAt,
			TrackID:        int32(i + 1),
			Client:         &client,
			TrackMbid:      &trackMBID,
			TrackDuration:  int32(100 + i%50),
			TrackAliases:   []models.Alias{{Alias: fmt.Sprintf("track-%04d", i), Source: "Canonical", Primary: true}},
			ReleaseAliases: []models.Alias{{Alias: "album", Source: "Canonical", Primary: true}},
			Artists: []models.ArtistWithFullAliases{{
				Name:    "artist",
				Aliases: []models.Alias{{Alias: "artist", Source: "Canonical", Primary: true}},
			}},
		})
	}
	repo := newExportFakeRepository()
	repo.exportItems = items
	user := &models.User{ID: 1, Username: "alice"}
	var out bytes.Buffer

	svc := application.NewImportExportService(application.ImportExportDeps{
		Repository: repo,
		Clock:      fakeClock{now: base},
	})
	require.NoError(t, svc.ExportData(context.Background(), user, &out))

	var got application.KoitoExport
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
	assert.Equal(t, items[0].TrackMbid, got.Listens[0].Track.MBID)
	assert.Equal(t, 100, got.Listens[0].Track.Duration)
	assert.Equal(t, "track-0000", got.Listens[0].Track.Aliases[0].Alias)
	assert.Equal(t, "album", got.Listens[0].Album.Aliases[0].Alias)
	assert.Equal(t, "artist", got.Listens[0].Artists[0].Aliases[0].Alias)

	require.Len(t, repo.exportCalls, 4)
	assert.Equal(t, int64(0), repo.exportCalls[0].ListenedAt.Unix())
	assert.Equal(t, int32(0), repo.exportCalls[0].TrackID)
	assert.Equal(t, int32(1000), repo.exportCalls[0].Limit)
	assert.Equal(t, base.Add(333*time.Second).Unix(), repo.exportCalls[1].ListenedAt.Unix())
	assert.Equal(t, int32(1000), repo.exportCalls[1].TrackID)
	assert.Equal(t, base.Add(666*time.Second).Unix(), repo.exportCalls[2].ListenedAt.Unix())
	assert.Equal(t, int32(2000), repo.exportCalls[2].TrackID)
	assert.Equal(t, base.Add(668*time.Second).Unix(), repo.exportCalls[3].ListenedAt.Unix())
	assert.Equal(t, int32(2005), repo.exportCalls[3].TrackID)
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
	second := &db.ExportItem{UserID: 1, ListenedAt: time.Unix(1700000001, 0).UTC(), TrackID: 2}
	storeErr := errors.New("store failed")
	tests := []struct {
		name    string
		repo    *exportFakeRepository
		out     io.Writer
		wantErr error
	}{
		{
			name:    "store error",
			repo:    &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository(), exportErr: storeErr},
			out:     &bytes.Buffer{},
			wantErr: storeErr,
		},
		{
			name:    "opening write error",
			repo:    &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository(), exportItems: []*db.ExportItem{item}},
			out:     failingWriter{},
			wantErr: errWriteFailed,
		},
		{
			name: "item comma write error",
			repo: &exportFakeRepository{
				fakeCatalogRepository: newFakeCatalogRepository(),
				exportItems:           []*db.ExportItem{item, second},
			},
			out: failingWriter{fail: func(p []byte) bool {
				return string(p) == ",\n"
			}},
			wantErr: errWriteFailed,
		},
		{
			name: "item indent write error",
			repo: &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository(), exportItems: []*db.ExportItem{item}},
			out: failingWriter{fail: func(p []byte) bool {
				return string(p) == "    "
			}},
			wantErr: errWriteFailed,
		},
		{
			name: "item body write error",
			repo: &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository(), exportItems: []*db.ExportItem{item}},
			out: failingWriter{fail: func(p []byte) bool {
				return bytes.HasPrefix(p, []byte("{")) && bytes.Contains(p, []byte("listened_at"))
			}},
			wantErr: errWriteFailed,
		},
		{
			name: "closing write error",
			repo: &exportFakeRepository{fakeCatalogRepository: newFakeCatalogRepository(), exportItems: []*db.ExportItem{item}},
			out: failingWriter{fail: func(p []byte) bool {
				return string(p) == "\n  ]\n}\n"
			}},
			wantErr: errWriteFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := application.NewImportExportService(application.ImportExportDeps{
				Repository: tt.repo,
				Clock:      fakeClock{now: time.Unix(1700000000, 0).UTC()},
			})
			err := svc.ExportData(context.Background(), user, tt.out)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	configDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "import"), 0o755))

	// GetExportPage runs sub-queries while rows are open, so it deadlocks on
	// NewInMemory's single connection; use a file-backed store in a temp dir.
	source, err := sqlite.New(configDir)
	require.NoError(t, err)
	t.Cleanup(func() { source.Close(ctx) })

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

	exportSvc := newImportExportTestService(
		t,
		application.ImportExportConfig{ConfigDir: configDir},
		nil,
		source,
		fakeClock{now: time.Unix(1700000200, 0).UTC()},
	)
	var exported bytes.Buffer
	require.NoError(t, exportSvc.ExportData(ctx, user, &exported))
	var parsed application.KoitoExport
	require.NoError(t, json.Unmarshal(exported.Bytes(), &parsed))
	require.Len(t, parsed.Listens, 2)

	filename := "roundtrip-" + uuid.NewString() + ".json"
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "import", filename), exported.Bytes(), 0o644))

	target, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { target.Close(ctx) })
	// ImportKoitoFile stores imported listens under the single-user owner ID.
	targetUser, err := target.SaveUser(ctx, db.SaveUserOpts{Username: "alice", Password: "password123"})
	require.NoError(t, err)
	require.EqualValues(t, models.SingleUserID, targetUser.ID)

	importSvc := newImportExportTestService(
		t,
		application.ImportExportConfig{ConfigDir: configDir},
		nil,
		target,
		nil,
	)
	require.NoError(t, importSvc.ImportKoitoFile(ctx, filename))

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

	count, err := target.Count(`SELECT COUNT(*) FROM listens WHERE user_id = ?`, models.SingleUserID)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	for _, want := range parsed.Listens {
		var client string
		err := target.QueryRow(
			`SELECT client FROM listens WHERE user_id = ? AND track_id = ? AND listened_at = ?`,
			models.SingleUserID, gotTrack.ID, want.ListenedAt.Unix(),
		).Scan(&client)
		require.NoError(t, err)
		assert.Equal(t, want.Client, client)
	}

	_, err = os.Stat(filepath.Join(configDir, "import", filename))
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(configDir, "import_complete", filename))
	assert.NoError(t, err)
}
