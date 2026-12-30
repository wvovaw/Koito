package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
)

type albumTrackSeed struct {
	title    string
	duration int32
	listens  []int64
	aliases  []string
	artists  []int32
}

func newAlbumMergeTestService(t *testing.T) (*application.CatalogService, *sqlite.Sqlite) {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	return application.NewCatalogService(application.CatalogDeps{Repository: store}), store
}

func seedMergeAlbum(t *testing.T, store *sqlite.Sqlite, opts db.SaveAlbumOpts, tracks []albumTrackSeed) (int32, []int32) {
	t.Helper()
	ctx := context.Background()
	album, err := store.SaveAlbum(ctx, opts)
	require.NoError(t, err)
	var trackIDs []int32
	for _, seed := range tracks {
		artistIDs := seed.artists
		if len(artistIDs) == 0 {
			artistIDs = opts.ArtistIDs
		}
		track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:       seed.title,
			AlbumID:     album.ID,
			ArtistIDs:   artistIDs,
			Duration:    seed.duration,
			Aliases:     seed.aliases,
			AliasSource: "Manual",
		})
		require.NoError(t, err)
		trackIDs = append(trackIDs, track.ID)
		for _, listenedAt := range seed.listens {
			require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
				TrackID: track.ID,
				Time:    time.Unix(listenedAt, 0),
				UserID:  1,
			}))
		}
	}
	return album.ID, trackIDs
}

func previewPair(t *testing.T, preview *albummerge.Preview, a, b int32) albummerge.PairPreview {
	t.Helper()
	for _, pair := range preview.Pairs {
		if (pair.SourceAlbumID == a && pair.TargetAlbumID == b) || (pair.SourceAlbumID == b && pair.TargetAlbumID == a) {
			return pair
		}
	}
	t.Fatalf("pair %d<->%d not found in %+v", a, b, preview.Pairs)
	return albummerge.PairPreview{}
}

func previewHasWarning(warnings []albummerge.Warning, code albummerge.WarningCode) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}

func previewAlbum(t *testing.T, preview *albummerge.Preview, id int32) albummerge.AlbumPreview {
	t.Helper()
	for _, album := range preview.Albums {
		if album.ID == id {
			return album
		}
	}
	t.Fatalf("album %d not found in preview", id)
	return albummerge.AlbumPreview{}
}

func TestCatalogServicePreviewArtistMergeFindsComponents(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Пошлая Молли"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Poshlaya Molly"})
	require.NoError(t, err)

	titleRu := "Грустная девчонка с глазами как у собаки"
	titleEn := "Grustnaja devchonka s glazami kak u sobaki"
	ruTracks := []string{
		"Буду твоим пёсиком",
		"Все хотят меня поцеловать",
		"Райские цветы",
		"Гласс",
		"Типичная вечеринка с бассейном",
		"Значит дружба",
	}
	enTracks := []string{
		"Budu tvoim pesikom",
		"Vse khotjat menja potselovat'",
		"Rajskie cvety",
		"Glass",
		"Tipichnaja vecherinka s basseynom",
		"Znachit druzhba",
	}
	makeTracks := func(titles []string, listens int, start int64) []albumTrackSeed {
		out := make([]albumTrackSeed, 0, len(titles))
		for i, title := range titles {
			var trackListens []int64
			if i == 0 {
				for j := 0; j < listens; j++ {
					trackListens = append(trackListens, start+int64(j))
				}
			}
			out = append(out, albumTrackSeed{title: title, listens: trackListens})
		}
		return out
	}

	imageID := uuid.New()
	album4193ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
		Image:     imageID,
		ImageSrc:  "https://example.test/cover.jpg",
		Aliases:   []string{"Грустная девчонка"},
	}, makeTracks(ruTracks, 18, 1000))
	album8365ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
	}, makeTracks(ruTracks, 8, 2000))
	album8617ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleEn,
		ArtistIDs: []int32{targetArtist.ID},
	}, makeTracks(enTracks, 78, 3000))
	_, _ = seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     "Другой альбом",
		ArtistIDs: []int32{sourceArtist.ID},
	}, []albumTrackSeed{{title: "Другая песня"}})

	preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
	require.NoError(t, err)
	assert.Equal(t, albummerge.ModeArtistMerge, preview.Mode)
	assert.Equal(t, sourceArtist.ID, preview.Scope.SourceArtistID)
	assert.Equal(t, targetArtist.ID, preview.Scope.TargetArtistID)
	require.Len(t, preview.Albums, 3)
	require.Len(t, preview.Pairs, 3)
	require.Len(t, preview.Components, 1)

	component := preview.Components[0]
	assert.Equal(t, []int32{album4193ID, album8365ID, album8617ID}, component.AlbumIDs)
	assert.Equal(t, album8617ID, component.SuggestedTargetID)
	assert.Equal(t, titleEn, component.PrimaryTitle)
	assert.Contains(t, component.AlternativeTitles, titleRu)
	assert.Equal(t, 95, component.Confidence)
	assert.Equal(t, albummerge.TierB, component.Tier)
	assert.True(t, component.Preselected)
	assert.Equal(t, int64(26), component.ListensToTransfer)
	assert.Zero(t, component.ListenConflicts)
	assert.Zero(t, component.UnmatchedTrackCount)
	assert.True(t, previewHasWarning(component.Warnings, albummerge.WarningTransliteration))
	require.Len(t, component.Merges, 2)
	for _, merge := range component.Merges {
		assert.Equal(t, album8617ID, merge.TargetAlbumID)
		assert.Len(t, merge.MatchedTracks, 6)
	}

	pairA := previewPair(t, preview, album4193ID, album8365ID)
	assert.Equal(t, 100, pairA.Confidence)
	assert.Equal(t, albummerge.TierA, pairA.Tier)
	assert.True(t, pairA.Preselected)
	pairB := previewPair(t, preview, album4193ID, album8617ID)
	assert.Equal(t, 95, pairB.Confidence)
	assert.Equal(t, albummerge.TierB, pairB.Tier)
	assert.True(t, pairB.Preselected)
	assert.Equal(t, albummerge.TitleMatchN3, pairB.TitleMatch)
	assert.True(t, previewHasWarning(pairB.Warnings, albummerge.WarningTransliteration))
	pairC := previewPair(t, preview, album8365ID, album8617ID)
	assert.Equal(t, 95, pairC.Confidence)
	assert.Equal(t, albummerge.TierB, pairC.Tier)
	assert.True(t, pairC.Preselected)
	assert.Equal(t, albummerge.TitleMatchN3, pairC.TitleMatch)

	album4193 := previewAlbum(t, preview, album4193ID)
	assert.Equal(t, int64(18), album4193.ListenCount)
	assert.Equal(t, []string{"Грустная девчонка"}, album4193.Aliases)
	assert.Contains(t, album4193.Image.Small, imageID.String())
	assert.Len(t, album4193.Tracks, 6)
	album8617 := previewAlbum(t, preview, album8617ID)
	assert.Equal(t, int64(78), album8617.ListenCount)
}

func TestCatalogServicePreviewArtistMergeWarnsMBIDAndMultiArtist(t *testing.T) {
	ctx := context.Background()
	t.Run("different mbid", func(t *testing.T) {
		svc, store := newAlbumMergeTestService(t)
		sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Nine Inch Nails"})
		require.NoError(t, err)
		targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "NIN"})
		require.NoError(t, err)
		mbid1 := uuid.New()
		mbid2 := uuid.New()
		album3224ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
			Title:         "The Downward Spiral (Deluxe Edition)",
			ArtistIDs:     []int32{sourceArtist.ID},
			MusicBrainzID: mbid1,
		}, []albumTrackSeed{
			{title: "A", listens: []int64{100, 101}},
			{title: "B"},
		})
		album6710ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
			Title:         "The Downward Spiral",
			ArtistIDs:     []int32{targetArtist.ID},
			MusicBrainzID: mbid2,
		}, []albumTrackSeed{
			{title: "A", listens: []int64{200, 201, 202, 203, 204, 205}},
			{title: "B"},
		})

		preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
		require.NoError(t, err)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, album3224ID, pair.SourceAlbumID)
		assert.Equal(t, album6710ID, pair.TargetAlbumID)
		assert.Equal(t, 93, pair.Confidence)
		assert.Equal(t, albummerge.TierB, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, previewHasWarning(pair.Warnings, albummerge.WarningDifferentMBID))
		assert.Equal(t, "The Downward Spiral", pair.PrimaryTitle)
		require.Len(t, preview.Components, 1)
		assert.False(t, preview.Components[0].Preselected)
		assert.True(t, previewHasWarning(preview.Components[0].Warnings, albummerge.WarningDifferentMBID))
	})

	t.Run("multi artist", func(t *testing.T) {
		svc, store := newAlbumMergeTestService(t)
		artist1, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Bladee"})
		require.NoError(t, err)
		artist2, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Thaiboy Digital"})
		require.NoError(t, err)
		artist3, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Ecco2K"})
		require.NoError(t, err)
		album241ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
			Title:     "D&G",
			ArtistIDs: []int32{artist1.ID, artist2.ID, artist3.ID},
		}, []albumTrackSeed{
			{title: "Track A", artists: []int32{artist1.ID, artist2.ID, artist3.ID}},
			{title: "Track B", artists: []int32{artist1.ID, artist2.ID, artist3.ID}},
		})
		album1606ID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
			Title:     "D&G",
			ArtistIDs: []int32{artist3.ID},
		}, []albumTrackSeed{
			{title: "Other A", artists: []int32{artist3.ID}},
			{title: "Other B", artists: []int32{artist3.ID}},
		})

		preview, err := svc.PreviewArtistMerge(ctx, artist1.ID, artist3.ID)
		require.NoError(t, err)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.ElementsMatch(t, []int32{album241ID, album1606ID}, []int32{pair.SourceAlbumID, pair.TargetAlbumID})
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, albummerge.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, previewHasWarning(pair.Warnings, albummerge.WarningMultiArtist))
	})

	t.Run("input validation", func(t *testing.T) {
		svc, _ := newAlbumMergeTestService(t)
		_, err := svc.PreviewArtistMerge(ctx, 1, 1)
		require.ErrorIs(t, err, application.ErrInvalidInput)
		_, err = svc.PreviewArtistMerge(ctx, 0, 2)
		require.ErrorIs(t, err, application.ErrInvalidInput)
		_, err = svc.PreviewArtistMerge(ctx, 1, 2)
		require.ErrorIs(t, err, application.ErrNotFound)
	})
}

func TestCatalogServicePreviewAlbumMergeManualPair(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Кровосток"})
	require.NoError(t, err)
	sourceMBID := uuid.New()
	sourceImage := uuid.New()
	sourceID, sourceTracks := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:         "ЧБ (Deluxe Version)",
		ArtistIDs:     []int32{artist.ID},
		MusicBrainzID: sourceMBID,
		Image:         sourceImage,
		ImageSrc:      "https://example.test/from.jpg",
		Aliases:       []string{"ЧБ Делюкс"},
	}, []albumTrackSeed{
		{title: "Буду твоим пёсиком", duration: 180, listens: []int64{100, 200}, aliases: []string{"Pesik"}},
		{title: "Буду твоим песиком", duration: 0, listens: []int64{300}},
		{title: "Райские цветы", listens: []int64{400}},
		{title: "Гласс"},
		{title: "Bonus Track", listens: []int64{500, 600}},
	})
	targetID, targetTracks := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     "ЧБ",
		ArtistIDs: []int32{artist.ID},
	}, []albumTrackSeed{
		{title: "Буду твоим песиком", duration: 180, listens: []int64{200, 250}},
		{title: "Райские цветы", listens: []int64{900}},
		{title: "Гласс"},
		{title: "Только у цели"},
	})

	preview, err := svc.PreviewAlbumMerge(ctx, sourceID, targetID)
	require.NoError(t, err)
	assert.Equal(t, albummerge.ModeAlbumMerge, preview.Mode)
	assert.Equal(t, sourceID, preview.Scope.SourceAlbumID)
	assert.Equal(t, targetID, preview.Scope.TargetAlbumID)
	require.Len(t, preview.Albums, 2)
	require.Len(t, preview.Pairs, 1)
	require.Len(t, preview.Components, 1)

	pair := preview.Pairs[0]
	assert.Equal(t, sourceID, pair.SourceAlbumID)
	assert.Equal(t, targetID, pair.TargetAlbumID)
	assert.Equal(t, targetID, pair.SuggestedTargetID)
	assert.Equal(t, "ЧБ", pair.PrimaryTitle)
	assert.Contains(t, pair.AlternativeTitles, "ЧБ (Deluxe Version)")
	assert.Equal(t, 54, pair.Confidence)
	assert.InDelta(t, 0.49, pair.TrackScore, 0.0001)
	assert.Equal(t, albummerge.TierC, pair.Tier)
	assert.False(t, pair.Preselected)
	assert.Equal(t, albummerge.TrackMatchJaccard, pair.TrackMatch)
	require.Len(t, pair.MatchedTracks, 4)
	require.Len(t, pair.UnmatchedSourceTracks, 1)
	require.Len(t, pair.UnmatchedTargetTracks, 1)
	assert.Equal(t, "Только у цели", pair.UnmatchedTargetTracks[0].Title)
	assert.Equal(t, int64(5), pair.ListensToTransfer)
	assert.Equal(t, int64(1), pair.ListenConflicts)
	assert.Contains(t, pair.AliasesToPreserve, "ЧБ (Deluxe Version)")
	assert.Contains(t, pair.AliasesToPreserve, "ЧБ Делюкс")
	assert.NotContains(t, pair.AliasesToPreserve, "ЧБ")
	assert.True(t, previewHasWarning(pair.Warnings, albummerge.WarningListenConflicts))

	var foundMatchedAliasRedirect, foundMovedRedirect bool
	for _, redirect := range pair.Redirects {
		assert.Equal(t, "чб (deluxe version)", redirect.SourceAlbum)
		assert.Equal(t, "ЧБ (Deluxe Version)", redirect.DisplayAlbum)
		if redirect.SourceTitle == "pesik" && redirect.DisplayTitle == "Pesik" && redirect.TargetTrackID == targetTracks[0] {
			foundMatchedAliasRedirect = true
		}
		if redirect.SourceTitle == "bonus track" && redirect.DisplayTitle == "Bonus Track" && redirect.TargetTrackID == sourceTracks[4] {
			foundMovedRedirect = true
		}
	}
	assert.True(t, foundMatchedAliasRedirect)
	assert.True(t, foundMovedRedirect)

	sourceAlbum := previewAlbum(t, preview, sourceID)
	assert.Contains(t, sourceAlbum.Image.Small, sourceImage.String())
	require.NotNil(t, sourceAlbum.MusicBrainzID)
	assert.Equal(t, sourceMBID, *sourceAlbum.MusicBrainzID)
	assert.Equal(t, []string{"ЧБ Делюкс"}, sourceAlbum.Aliases)

	component := preview.Components[0]
	assert.Equal(t, []int32{sourceID, targetID}, component.AlbumIDs)
	assert.Equal(t, targetID, component.SuggestedTargetID)
	assert.Equal(t, "ЧБ", component.PrimaryTitle)
	assert.Equal(t, int64(5), component.ListensToTransfer)
	assert.Equal(t, int64(1), component.ListenConflicts)
	assert.Equal(t, 1, component.UnmatchedTrackCount)
	require.Len(t, component.Merges, 1)
	assert.Equal(t, sourceID, component.Merges[0].SourceAlbumID)
	assert.Equal(t, targetID, component.Merges[0].TargetAlbumID)

	t.Run("self merge rejected", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, targetID, targetID)
		require.ErrorIs(t, err, application.ErrInvalidInput)
	})

	t.Run("invalid ids rejected", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, 0, targetID)
		require.ErrorIs(t, err, application.ErrInvalidInput)
	})

	t.Run("missing album returns not found", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, targetID, 99999)
		require.ErrorIs(t, err, application.ErrNotFound)
	})
}
