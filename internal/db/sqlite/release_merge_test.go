package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func seedReleaseMergeUser(t *testing.T, s *Sqlite) {
	t.Helper()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
}

func TestMergeAlbumsMergesDuplicateTracksAliasesRedirectsAndKeepsBonusTracks(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	sourceArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Пошлая Молли"})
	require.NoError(t, err)
	targetArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Poshlaya Molly"})
	require.NoError(t, err)
	otherArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Other"})
	require.NoError(t, err)

	unrelatedAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Unrelated", ArtistIDs: []int32{otherArtist.ID}})
	require.NoError(t, err)
	unrelatedTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Unlistened unrelated", AlbumID: unrelatedAlbum.ID, ArtistIDs: []int32{otherArtist.ID},
	})
	require.NoError(t, err)

	sourceMBID := uuid.New()
	sourceImage := uuid.New()
	sourceTrackMBID := uuid.New()
	targetTrackMBID := uuid.New()
	sourceTitle := "Грустная девчонка с глазами как у собаки"
	targetTitle := "Grustnaja devchonka s glazami kak u sobaki"
	from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:         sourceTitle,
		ArtistIDs:     []int32{sourceArtist.ID},
		MusicBrainzID: sourceMBID,
		Image:         sourceImage,
		ImageSrc:      "https://example.test/source.jpg",
		Aliases:       []string{"Грустная альбом алиас"},
	})
	require.NoError(t, err)
	to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     targetTitle,
		ArtistIDs: []int32{targetArtist.ID},
		Aliases:   []string{"Target Album Alias"},
	})
	require.NoError(t, err)

	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:          "Буду твоим пёсиком",
		AlbumID:        from.ID,
		ArtistIDs:      []int32{sourceArtist.ID},
		Duration:       180,
		RecordingMbzID: sourceTrackMBID,
		Aliases:        []string{"Pesik"},
		AliasSource:    "Manual",
	})
	require.NoError(t, err)
	duplicateTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:       "Буду твоим песиком",
		AlbumID:     from.ID,
		ArtistIDs:   []int32{sourceArtist.ID},
		Duration:    0,
		Aliases:     []string{"Duplicate Alias"},
		AliasSource: "Manual",
	})
	require.NoError(t, err)
	bonusTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:       "Бонусный трек",
		AlbumID:     from.ID,
		ArtistIDs:   []int32{sourceArtist.ID},
		Aliases:     []string{"bonus alias"},
		AliasSource: "Manual",
	})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:          "Budu tvoim pesikom",
		AlbumID:        to.ID,
		ArtistIDs:      []int32{targetArtist.ID},
		Duration:       181,
		RecordingMbzID: targetTrackMBID,
		Aliases:        []string{"target track alias"},
		AliasSource:    "Manual",
	})
	require.NoError(t, err)

	for _, listen := range []struct {
		trackID int32
		at      int64
	}{
		{sourceTrack.ID, 100},
		{sourceTrack.ID, 200},
		{duplicateTrack.ID, 150},
		{targetTrack.ID, 200},
		{targetTrack.ID, 250},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: listen.trackID, Time: time.Unix(listen.at, 0), UserID: 1,
		}))
	}

	result, err := s.MergeAlbumsWithResult(ctx, from.ID, to.ID, false)
	require.NoError(t, err)
	assert.Equal(t, from.ID, result.SourceAlbumID)
	assert.Equal(t, to.ID, result.TargetAlbumID)
	assert.Equal(t, 2, result.MatchedTracks)
	assert.Equal(t, 1, result.MovedTracks)
	assert.Equal(t, int64(2), result.ListensTransferred)
	assert.Equal(t, int64(1), result.ListenConflicts)
	assert.True(t, result.AlbumMBIDTransferred)
	assert.False(t, result.AlbumMBIDConflict)
	assert.Equal(t, 1, result.TrackMBIDConflict)
	assert.Zero(t, result.TrackMBIDTransferred)

	_, err = s.GetAlbum(ctx, db.GetAlbumOpts{ID: from.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	gotAlbum, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: to.ID})
	require.NoError(t, err)
	assert.Equal(t, targetTitle, gotAlbum.Title)
	require.NotNil(t, gotAlbum.MbzID)
	assert.Equal(t, sourceMBID, *gotAlbum.MbzID)
	assert.Contains(t, gotAlbum.Image.Small, sourceImage.String())
	assert.Equal(t, int64(4), gotAlbum.ListenCount)

	var trackCount int
	require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM tracks WHERE release_id = ?`, to.ID).Scan(&trackCount))
	assert.Equal(t, 2, trackCount)
	_, err = s.GetTrack(ctx, db.GetTrackOpts{ID: sourceTrack.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	_, err = s.GetTrack(ctx, db.GetTrackOpts{ID: duplicateTrack.ID})
	require.ErrorIs(t, err, db.ErrNotFound)

	gotTrack, err := s.GetTrack(ctx, db.GetTrackOpts{ID: targetTrack.ID})
	require.NoError(t, err)
	require.NotNil(t, gotTrack.MbzID)
	assert.Equal(t, targetTrackMBID, *gotTrack.MbzID)
	assert.Equal(t, int64(4), gotTrack.ListenCount)

	var targetListenedAt []int64
	rows, err := s.db.QueryContext(ctx, `SELECT listened_at FROM listens WHERE track_id = ? ORDER BY listened_at`, targetTrack.ID)
	require.NoError(t, err)
	for rows.Next() {
		var at int64
		require.NoError(t, rows.Scan(&at))
		targetListenedAt = append(targetListenedAt, at)
	}
	require.NoError(t, rows.Close())
	assert.Equal(t, []int64{100, 150, 200, 250}, targetListenedAt)
	count, err := s.Count(`SELECT COUNT(*) FROM listens WHERE track_id IN (?, ?)`, sourceTrack.ID, duplicateTrack.ID)
	require.NoError(t, err)
	assert.Zero(t, count)

	albumAliases, err := s.GetAllAlbumAliases(ctx, to.ID)
	require.NoError(t, err)
	albumAliasMap := aliasMap(albumAliases)
	assert.True(t, albumAliasMap[targetTitle].Primary)
	assert.False(t, albumAliasMap[sourceTitle].Primary)
	assert.Equal(t, "Canonical", albumAliasMap[sourceTitle].Source)
	assert.False(t, albumAliasMap["Грустная альбом алиас"].Primary)
	assert.False(t, albumAliasMap["Target Album Alias"].Primary)

	trackAliases, err := s.GetAllTrackAliases(ctx, targetTrack.ID)
	require.NoError(t, err)
	trackAliasMap := aliasMap(trackAliases)
	assert.True(t, trackAliasMap["Budu tvoim pesikom"].Primary)
	assert.False(t, trackAliasMap["Буду твоим пёсиком"].Primary)
	assert.False(t, trackAliasMap["Pesik"].Primary)
	assert.False(t, trackAliasMap["Буду твоим песиком"].Primary)
	assert.False(t, trackAliasMap["Duplicate Alias"].Primary)
	assert.False(t, trackAliasMap["target track alias"].Primary)

	bonus, err := s.GetTrack(ctx, db.GetTrackOpts{ID: bonusTrack.ID})
	require.NoError(t, err)
	assert.Equal(t, to.ID, bonus.AlbumID)
	bonusAliases, err := s.GetAllTrackAliases(ctx, bonusTrack.ID)
	require.NoError(t, err)
	assert.True(t, aliasMap(bonusAliases)["Бонусный трек"].Primary)
	assert.False(t, aliasMap(bonusAliases)["bonus alias"].Primary)
	stillThere, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM tracks WHERE id = ?)`, unrelatedTrack.ID)
	require.NoError(t, err)
	assert.True(t, stillThere)

	var sourceArtistPrimary, targetArtistPrimary int
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_releases WHERE release_id = ? AND artist_id = ?`, to.ID, sourceArtist.ID,
	).Scan(&sourceArtistPrimary))
	assert.Zero(t, sourceArtistPrimary)
	require.NoError(t, s.QueryRow(
		`SELECT is_primary FROM artist_releases WHERE release_id = ? AND artist_id = ?`, to.ID, targetArtist.ID,
	).Scan(&targetArtistPrimary))
	assert.Equal(t, 1, targetArtistPrimary)
	trackArtists, err := s.GetArtistsForTrack(ctx, targetTrack.ID)
	require.NoError(t, err)
	require.Len(t, trackArtists, 2)
	assert.Equal(t, targetArtist.ID, trackArtists[0].ID)
	assert.True(t, trackArtists[0].IsPrimary)
	assert.Equal(t, sourceArtist.ID, trackArtists[1].ID)
	assert.False(t, trackArtists[1].IsPrimary)

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 6)
	for _, redirect := range redirects {
		assert.Equal(t, sourceTitle, redirect.SourceAlbum)
	}
	badDisplayAlbum, err := s.Count(`SELECT COUNT(*) FROM track_redirects WHERE display_album <> ?`, sourceTitle)
	require.NoError(t, err)
	assert.Zero(t, badDisplayAlbum)
	badSourceAlbum, err := s.Count(`SELECT COUNT(*) FROM track_redirects WHERE source_album <> ?`, "грустная девчонка с глазами как у собаки")
	require.NoError(t, err)
	assert.Zero(t, badSourceAlbum)
	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{sourceArtist.Name},
		Title:       "Буду твоим пёсиком",
		Album:       sourceTitle,
	})
	require.NoError(t, err)
	assert.Equal(t, targetTrack.ID, found.TargetTrackID)
	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"ПОШЛАЯ МОЛЛИ"},
		Title:       "Pesik",
		Album:       sourceTitle,
	})
	require.NoError(t, err)
	assert.Equal(t, targetTrack.ID, found.TargetTrackID)
	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{sourceArtist.Name},
		Title:       "Бонусный трек",
		Album:       sourceTitle,
	})
	require.NoError(t, err)
	assert.Equal(t, bonusTrack.ID, found.TargetTrackID)

	releases, err := s.Count(`SELECT COUNT(*) FROM releases`)
	require.NoError(t, err)
	assert.Equal(t, 2, releases)
	orphanTracks, err := s.Count(`SELECT COUNT(*) FROM tracks t LEFT JOIN releases r ON r.id = t.release_id WHERE r.id IS NULL`)
	require.NoError(t, err)
	assert.Zero(t, orphanTracks)
}

func TestMergeAlbumsTransfersTrackMBIDWhenTargetMissing(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Old", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "New", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	trackMBID := uuid.New()
	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track", AlbumID: from.ID, ArtistIDs: []int32{artist.ID}, RecordingMbzID: trackMBID,
	})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "track", AlbumID: to.ID, ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: sourceTrack.ID, Time: time.Unix(100, 0), UserID: 1,
	}))

	result, err := s.MergeAlbumsWithResult(ctx, from.ID, to.ID, false)
	require.NoError(t, err)
	assert.Equal(t, 1, result.TrackMBIDTransferred)
	assert.Zero(t, result.TrackMBIDConflict)
	got, err := s.GetTrack(ctx, db.GetTrackOpts{ID: targetTrack.ID})
	require.NoError(t, err)
	require.NotNil(t, got.MbzID)
	assert.Equal(t, trackMBID, *got.MbzID)
}

func TestMergeAlbumsRedirectsRetargetAndDoNotReenableDisabled(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Tool"})
	require.NoError(t, err)
	from, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Old Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	to, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "New Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "No Quarter", AlbumID: from.ID, ArtistIDs: []int32{artist.ID}, Aliases: []string{"Old Alias"},
	})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "No Quarter", AlbumID: to.ID, ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: sourceTrack.ID, Time: time.Unix(100, 0), UserID: 1}))

	disabledID := insertTrackRedirect(t, s, "Tool", "No Quarter", "Old Album", sourceTrack.ID, false)
	require.NoError(t, s.Exec(`UPDATE track_redirects SET origin = 'manual' WHERE id = ?`, disabledID))
	otherID := insertTrackRedirect(t, s, "Tool", "Earlier Source", "", sourceTrack.ID, true)

	require.NoError(t, s.MergeAlbums(ctx, from.ID, to.ID, false))

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 3)
	byID := make(map[int32]int32)
	for _, redirect := range redirects {
		byID[redirect.ID] = redirect.TargetTrackID
	}
	assert.Equal(t, targetTrack.ID, byID[disabledID])
	assert.Equal(t, targetTrack.ID, byID[otherID])

	var enabled int
	require.NoError(t, s.QueryRow(`SELECT enabled FROM track_redirects WHERE id = ?`, disabledID).Scan(&enabled))
	assert.Zero(t, enabled)
	require.NoError(t, s.QueryRow(`SELECT enabled FROM track_redirects WHERE id = ?`, otherID).Scan(&enabled))
	assert.Equal(t, 1, enabled)
	var origin string
	require.NoError(t, s.QueryRow(`SELECT origin FROM track_redirects WHERE id = ?`, otherID).Scan(&origin))
	assert.Equal(t, "test", origin)

	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "Old Alias",
		Album:       "Old Album",
	})
	require.NoError(t, err)
	assert.Equal(t, targetTrack.ID, found.TargetTrackID)
}

func TestMergeAlbumsRejectsSelfMergeWithoutChanges(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1}))

	err = s.MergeAlbums(ctx, album.ID, album.ID, false)
	require.ErrorIs(t, err, db.ErrInvalidInput)
	assert.Contains(t, err.Error(), "source and target albums must differ")
	got, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: album.ID})
	require.NoError(t, err)
	assert.Equal(t, "Album", got.Title)
	assert.Equal(t, int64(1), got.ListenCount)
}

func TestMergeArtistsWithoutSelectionsKeepsDuplicateReleasesSeparate(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	source, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source"})
	require.NoError(t, err)
	target, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target"})
	require.NoError(t, err)
	sourceAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Same Album", ArtistIDs: []int32{source.ID}})
	require.NoError(t, err)
	targetAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Same Album", ArtistIDs: []int32{target.ID}})
	require.NoError(t, err)
	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Same Track", AlbumID: sourceAlbum.ID, ArtistIDs: []int32{source.ID},
	})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Same Track", AlbumID: targetAlbum.ID, ArtistIDs: []int32{target.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: sourceTrack.ID, Time: time.Unix(100, 0), UserID: 1}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: targetTrack.ID, Time: time.Unix(200, 0), UserID: 1}))

	result, err := s.MergeArtistsWithAlbumMerges(ctx, source.ID, target.ID, false, false, nil)
	require.NoError(t, err)
	assert.Empty(t, result.ReleaseMerges)
	_, err = s.GetArtist(ctx, db.GetArtistOpts{ID: source.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	releases, err := s.Count(`SELECT COUNT(*) FROM releases`)
	require.NoError(t, err)
	assert.Equal(t, 2, releases)
	tracks, err := s.Count(`SELECT COUNT(*) FROM tracks`)
	require.NoError(t, err)
	assert.Equal(t, 2, tracks)
	listens, err := s.Count(`SELECT COUNT(*) FROM listens`)
	require.NoError(t, err)
	assert.Equal(t, 2, listens)
	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	assert.Empty(t, redirects)
}

func TestMergeArtistsWithAlbumMergesSequentialGroupAndValidation(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	sourceArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Пошлая Молли"})
	require.NoError(t, err)
	targetArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Poshlaya Molly"})
	require.NoError(t, err)

	titleRu := "Грустная девчонка с глазами как у собаки"
	titleEn := "Grustnaja devchonka s glazami kak u sobaki"
	ruTitles := []string{
		"Буду твоим пёсиком",
		"Все хотят меня поцеловать",
		"Райские цветы",
		"Гласс",
		"Типичная вечеринка с бассейном",
		"Значит дружба",
	}
	enTitles := []string{
		"Budu tvoim pesikom",
		"Vse khotjat menja potselovat'",
		"Rajskie cvety",
		"Glass",
		"Tipichnaja vecherinka s basseynom",
		"Znachit druzhba",
	}
	sourceImage := uuid.New()
	seed := func(opts db.SaveAlbumOpts, titles []string, listens int, start int64, withImage bool) int32 {
		if withImage {
			opts.Image = sourceImage
			opts.ImageSrc = "https://example.test/image.jpg"
		}
		album, err := s.SaveAlbum(ctx, opts)
		require.NoError(t, err)
		for i, title := range titles {
			var listenTimes []int64
			if i == 0 {
				for j := 0; j < listens; j++ {
					listenTimes = append(listenTimes, start+int64(j))
				}
			}
			track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
				Title: title, AlbumID: album.ID, ArtistIDs: opts.ArtistIDs,
			})
			require.NoError(t, err)
			for _, at := range listenTimes {
				require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
					TrackID: track.ID, Time: time.Unix(at, 0), UserID: 1,
				}))
			}
		}
		return album.ID
	}
	album4193 := seed(db.SaveAlbumOpts{
		Title: titleRu, ArtistIDs: []int32{sourceArtist.ID}, Aliases: []string{"Грустная девчонка"},
	}, ruTitles, 18, 1000, true)
	album8365 := seed(db.SaveAlbumOpts{
		Title: titleRu, ArtistIDs: []int32{sourceArtist.ID},
	}, ruTitles, 8, 2000, false)
	album8617 := seed(db.SaveAlbumOpts{
		Title: titleEn, ArtistIDs: []int32{targetArtist.ID},
	}, enTitles, 78, 3000, false)

	_, err = s.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []db.AlbumMergeSelection{
		{AlbumIDs: []int32{album4193, album8365, album8617}, TargetAlbumID: album4193},
	})
	require.ErrorIs(t, err, db.ErrInvalidInput)
	_, err = s.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []db.AlbumMergeSelection{
		{AlbumIDs: []int32{album4193, album8365, album8617}, TargetAlbumID: 999999},
	})
	require.ErrorIs(t, err, db.ErrInvalidInput)
	_, err = s.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, sourceArtist.ID, false, false, nil)
	require.ErrorIs(t, err, db.ErrInvalidInput)
	exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM artists WHERE id = ?)`, sourceArtist.ID)
	require.NoError(t, err)
	assert.True(t, exists)
	exists, err = s.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = ?)`, album4193)
	require.NoError(t, err)
	assert.True(t, exists)

	result, err := s.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []db.AlbumMergeSelection{
		{AlbumIDs: []int32{album4193, album8365, album8617}, TargetAlbumID: album8617},
	})
	require.NoError(t, err)
	assert.Len(t, result.ReleaseMerges, 2)
	assert.Equal(t, int64(26), result.ListensTransferred)
	assert.Zero(t, result.ListenConflicts)

	_, err = s.GetArtist(ctx, db.GetArtistOpts{ID: sourceArtist.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	for _, gone := range []int32{album4193, album8365} {
		exists, err := s.RowExists(`SELECT EXISTS (SELECT 1 FROM releases WHERE id = ?)`, gone)
		require.NoError(t, err)
		assert.False(t, exists)
	}
	gotAlbum, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: album8617})
	require.NoError(t, err)
	assert.Equal(t, titleEn, gotAlbum.Title)
	assert.Equal(t, int64(104), gotAlbum.ListenCount)
	assert.Contains(t, gotAlbum.Image.Small, sourceImage.String())
	aliases, err := s.GetAllAlbumAliases(ctx, album8617)
	require.NoError(t, err)
	aliasByValue := aliasMap(aliases)
	assert.True(t, aliasByValue[titleEn].Primary)
	assert.False(t, aliasByValue[titleRu].Primary)
	assert.False(t, aliasByValue["Грустная девчонка"].Primary)

	var trackCount int
	require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM tracks WHERE release_id = ?`, album8617).Scan(&trackCount))
	assert.Equal(t, 6, trackCount)
	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, redirects)
	for _, redirect := range redirects {
		assert.Equal(t, titleRu, redirect.SourceAlbum)
	}
	badDisplayAlbum, err := s.Count(`SELECT COUNT(*) FROM track_redirects WHERE display_album <> ?`, titleRu)
	require.NoError(t, err)
	assert.Zero(t, badDisplayAlbum)
	badSourceAlbum, err := s.Count(`SELECT COUNT(*) FROM track_redirects WHERE source_album <> ?`, "грустная девчонка с глазами как у собаки")
	require.NoError(t, err)
	assert.Zero(t, badSourceAlbum)
	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{sourceArtist.Name},
		Title:       "Буду твоим пёсиком",
		Album:       titleRu,
	})
	require.NoError(t, err)
	gotTrack, err := s.GetTrack(ctx, db.GetTrackOpts{ID: found.TargetTrackID})
	require.NoError(t, err)
	assert.Equal(t, album8617, gotTrack.AlbumID)
	assert.Equal(t, "Budu tvoim pesikom", gotTrack.Title)
}

func TestMergeArtistsWithAlbumMergesRollsBackEverythingOnFailure(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	seedReleaseMergeUser(t, s)

	sourceArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source"})
	require.NoError(t, err)
	targetArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target"})
	require.NoError(t, err)
	sourceAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Same", ArtistIDs: []int32{sourceArtist.ID}})
	require.NoError(t, err)
	targetAlbum, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Same", ArtistIDs: []int32{targetArtist.ID}})
	require.NoError(t, err)
	sourceTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track", AlbumID: sourceAlbum.ID, ArtistIDs: []int32{sourceArtist.ID},
	})
	require.NoError(t, err)
	targetTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track", AlbumID: targetAlbum.ID, ArtistIDs: []int32{targetArtist.ID},
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: sourceTrack.ID, Time: time.Unix(100, 0), UserID: 1}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: targetTrack.ID, Time: time.Unix(200, 0), UserID: 1}))
	require.NoError(t, s.Exec(`CREATE TRIGGER fail_artist_merge AFTER DELETE ON releases BEGIN SELECT RAISE(ABORT, 'merge boom'); END`))

	_, err = s.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []db.AlbumMergeSelection{
		{AlbumIDs: []int32{sourceAlbum.ID, targetAlbum.ID}, TargetAlbumID: targetAlbum.ID},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "merge boom")

	sourceStill, err := s.GetArtist(ctx, db.GetArtistOpts{ID: sourceArtist.ID})
	require.NoError(t, err)
	assert.Equal(t, "Source", sourceStill.Name)
	albumStill, err := s.GetAlbum(ctx, db.GetAlbumOpts{ID: sourceAlbum.ID})
	require.NoError(t, err)
	assert.Equal(t, int64(1), albumStill.ListenCount)
	trackStill, err := s.GetTrack(ctx, db.GetTrackOpts{ID: sourceTrack.ID})
	require.NoError(t, err)
	assert.Equal(t, sourceAlbum.ID, trackStill.AlbumID)
	gotTargetTrack, err := s.GetTrack(ctx, db.GetTrackOpts{ID: targetTrack.ID})
	require.NoError(t, err)
	assert.Equal(t, targetAlbum.ID, gotTargetTrack.AlbumID)
	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	assert.Empty(t, redirects)
}
