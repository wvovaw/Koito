package application_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/models"
)

func writeImportFile(t *testing.T, configDir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "import", name), []byte(content), 0o644))
}

func writeImportZip(t *testing.T, configDir, name string, files map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for fname, content := range files {
		w, err := zw.Create(fname)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	writeImportFile(t, configDir, name, buf.String())
}

func TestImportLastFMFile(t *testing.T) {
	configDir := t.TempDir()
	artistMBID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	albumMBID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	trackMBID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	separators := []*regexp.Regexp{regexp.MustCompile(`\s*//\s*`)}
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{
		ConfigDir:        configDir,
		ImportAfter:      time.Unix(1000, 0),
		ImportBefore:     time.Unix(3000, 0),
		ArtistSeparators: separators,
	}, submitter, nil, nil)

	content := `[{"track":[` +
		`{"artist":{"#text":"Artist A","mbid":"` + artistMBID.String() + `"},` +
		`"mbid":"` + trackMBID.String() + `","album":{"#text":"Album A","mbid":"` + albumMBID.String() + `"},` +
		`"name":"Track A","date":{"uts":"2000","#text":""}},` +
		`{"artist":{"#text":"Artist B"},"album":{"#text":""},"name":"Track B","date":{"uts":"2001","#text":""}},` +
		`{"artist":{"#text":""},"name":"Missing Artist","date":{"uts":"2000","#text":""}},` +
		`{"artist":{"#text":"Old Artist"},"name":"Old Track","date":{"uts":"500","#text":""}},` +
		`{"artist":{"#text":"Future Artist"},"name":"Future Track","date":{"uts":"","#text":"21 Dec 2026, 10:00"}}` +
		`]}]`
	writeImportFile(t, configDir, "recenttracks-test.json", content)

	require.NoError(t, svc.ImportLastFMFile(context.Background(), "recenttracks-test.json"))
	require.Len(t, submitter.opts, 2)

	first := submitter.opts[0]
	assert.Equal(t, "Artist A", first.Artist)
	assert.Equal(t, []uuid.UUID{artistMBID}, first.ArtistMbzIDs)
	assert.Equal(t, "Track A", first.TrackTitle)
	assert.Equal(t, trackMBID, first.RecordingMbzID)
	assert.Equal(t, "Album A", first.ReleaseTitle)
	assert.Equal(t, albumMBID, first.ReleaseMbzID)
	assert.Equal(t, []application.ArtistMbidMap{{Artist: "Artist A", Mbid: artistMBID}}, first.ArtistMbidMappings)
	assert.Equal(t, "lastfm", first.Client)
	assert.True(t, first.Time.Equal(time.Unix(2000, 0)))
	assert.EqualValues(t, models.SingleUserID, first.UserID)
	assert.True(t, first.SkipCacheImage)
	assert.Equal(t, separators, first.ArtistSeparators)

	second := submitter.opts[1]
	assert.Equal(t, "Artist B", second.Artist)
	assert.Equal(t, []uuid.UUID{uuid.Nil}, second.ArtistMbzIDs)
	assert.Equal(t, "Track B", second.ReleaseTitle)
	assert.Nil(t, second.ArtistMbidMappings)
	assert.True(t, second.Time.Equal(time.Unix(2001, 0)))

	_, err := os.Stat(filepath.Join(configDir, "import", "recenttracks-test.json"))
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(configDir, "import_complete", "recenttracks-test.json"))
	assert.NoError(t, err)
}

func TestImportLastFMFileErrors(t *testing.T) {
	t.Run("invalid json", func(t *testing.T) {
		configDir := t.TempDir()
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, nil, nil)
		writeImportFile(t, configDir, "recenttracks-bad.json", "{broken")
		err := svc.ImportLastFMFile(context.Background(), "recenttracks-bad.json")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ImportLastFMFile")
		_, statErr := os.Stat(filepath.Join(configDir, "import", "recenttracks-bad.json"))
		assert.NoError(t, statErr)
	})

	t.Run("submit error", func(t *testing.T) {
		configDir := t.TempDir()
		submitter := &recordingListenSubmitter{err: errors.New("submit failed")}
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, nil, nil)
		writeImportFile(t, configDir, "recenttracks-submit.json", `[{"track":[{"artist":{"#text":"A"},"name":"T","date":{"uts":"2000"}}]}]`)
		err := svc.ImportLastFMFile(context.Background(), "recenttracks-submit.json")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ImportLastFMFile")
		assert.ErrorContains(t, err, "submit failed")
	})
}

func TestImportSpotifyFile(t *testing.T) {
	configDir := t.TempDir()
	separators := []*regexp.Regexp{regexp.MustCompile(`\s+·\s+`)}
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{
		ConfigDir:               configDir,
		ImportAfter:             time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ImportBefore:            time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
		FetchImagesDuringImport: true,
		ArtistSeparators:        separators,
	}, submitter, nil, nil)

	content := `[` +
		`{"ts":"2026-12-20T10:00:00Z","master_metadata_track_name":"Spotify Track","master_metadata_album_artist_name":"Artist S","master_metadata_album_album_name":"Album S","reason_end":"trackdone","ms_played":181999},` +
		`{"ts":"2026-12-20T10:05:00Z","master_metadata_track_name":"Skipped Track","master_metadata_album_artist_name":"Artist S","reason_end":"skip","ms_played":1000},` +
		`{"ts":"2025-12-20T10:00:00Z","master_metadata_track_name":"Old Track","master_metadata_album_artist_name":"Artist S","reason_end":"trackdone","ms_played":1000},` +
		`{"ts":"2026-12-20T10:10:00Z","master_metadata_track_name":"","master_metadata_album_artist_name":"Artist S","reason_end":"trackdone","ms_played":1000}` +
		`]`
	writeImportFile(t, configDir, "Streaming_History_Audio_test.json", content)

	require.NoError(t, svc.ImportSpotifyFile(context.Background(), "Streaming_History_Audio_test.json"))
	require.Len(t, submitter.opts, 1)
	opts := submitter.opts[0]
	assert.Equal(t, "Artist S", opts.Artist)
	assert.Equal(t, "Spotify Track", opts.TrackTitle)
	assert.Equal(t, "Album S", opts.ReleaseTitle)
	assert.EqualValues(t, 181, opts.Duration)
	assert.True(t, opts.Time.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)))
	assert.Equal(t, "spotify", opts.Client)
	assert.EqualValues(t, models.SingleUserID, opts.UserID)
	assert.False(t, opts.SkipCacheImage)
	assert.Equal(t, separators, opts.ArtistSeparators)

	_, err := os.Stat(filepath.Join(configDir, "import_complete", "Streaming_History_Audio_test.json"))
	assert.NoError(t, err)
}

func TestImportMalojaFile(t *testing.T) {
	configDir := t.TempDir()
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{
		ConfigDir:    configDir,
		ImportAfter:  time.Unix(1000, 0),
		ImportBefore: time.Unix(3000, 0),
	}, submitter, nil, nil)

	content := `{"scrobbles":[` +
		`{"time":2000,"track":{"artists":["Feature","Main \u2022 Feature"],"title":"Maloja Track","album":{"albumtitle":"Maloja Album"}}},` +
		`{"time":500,"track":{"artists":["Old"],"title":"Old Track","album":{"albumtitle":"Old Album"}}},` +
		`{"time":2000,"track":{"artists":[],"title":"No Artist","album":{"albumtitle":"Album"}}},` +
		`{"time":2000,"track":{"artists":["A"],"title":"","album":{"albumtitle":"Album"}}}` +
		`]}`
	writeImportFile(t, configDir, "maloja_export.json", content)

	require.NoError(t, svc.ImportMalojaFile(context.Background(), "maloja_export.json"))
	require.Len(t, submitter.opts, 1)
	opts := submitter.opts[0]
	assert.Equal(t, "Main \u2022 Feature", opts.Artist)
	assert.Equal(t, []string{"Main", "Feature"}, opts.ArtistNames)
	assert.Equal(t, "Maloja Track", opts.TrackTitle)
	assert.Equal(t, "Maloja Album", opts.ReleaseTitle)
	assert.EqualValues(t, time.Unix(2000, 0).Unix(), opts.Time.Unix())
	assert.Equal(t, "maloja", opts.Client)
	assert.EqualValues(t, models.SingleUserID, opts.UserID)
	assert.True(t, opts.SkipCacheImage)

	_, err := os.Stat(filepath.Join(configDir, "import_complete", "maloja_export.json"))
	assert.NoError(t, err)
}

const validListenBrainzLine = `{"listened_at":1749780612,"track_metadata":{"track_name":"Desert","artist_name":"OurR","release_name":"Desert","additional_info":{"duration_ms":245000,"submission_client":"listenbrainz web","release_group_mbid":"05446eff-76e8-4d80-b92e-2d0c575e8a87"}}}`

func TestImportListenBrainzFile(t *testing.T) {
	releaseGroupID := uuid.MustParse("05446eff-76e8-4d80-b92e-2d0c575e8a87")
	separators := []*regexp.Regexp{regexp.MustCompile(`\s*//\s*`)}
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{
		ConfigDir:               t.TempDir(),
		ImportAfter:             time.Unix(1749780000, 0),
		ImportBefore:            time.Unix(1749781000, 0),
		FetchImagesDuringImport: true,
		ArtistSeparators:        separators,
	}, submitter, nil, nil)

	input := strings.Join([]string{
		`not valid json`,
		validListenBrainzLine,
		`{"listened_at":1749780795,"track_metadata":{"track_name":"The Loneliest Time","artist_name":"Carly Rae Jepsen","release_name":"The Loneliest Time","additional_info":{"duration":274,"media_player":"mp","submission_client":"listenbrainz web"}}}`,
		`{"listened_at":1700000000,"track_metadata":{"track_name":"Outside","artist_name":"Old","release_name":"Old"}}`,
	}, "\n")

	require.NoError(t, svc.ImportListenBrainzFile(context.Background(), strings.NewReader(input), "test.jsonl"))
	require.Len(t, submitter.opts, 2)

	first := submitter.opts[0]
	assert.Equal(t, "OurR", first.Artist)
	assert.Equal(t, "Desert", first.TrackTitle)
	assert.Equal(t, "Desert", first.ReleaseTitle)
	assert.EqualValues(t, 245, first.Duration)
	assert.Equal(t, releaseGroupID, first.ReleaseGroupMbzID)
	assert.Equal(t, "listenbrainz web", first.Client)
	assert.True(t, first.Time.Equal(time.Unix(1749780612, 0)))
	assert.EqualValues(t, models.SingleUserID, first.UserID)
	assert.False(t, first.SkipCacheImage)
	assert.Equal(t, separators, first.ArtistSeparators)

	second := submitter.opts[1]
	assert.Equal(t, "Carly Rae Jepsen", second.Artist)
	assert.Equal(t, "The Loneliest Time", second.TrackTitle)
	assert.EqualValues(t, 274, second.Duration)
	assert.Equal(t, "mp", second.Client)
	assert.True(t, second.Time.Equal(time.Unix(1749780795, 0)))
}

func TestImportListenBrainzFileSkipsInvalidJSON(t *testing.T) {
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, submitter, nil, nil)

	require.NoError(t, svc.ImportListenBrainzFile(context.Background(), strings.NewReader("{broken\n"), "test.jsonl"))
	assert.Empty(t, submitter.opts)
}

func TestImportListenBrainzFileSubmitError(t *testing.T) {
	submitter := &recordingListenSubmitter{err: errors.New("save failed")}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, submitter, nil, nil)

	err := svc.ImportListenBrainzFile(context.Background(), strings.NewReader(validListenBrainzLine), "test.jsonl")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ImportListenBrainzFile")
	assert.ErrorContains(t, err, "save failed")
}

func TestImportListenBrainzExport(t *testing.T) {
	configDir := t.TempDir()
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, nil, nil)
	writeImportZip(t, configDir, "listenbrainz_export.zip", map[string]string{
		"listens/listens.jsonl": validListenBrainzLine + "\n{bad\n",
		"listens/readme.txt":    "ignored",
		"other/ignored.jsonl":   validListenBrainzLine,
	})

	require.NoError(t, svc.ImportListenBrainzExport(context.Background(), "listenbrainz_export.zip"))
	require.Len(t, submitter.opts, 1)
	assert.Equal(t, "Desert", submitter.opts[0].TrackTitle)

	_, err := os.Stat(filepath.Join(configDir, "import", "listenbrainz_export.zip"))
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(configDir, "import_complete", "listenbrainz_export.zip"))
	assert.NoError(t, err)
}

func TestImportListenBrainzExportOpenError(t *testing.T) {
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, nil, nil, nil)
	require.Error(t, svc.ImportListenBrainzExport(context.Background(), "missing.zip"))
}

func TestImportKoitoFile(t *testing.T) {
	configDir := t.TempDir()
	artistMBID := uuid.New()
	albumMBID := uuid.New()
	trackMBID := uuid.New()
	repo := newExportFakeRepository()
	svc := newImportExportTestService(t, application.ImportExportConfig{
		ConfigDir:    configDir,
		ImportAfter:  time.Unix(1000, 0),
		ImportBefore: time.Unix(3000, 0),
	}, nil, repo, nil)

	listen := application.KoitoListen{
		ListenedAt: time.Unix(2000, 0).UTC(),
		Client:     "web",
		Track: application.KoitoTrack{
			MBID:     &trackMBID,
			Duration: 180,
			Aliases: []models.Alias{
				{Alias: "Track A", Primary: true},
				{Alias: "Track Alias"},
			},
		},
		Album: application.KoitoAlbum{
			ImageUrl:       "https://example.test/album.jpg",
			MBID:           &albumMBID,
			VariousArtists: true,
			Aliases: []models.Alias{
				{Alias: "Album A", Primary: true},
				{Alias: "Album Alias"},
			},
		},
		Artists: []application.KoitoArtist{{
			ImageUrl:  "https://example.test/artist.jpg",
			MBID:      &artistMBID,
			IsPrimary: true,
			Aliases: []models.Alias{
				{Alias: "Artist A", Primary: true},
				{Alias: "Artist Alias"},
			},
		}},
	}
	skipped := listen
	skipped.ListenedAt = time.Unix(500, 0).UTC()
	data, err := json.Marshal(application.KoitoExport{
		Version: "1",
		User:    "alice",
		Listens: []application.KoitoListen{listen, skipped},
	})
	require.NoError(t, err)
	writeImportFile(t, configDir, "koito_export.json", string(data))

	require.NoError(t, svc.ImportKoitoFile(context.Background(), "koito_export.json"))

	require.Len(t, repo.savedArtists, 1)
	savedArtist := repo.savedArtists[0]
	assert.Equal(t, "Artist A", savedArtist.Name)
	assert.Equal(t, artistMBID, savedArtist.MusicBrainzID)
	assert.Equal(t, "https://example.test/artist.jpg", savedArtist.ImageSrc)
	assert.NotEqual(t, uuid.Nil, savedArtist.Image)
	assert.Equal(t, []string{"Artist A", "Artist Alias"}, savedArtist.Aliases)

	require.Len(t, repo.savedAlbums, 1)
	savedAlbum := repo.savedAlbums[0]
	assert.Equal(t, "Album A", savedAlbum.Title)
	assert.Equal(t, albumMBID, savedAlbum.MusicBrainzID)
	assert.Equal(t, "https://example.test/album.jpg", savedAlbum.ImageSrc)
	assert.NotEqual(t, uuid.Nil, savedAlbum.Image)
	assert.True(t, savedAlbum.VariousArtists)
	assert.Equal(t, []int32{1}, savedAlbum.ArtistIDs)

	require.Len(t, repo.savedTracks, 1)
	savedTrack := repo.savedTracks[0]
	assert.Equal(t, "Track A", savedTrack.Title)
	assert.Equal(t, trackMBID, savedTrack.RecordingMbzID)
	assert.EqualValues(t, 180, savedTrack.Duration)
	assert.Equal(t, int32(2), savedTrack.AlbumID)
	assert.Equal(t, []int32{1}, savedTrack.ArtistIDs)
	assert.Equal(t, "Import", savedTrack.AliasSource)
	assert.Equal(t, []string{"Track A", "Track Alias"}, savedTrack.Aliases)

	require.Len(t, repo.savedListens, 1)
	savedListen := repo.savedListens[0]
	assert.Equal(t, int32(3), savedListen.TrackID)
	assert.True(t, savedListen.Time.Equal(time.Unix(2000, 0)))
	assert.Equal(t, "web", savedListen.Client)
	assert.EqualValues(t, models.SingleUserID, savedListen.UserID)

	_, err = os.Stat(filepath.Join(configDir, "import", "koito_export.json"))
	assert.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(filepath.Join(configDir, "import_complete", "koito_export.json"))
	assert.NoError(t, err)
}

func TestImportKoitoFileErrors(t *testing.T) {
	t.Run("unsupported version", func(t *testing.T) {
		configDir := t.TempDir()
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, nil, nil)
		writeImportFile(t, configDir, "koito.json", `{"version":"2","user":"alice","listens":[]}`)
		err := svc.ImportKoitoFile(context.Background(), "koito.json")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unupported version")
	})

	t.Run("invalid json", func(t *testing.T) {
		configDir := t.TempDir()
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, nil, nil)
		writeImportFile(t, configDir, "koito.json", "{broken")
		require.ErrorContains(t, svc.ImportKoitoFile(context.Background(), "koito.json"), "ImportKoitoFile")
	})

	t.Run("missing file", func(t *testing.T) {
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, nil, nil, nil)
		require.ErrorContains(t, svc.ImportKoitoFile(context.Background(), "missing.json"), "ImportKoitoFile")
	})

	t.Run("save listen error", func(t *testing.T) {
		configDir := t.TempDir()
		repo := newExportFakeRepository()
		repo.errs["SaveListen"] = errors.New("save failed")
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, repo, nil)
		data := `{"version":"1","user":"alice","listens":[{"listened_at":"1970-01-01T00:00:00Z","client":"web","track":{"duration":1,"aliases":[{"alias":"T","is_primary":true}]},"album":{"aliases":[{"alias":"A","is_primary":true}]},"artists":[{"aliases":[{"alias":"Ar","is_primary":true}]}]}]}`
		writeImportFile(t, configDir, "koito.json", data)
		err := svc.ImportKoitoFile(context.Background(), "koito.json")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ImportKoitoFile")
		assert.ErrorContains(t, err, "save failed")
		assertImportFileStayed(t, configDir, "koito.json")
	})
}

func TestImportDirectoryDispatchesFiles(t *testing.T) {
	configDir := t.TempDir()
	submitter := &recordingListenSubmitter{}
	repo := newExportFakeRepository()
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, repo, nil)

	writeImportFile(t, configDir, "Streaming_History_Audio_test.json",
		`[{"ts":"2026-12-20T10:00:00Z","master_metadata_track_name":"Spotify Track","master_metadata_album_artist_name":"Spotify Artist","master_metadata_album_album_name":"Album","reason_end":"trackdone","ms_played":1000}]`)
	writeImportFile(t, configDir, "maloja_test.json",
		`{"scrobbles":[{"time":2000,"track":{"artists":["Maloja Artist"],"title":"Maloja Track","album":{"albumtitle":"Album"}}}]}`)
	writeImportFile(t, configDir, "recenttracks_test.json",
		`[{"track":[{"artist":{"#text":"LastFM Artist"},"name":"LastFM Track","date":{"uts":"2000"}}]}]`)
	writeImportZip(t, configDir, "listenbrainz_test.zip", map[string]string{
		"listens/listens.jsonl": validListenBrainzLine + "\n",
	})
	writeImportFile(t, configDir, "koito_test.json",
		`{"version":"1","user":"alice","listens":[{"listened_at":"1970-01-01T00:33:20Z","client":"web","track":{"duration":1,"aliases":[{"alias":"Koito Track","is_primary":true}]},"album":{"aliases":[{"alias":"Koito Album","is_primary":true}]},"artists":[{"aliases":[{"alias":"Koito Artist","is_primary":true}]}]}]}`)
	writeImportFile(t, configDir, "unknown.json", `{}`)
	require.NoError(t, os.Mkdir(filepath.Join(configDir, "import", "nested"), 0o755))

	require.NoError(t, svc.ImportDirectory(context.Background()))
	require.Len(t, submitter.opts, 4)
	clients := make([]string, 0, len(submitter.opts))
	for _, opts := range submitter.opts {
		clients = append(clients, opts.Client)
	}
	assert.ElementsMatch(t, []string{"spotify", "maloja", "lastfm", "listenbrainz web"}, clients)
	require.Len(t, repo.savedListens, 1)
	assert.Equal(t, "web", repo.savedListens[0].Client)

	for _, name := range []string{
		"Streaming_History_Audio_test.json",
		"maloja_test.json",
		"recenttracks_test.json",
		"listenbrainz_test.zip",
		"koito_test.json",
	} {
		_, err := os.Stat(filepath.Join(configDir, "import_complete", name))
		assert.NoError(t, err, "expected %s to be moved", name)
	}
	_, err := os.Stat(filepath.Join(configDir, "import", "unknown.json"))
	assert.NoError(t, err)

	optsBefore := len(submitter.opts)
	listensBefore := len(repo.savedListens)
	require.NoError(t, svc.ImportDirectory(context.Background()))
	assert.Len(t, submitter.opts, optsBefore, "repeated run must not re-import moved files")
	assert.Len(t, repo.savedListens, listensBefore, "repeated run must not re-import moved files")
}

func TestImportDirectoryEmptyAndMissingDirectory(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, nil, nil, nil)
		require.NoError(t, svc.ImportDirectory(context.Background()))
	})

	t.Run("missing import dir", func(t *testing.T) {
		svc := application.NewImportExportService(application.ImportExportDeps{
			Config: application.ImportExportConfig{ConfigDir: t.TempDir()},
		})
		require.Error(t, svc.ImportDirectory(context.Background()))
	})
}

func TestImportDirectoryAggregatesErrorsAndRecoversPanic(t *testing.T) {
	t.Run("aggregates file errors", func(t *testing.T) {
		configDir := t.TempDir()
		repo := newExportFakeRepository()
		repo.exportErr = errors.New("export broken")
		submitter := &recordingListenSubmitter{err: errors.New("submit failed")}
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, repo, nil)
		writeImportFile(t, configDir, "recenttracks_a.json", `[{"track":[{"artist":{"#text":"A"},"name":"T","date":{"uts":"2000"}}]}]`)
		writeImportFile(t, configDir, "koito_b.json", `{"version":"2","user":"alice","listens":[]}`)
		err := svc.ImportDirectory(context.Background())
		require.Error(t, err)
		assert.ErrorContains(t, err, "recenttracks_a.json")
		assert.ErrorContains(t, err, "submit failed")
		assert.ErrorContains(t, err, "koito_b.json")
	})

	t.Run("recovers panic", func(t *testing.T) {
		configDir := t.TempDir()
		submitter := &recordingListenSubmitter{panicOnCall: true}
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, nil, nil)
		writeImportFile(t, configDir, "recenttracks_panic.json", `[{"track":[{"artist":{"#text":"A"},"name":"T","date":{"uts":"2000"}}]}]`)
		err := svc.ImportDirectory(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "panic")
		assertImportFileStayed(t, configDir, "recenttracks_panic.json")
	})
}

type failNthSaveListenRepo struct {
	*sqlite.Sqlite
	calls  int
	failAt int
	err    error
}

func (r *failNthSaveListenRepo) SaveListen(ctx context.Context, opts db.SaveListenOpts) error {
	r.calls++
	if r.calls == r.failAt {
		return r.err
	}
	return r.Sqlite.SaveListen(ctx, opts)
}

func TestImportKoitoFileRollsBackOnMidImportFailure(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(configDir, "import"), 0o755))
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })

	wantErr := errors.New("listen save failed")
	repo := &failNthSaveListenRepo{Sqlite: store, failAt: 2, err: wantErr}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, repo, nil)

	data := `{"version":"1","user":"alice","listens":[` +
		`{"listened_at":"1970-01-01T00:33:20Z","client":"web",` +
		`"track":{"duration":1,"aliases":[{"alias":"T1","is_primary":true}]},` +
		`"album":{"aliases":[{"alias":"A1","is_primary":true}]},` +
		`"artists":[{"aliases":[{"alias":"Ar1","is_primary":true}]}]},` +
		`{"listened_at":"1970-01-01T00:34:00Z","client":"web",` +
		`"track":{"duration":1,"aliases":[{"alias":"T2","is_primary":true}]},` +
		`"album":{"aliases":[{"alias":"A2","is_primary":true}]},` +
		`"artists":[{"aliases":[{"alias":"Ar2","is_primary":true}]}]}` +
		`]}`
	writeImportFile(t, configDir, "koito_atomic.json", data)

	err := svc.ImportKoitoFile(context.Background(), "koito_atomic.json")
	require.ErrorIs(t, err, wantErr)
	assert.Equal(t, 2, repo.calls)

	for _, query := range []string{
		`SELECT COUNT(*) FROM artists`,
		`SELECT COUNT(*) FROM artist_aliases`,
		`SELECT COUNT(*) FROM releases`,
		`SELECT COUNT(*) FROM release_aliases`,
		`SELECT COUNT(*) FROM tracks`,
		`SELECT COUNT(*) FROM track_aliases`,
		`SELECT COUNT(*) FROM artist_tracks`,
		`SELECT COUNT(*) FROM artist_releases`,
		`SELECT COUNT(*) FROM listens`,
	} {
		count, err := store.Count(query)
		require.NoError(t, err)
		assert.Zero(t, count, query)
	}

	_, statErr := os.Stat(filepath.Join(configDir, "import", "koito_atomic.json"))
	assert.NoError(t, statErr, "failed import must leave the source file in place")
}

func assertImportFileStayed(t *testing.T, configDir, name string) {
	t.Helper()
	_, err := os.Stat(filepath.Join(configDir, "import", name))
	assert.NoError(t, err, "source file must stay in import")
	_, err = os.Stat(filepath.Join(configDir, "import_complete", name))
	assert.ErrorIs(t, err, os.ErrNotExist, "failed import must not move source to import_complete")
}

func assertImportFileMoved(t *testing.T, configDir, name string) {
	t.Helper()
	_, err := os.Stat(filepath.Join(configDir, "import", name))
	assert.ErrorIs(t, err, os.ErrNotExist, "source file must be moved out of import")
	_, err = os.Stat(filepath.Join(configDir, "import_complete", name))
	assert.NoError(t, err, "source file must be moved to import_complete")
}

type failingListenSubmitter struct {
	calls    []application.SubmitListenOpts
	failAt   int
	err      error
	ctxAware bool
}

func (s *failingListenSubmitter) SubmitListen(ctx context.Context, opts application.SubmitListenOpts) error {
	if s.ctxAware {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if s.failAt > 0 && len(s.calls)+1 == s.failAt {
		return s.err
	}
	if s.failAt == 0 && s.err != nil {
		return s.err
	}
	s.calls = append(s.calls, opts)
	return nil
}

func TestImportersMissingEmptyAndMalformedFiles(t *testing.T) {
	ctx := context.Background()
	type importerCase struct {
		name           string
		filename       string
		run            func(*application.ImportExportService, context.Context, string) error
		writeEmpty     func(t *testing.T, configDir, filename string)
		writeMalformed func(t *testing.T, configDir, filename string)
	}
	writeJSON := func(content string) func(t *testing.T, configDir, filename string) {
		return func(t *testing.T, configDir, filename string) {
			writeImportFile(t, configDir, filename, content)
		}
	}
	writeZip := func(files map[string]string) func(t *testing.T, configDir, filename string) {
		return func(t *testing.T, configDir, filename string) {
			writeImportZip(t, configDir, filename, files)
		}
	}
	cases := []importerCase{
		{
			name:           "lastfm",
			filename:       "recenttracks-empty.json",
			run:            (*application.ImportExportService).ImportLastFMFile,
			writeEmpty:     writeJSON(`[]`),
			writeMalformed: writeJSON(`{broken`),
		},
		{
			name:           "spotify",
			filename:       "Streaming_History_Audio_empty.json",
			run:            (*application.ImportExportService).ImportSpotifyFile,
			writeEmpty:     writeJSON(`[]`),
			writeMalformed: writeJSON(`{broken`),
		},
		{
			name:           "maloja",
			filename:       "maloja_empty.json",
			run:            (*application.ImportExportService).ImportMalojaFile,
			writeEmpty:     writeJSON(`{"scrobbles":[]}`),
			writeMalformed: writeJSON(`{broken`),
		},
		{
			name:           "listenbrainz",
			filename:       "listenbrainz_empty.zip",
			run:            (*application.ImportExportService).ImportListenBrainzExport,
			writeEmpty:     writeZip(map[string]string{"listens/empty.jsonl": ""}),
			writeMalformed: writeJSON(`not a zip`),
		},
		{
			name:           "koito",
			filename:       "koito_empty.json",
			run:            (*application.ImportExportService).ImportKoitoFile,
			writeEmpty:     writeJSON(`{"version":"1","user":"alice","listens":[]}`),
			writeMalformed: writeJSON(`{broken`),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/missing file", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &recordingListenSubmitter{}
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
			require.Error(t, tc.run(svc, ctx, tc.filename))
			_, err := os.Stat(filepath.Join(configDir, "import_complete", tc.filename))
			assert.ErrorIs(t, err, os.ErrNotExist)
		})

		t.Run(tc.name+"/zero-byte file", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &recordingListenSubmitter{}
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
			writeImportFile(t, configDir, tc.filename, "")
			require.Error(t, tc.run(svc, ctx, tc.filename))
			assertImportFileStayed(t, configDir, tc.filename)
			assert.Empty(t, submitter.opts)
		})

		t.Run(tc.name+"/valid empty payload", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &recordingListenSubmitter{}
			repo := newExportFakeRepository()
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, repo, nil)
			tc.writeEmpty(t, configDir, tc.filename)
			require.NoError(t, tc.run(svc, ctx, tc.filename))
			assert.Empty(t, submitter.opts)
			assert.Empty(t, repo.savedListens)
			assertImportFileMoved(t, configDir, tc.filename)
		})

		t.Run(tc.name+"/malformed file", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &recordingListenSubmitter{}
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
			tc.writeMalformed(t, configDir, tc.filename)
			require.Error(t, tc.run(svc, ctx, tc.filename))
			assertImportFileStayed(t, configDir, tc.filename)
			assert.Empty(t, submitter.opts)
		})
	}
}

func TestImportersPropagateSubmitErrors(t *testing.T) {
	type importerCase struct {
		name     string
		filename string
		run      func(*application.ImportExportService, context.Context, string) error
		write    func(t *testing.T, configDir, filename string)
	}
	writeJSON := func(content string) func(t *testing.T, configDir, filename string) {
		return func(t *testing.T, configDir, filename string) {
			writeImportFile(t, configDir, filename, content)
		}
	}
	cases := []importerCase{
		{
			name:     "lastfm",
			filename: "recenttracks-submit.json",
			run:      (*application.ImportExportService).ImportLastFMFile,
			write:    writeJSON(`[{"track":[{"artist":{"#text":"A"},"name":"T","date":{"uts":"2000"}}]}]`),
		},
		{
			name:     "spotify",
			filename: "Streaming_History_Audio_submit.json",
			run:      (*application.ImportExportService).ImportSpotifyFile,
			write:    writeJSON(`[{"ts":"2026-12-20T10:00:00Z","master_metadata_track_name":"T","master_metadata_album_artist_name":"A","reason_end":"trackdone","ms_played":1000}]`),
		},
		{
			name:     "maloja",
			filename: "maloja_submit.json",
			run:      (*application.ImportExportService).ImportMalojaFile,
			write:    writeJSON(`{"scrobbles":[{"time":2000,"track":{"artists":["A"],"title":"T","album":{"albumtitle":"Al"}}}]}`),
		},
		{
			name:     "listenbrainz",
			filename: "listenbrainz_submit.zip",
			run:      (*application.ImportExportService).ImportListenBrainzExport,
			write: func(t *testing.T, configDir, filename string) {
				writeImportZip(t, configDir, filename, map[string]string{
					"listens/listens.jsonl": validListenBrainzLine + "\n",
				})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/timeout", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &failingListenSubmitter{err: context.DeadlineExceeded}
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
			tc.write(t, configDir, tc.filename)
			err := tc.run(svc, context.Background(), tc.filename)
			require.Error(t, err)
			assert.ErrorIs(t, err, context.DeadlineExceeded)
			assertImportFileStayed(t, configDir, tc.filename)
		})

		t.Run(tc.name+"/canceled context", func(t *testing.T) {
			configDir := t.TempDir()
			submitter := &failingListenSubmitter{ctxAware: true}
			svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
			tc.write(t, configDir, tc.filename)
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			err := tc.run(svc, ctx, tc.filename)
			require.Error(t, err)
			assert.ErrorIs(t, err, context.Canceled)
			assertImportFileStayed(t, configDir, tc.filename)
		})
	}
}

func TestImportListenBrainzExportPartialFailureLeavesFileForRetry(t *testing.T) {
	configDir := t.TempDir()
	filename := "listenbrainz_partial.zip"
	secondLine := `{"listened_at":1749780613,"track_metadata":{"track_name":"Second","artist_name":"Artist","release_name":"Album"}}`
	submitter := &failingListenSubmitter{failAt: 2, err: errors.New("network timeout")}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, submitter, newExportFakeRepository(), nil)
	writeImportZip(t, configDir, filename, map[string]string{
		"listens/listens.jsonl": validListenBrainzLine + "\n" + secondLine + "\n",
	})

	err := svc.ImportListenBrainzExport(context.Background(), filename)
	require.Error(t, err)
	assert.ErrorContains(t, err, "network timeout")
	assert.Len(t, submitter.calls, 1)
	assertImportFileStayed(t, configDir, filename)

	retrySubmitter := &recordingListenSubmitter{}
	retrySvc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, retrySubmitter, newExportFakeRepository(), nil)
	require.NoError(t, retrySvc.ImportListenBrainzExport(context.Background(), filename))
	require.Len(t, retrySubmitter.opts, 2)
	assertImportFileMoved(t, configDir, filename)
}

func TestImportListenBrainzFileScannerError(t *testing.T) {
	submitter := &recordingListenSubmitter{}
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: t.TempDir()}, submitter, newExportFakeRepository(), nil)
	input := strings.Repeat("x", 70*1024) + "\n" + validListenBrainzLine + "\n"
	err := svc.ImportListenBrainzFile(context.Background(), strings.NewReader(input), "test.jsonl")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ImportListenBrainzFile")
	assert.Empty(t, submitter.opts)
}

func TestImportKoitoFileMalformedListenRollsBack(t *testing.T) {
	configDir := t.TempDir()
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, store, nil)

	data := `{"version":"1","user":"alice","listens":[` +
		`{"listened_at":"1970-01-01T00:33:20Z","client":"web",` +
		`"track":{"duration":1,"aliases":[{"alias":"T1","is_primary":true}]},` +
		`"album":{"aliases":[{"alias":"A1","is_primary":true}]},` +
		`"artists":[{"aliases":[{"alias":"Ar1","is_primary":true}]}]},` +
		`{"listened_at":"1970-01-01T00:34:00Z","client":"web",` +
		`"track":{"duration":1,"aliases":[{"alias":"T2","is_primary":true}]},` +
		`"album":{"aliases":[{"alias":"A2","is_primary":true}]},` +
		`"artists":[]}` +
		`]}`
	writeImportFile(t, configDir, "koito_malformed.json", data)

	err := svc.ImportKoitoFile(context.Background(), "koito_malformed.json")
	require.Error(t, err)
	assert.ErrorContains(t, err, "no artists")
	assertImportFileStayed(t, configDir, "koito_malformed.json")
	for _, query := range []string{
		`SELECT COUNT(*) FROM artists`,
		`SELECT COUNT(*) FROM releases`,
		`SELECT COUNT(*) FROM tracks`,
		`SELECT COUNT(*) FROM listens`,
	} {
		count, err := store.Count(query)
		require.NoError(t, err)
		assert.Zero(t, count, query)
	}
}

func TestImportKoitoFileRepeatImportIsIdempotent(t *testing.T) {
	configDir := t.TempDir()
	store := newTestDB()
	t.Cleanup(func() { store.Close(context.Background()) })
	svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, nil, store, nil)

	filename := "koito_repeat.json"
	data := `{"version":"1","user":"alice","listens":[` +
		`{"listened_at":"1970-01-01T00:33:20Z","client":"web",` +
		`"track":{"duration":1,"aliases":[{"alias":"T1","is_primary":true}]},` +
		`"album":{"aliases":[{"alias":"A1","is_primary":true}]},` +
		`"artists":[{"aliases":[{"alias":"Ar1","is_primary":true}]}]}` +
		`]}`
	writeImportFile(t, configDir, filename, data)
	require.NoError(t, svc.ImportKoitoFile(context.Background(), filename))
	assertImportFileMoved(t, configDir, filename)

	queries := []string{
		`SELECT COUNT(*) FROM artists`,
		`SELECT COUNT(*) FROM releases`,
		`SELECT COUNT(*) FROM tracks`,
		`SELECT COUNT(*) FROM listens`,
		`SELECT COUNT(*) FROM artist_aliases`,
		`SELECT COUNT(*) FROM release_aliases`,
		`SELECT COUNT(*) FROM track_aliases`,
	}
	before := make(map[string]int)
	for _, query := range queries {
		count, err := store.Count(query)
		require.NoError(t, err)
		before[query] = count
	}
	assert.Equal(t, 1, before[`SELECT COUNT(*) FROM artists`])
	assert.Equal(t, 1, before[`SELECT COUNT(*) FROM releases`])
	assert.Equal(t, 1, before[`SELECT COUNT(*) FROM tracks`])
	assert.Equal(t, 1, before[`SELECT COUNT(*) FROM listens`])

	writeImportFile(t, configDir, filename, data)
	require.NoError(t, svc.ImportKoitoFile(context.Background(), filename))
	assertImportFileMoved(t, configDir, filename)
	for _, query := range queries {
		count, err := store.Count(query)
		require.NoError(t, err)
		assert.Equal(t, before[query], count, query)
	}
}

func TestFinishImportFailureReturnsError(t *testing.T) {
	const filename = "Streaming_History_Audio_finish.json"
	const content = `[{"ts":"2026-12-20T10:00:00Z","master_metadata_track_name":"T","master_metadata_album_artist_name":"A","reason_end":"trackdone","ms_played":1000}]`

	t.Run("destination is a directory", func(t *testing.T) {
		configDir := t.TempDir()
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, &recordingListenSubmitter{}, newExportFakeRepository(), nil)
		require.NoError(t, os.MkdirAll(filepath.Join(configDir, "import_complete", filename), 0o755))
		writeImportFile(t, configDir, filename, content)
		err := svc.ImportSpotifyFile(context.Background(), filename)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "finishImport")
		_, statErr := os.Stat(filepath.Join(configDir, "import", filename))
		assert.NoError(t, statErr, "source file must stay in import")
		info, statErr := os.Stat(filepath.Join(configDir, "import_complete", filename))
		require.NoError(t, statErr)
		assert.True(t, info.IsDir())
	})

	t.Run("complete path is a file", func(t *testing.T) {
		configDir := t.TempDir()
		svc := newImportExportTestService(t, application.ImportExportConfig{ConfigDir: configDir}, &recordingListenSubmitter{}, newExportFakeRepository(), nil)
		require.NoError(t, os.WriteFile(filepath.Join(configDir, "import_complete"), []byte("not a dir"), 0o644))
		writeImportFile(t, configDir, filename, content)
		err := svc.ImportSpotifyFile(context.Background(), filename)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "finishImport")
		_, statErr := os.Stat(filepath.Join(configDir, "import", filename))
		assert.NoError(t, statErr, "source file must stay in import")
	})
}
