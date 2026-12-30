package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/duplicates"
)

type duplicateTrackSeed struct {
	title    string
	duration int32
	listens  []int64
	aliases  []string
	artists  []int32
}

func newDuplicateTestService(t *testing.T) (*application.CatalogService, *sqlite.Sqlite) {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	require.NoError(t, store.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	return application.NewCatalogService(application.CatalogDeps{Repository: store}), store
}

func seedDuplicateReleaseID(t *testing.T, store *sqlite.Sqlite, opts db.SaveAlbumOpts, tracks []duplicateTrackSeed) (int32, []int32) {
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

func previewPair(t *testing.T, preview *duplicates.Preview, a, b int32) duplicates.PairPreview {
	t.Helper()
	for _, pair := range preview.Pairs {
		if (pair.FromReleaseID == a && pair.ToReleaseID == b) || (pair.FromReleaseID == b && pair.ToReleaseID == a) {
			return pair
		}
	}
	t.Fatalf("pair %d<->%d not found in %+v", a, b, preview.Pairs)
	return duplicates.PairPreview{}
}

func previewHasWarning(warnings []duplicates.Warning, code duplicates.WarningCode) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}

func previewRelease(t *testing.T, preview *duplicates.Preview, id int32) duplicates.ReleasePreview {
	t.Helper()
	for _, release := range preview.Releases {
		if release.ID == id {
			return release
		}
	}
	t.Fatalf("release %d not found in preview", id)
	return duplicates.ReleasePreview{}
}

func TestCatalogServicePreviewArtistMergeFindsComponents(t *testing.T) {
	ctx := context.Background()
	svc, store := newDuplicateTestService(t)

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
	makeTracks := func(titles []string, listens int, start int64) []duplicateTrackSeed {
		out := make([]duplicateTrackSeed, 0, len(titles))
		for i, title := range titles {
			var trackListens []int64
			if i == 0 {
				for j := 0; j < listens; j++ {
					trackListens = append(trackListens, start+int64(j))
				}
			}
			out = append(out, duplicateTrackSeed{title: title, listens: trackListens})
		}
		return out
	}

	imageID := uuid.New()
	release4193ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
		Image:     imageID,
		ImageSrc:  "https://example.test/cover.jpg",
		Aliases:   []string{"Грустная девчонка"},
	}, makeTracks(ruTracks, 18, 1000))
	release8365ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
	}, makeTracks(ruTracks, 8, 2000))
	release8617ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:     titleEn,
		ArtistIDs: []int32{targetArtist.ID},
	}, makeTracks(enTracks, 78, 3000))
	_, _ = seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:     "Другой альбом",
		ArtistIDs: []int32{sourceArtist.ID},
	}, []duplicateTrackSeed{{title: "Другая песня"}})

	preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
	require.NoError(t, err)
	assert.Equal(t, duplicates.ModeArtistMerge, preview.Mode)
	assert.Equal(t, sourceArtist.ID, preview.Scope.FromArtistID)
	assert.Equal(t, targetArtist.ID, preview.Scope.ToArtistID)
	require.Len(t, preview.Releases, 3)
	assert.Equal(t, 3, len(preview.Pairs))
	require.Len(t, preview.Components, 1)

	component := preview.Components[0]
	assert.Equal(t, []int32{release4193ID, release8365ID, release8617ID}, component.ReleaseIDs)
	assert.Equal(t, release8617ID, component.SuggestedSurvivorID)
	assert.Equal(t, titleEn, component.PrimaryTitle)
	assert.Contains(t, component.AlternativeTitles, titleRu)
	assert.Equal(t, 95, component.Confidence)
	assert.Equal(t, duplicates.TierB, component.Tier)
	assert.True(t, component.Preselected)
	assert.Equal(t, int64(26), component.ListensToTransfer)
	assert.Zero(t, component.ListenConflicts)
	assert.Zero(t, component.UnmatchedTrackCount)
	assert.True(t, previewHasWarning(component.Warnings, duplicates.WarningTransliteration))
	require.Len(t, component.Merges, 2)
	for _, merge := range component.Merges {
		assert.Equal(t, release8617ID, merge.TargetReleaseID)
		assert.Len(t, merge.MatchedTracks, 6)
	}

	pairA := previewPair(t, preview, release4193ID, release8365ID)
	assert.Equal(t, 100, pairA.Confidence)
	assert.Equal(t, duplicates.TierA, pairA.Tier)
	assert.True(t, pairA.Preselected)
	pairB := previewPair(t, preview, release4193ID, release8617ID)
	assert.Equal(t, 95, pairB.Confidence)
	assert.Equal(t, duplicates.TierB, pairB.Tier)
	assert.True(t, pairB.Preselected)
	assert.Equal(t, duplicates.TitleMatchN3, pairB.TitleMatch)
	assert.True(t, previewHasWarning(pairB.Warnings, duplicates.WarningTransliteration))

	release4193 := previewRelease(t, preview, release4193ID)
	assert.Equal(t, int64(18), release4193.ListenCount)
	assert.Equal(t, []string{"Грустная девчонка"}, release4193.Aliases)
	assert.Contains(t, release4193.Image.Small, imageID.String())
	assert.Len(t, release4193.Tracks, 6)
	release8617 := previewRelease(t, preview, release8617ID)
	assert.Equal(t, int64(78), release8617.ListenCount)
}

func TestCatalogServicePreviewArtistMergeWarnsMBIDAndMultiArtist(t *testing.T) {
	ctx := context.Background()
	t.Run("different mbid", func(t *testing.T) {
		svc, store := newDuplicateTestService(t)
		sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Nine Inch Nails"})
		require.NoError(t, err)
		targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "NIN"})
		require.NoError(t, err)
		mbid1 := uuid.New()
		mbid2 := uuid.New()
		release3224ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
			Title:         "The Downward Spiral (Deluxe Edition)",
			ArtistIDs:     []int32{sourceArtist.ID},
			MusicBrainzID: mbid1,
		}, []duplicateTrackSeed{
			{title: "A", listens: []int64{100, 101}},
			{title: "B"},
		})
		release6710ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
			Title:         "The Downward Spiral",
			ArtistIDs:     []int32{targetArtist.ID},
			MusicBrainzID: mbid2,
		}, []duplicateTrackSeed{
			{title: "A", listens: []int64{200, 201, 202, 203, 204, 205}},
			{title: "B"},
		})

		preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
		require.NoError(t, err)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, release3224ID, pair.FromReleaseID)
		assert.Equal(t, release6710ID, pair.ToReleaseID)
		assert.Equal(t, 93, pair.Confidence)
		assert.Equal(t, duplicates.TierB, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, previewHasWarning(pair.Warnings, duplicates.WarningDifferentMBID))
		assert.Equal(t, "The Downward Spiral", pair.PrimaryTitle)
		require.Len(t, preview.Components, 1)
		assert.False(t, preview.Components[0].Preselected)
		assert.True(t, previewHasWarning(preview.Components[0].Warnings, duplicates.WarningDifferentMBID))
	})

	t.Run("multi artist", func(t *testing.T) {
		svc, store := newDuplicateTestService(t)
		artist1, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Bladee"})
		require.NoError(t, err)
		artist2, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Thaiboy Digital"})
		require.NoError(t, err)
		artist3, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Ecco2K"})
		require.NoError(t, err)
		release241ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
			Title:     "D&G",
			ArtistIDs: []int32{artist1.ID, artist2.ID, artist3.ID},
		}, []duplicateTrackSeed{
			{title: "Track A", artists: []int32{artist1.ID, artist2.ID, artist3.ID}},
			{title: "Track B", artists: []int32{artist1.ID, artist2.ID, artist3.ID}},
		})
		release1606ID, _ := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
			Title:     "D&G",
			ArtistIDs: []int32{artist3.ID},
		}, []duplicateTrackSeed{
			{title: "Other A", artists: []int32{artist3.ID}},
			{title: "Other B", artists: []int32{artist3.ID}},
		})

		preview, err := svc.PreviewArtistMerge(ctx, artist1.ID, artist3.ID)
		require.NoError(t, err)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.ElementsMatch(t, []int32{release241ID, release1606ID}, []int32{pair.FromReleaseID, pair.ToReleaseID})
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, duplicates.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, previewHasWarning(pair.Warnings, duplicates.WarningMultiArtist))
	})

	t.Run("input validation", func(t *testing.T) {
		svc, _ := newDuplicateTestService(t)
		_, err := svc.PreviewArtistMerge(ctx, 1, 1)
		require.ErrorIs(t, err, application.ErrInvalidInput)
		_, err = svc.PreviewArtistMerge(ctx, 0, 2)
		require.ErrorIs(t, err, application.ErrInvalidInput)
	})
}

func TestCatalogServicePreviewAlbumMergeManualPair(t *testing.T) {
	ctx := context.Background()
	svc, store := newDuplicateTestService(t)

	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Кровосток"})
	require.NoError(t, err)
	fromMBID := uuid.New()
	fromImage := uuid.New()
	fromID, fromTracks := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:         "ЧБ (Deluxe Version)",
		ArtistIDs:     []int32{artist.ID},
		MusicBrainzID: fromMBID,
		Image:         fromImage,
		ImageSrc:      "https://example.test/from.jpg",
		Aliases:       []string{"ЧБ Делюкс"},
	}, []duplicateTrackSeed{
		{title: "Буду твоим пёсиком", duration: 180, listens: []int64{100, 200}, aliases: []string{"Pesik"}},
		{title: "Буду твоим песиком", duration: 0, listens: []int64{300}},
		{title: "Райские цветы", listens: []int64{400}},
		{title: "Гласс"},
		{title: "Bonus Track", listens: []int64{500, 600}},
	})
	toID, toTracks := seedDuplicateReleaseID(t, store, db.SaveAlbumOpts{
		Title:     "ЧБ",
		ArtistIDs: []int32{artist.ID},
	}, []duplicateTrackSeed{
		{title: "Буду твоим песиком", duration: 180, listens: []int64{200, 250}},
		{title: "Райские цветы", listens: []int64{900}},
		{title: "Гласс"},
		{title: "Только у цели"},
	})

	preview, err := svc.PreviewAlbumMerge(ctx, fromID, toID)
	require.NoError(t, err)
	assert.Equal(t, duplicates.ModeAlbumMerge, preview.Mode)
	assert.Equal(t, fromID, preview.Scope.FromReleaseID)
	assert.Equal(t, toID, preview.Scope.ToReleaseID)
	require.Len(t, preview.Releases, 2)
	require.Len(t, preview.Pairs, 1)
	require.Len(t, preview.Components, 1)

	pair := preview.Pairs[0]
	assert.Equal(t, fromID, pair.FromReleaseID)
	assert.Equal(t, toID, pair.ToReleaseID)
	assert.Equal(t, toID, pair.SuggestedSurvivorID)
	assert.Equal(t, "ЧБ", pair.PrimaryTitle)
	assert.Contains(t, pair.AlternativeTitles, "ЧБ (Deluxe Version)")
	assert.Equal(t, 54, pair.Confidence)
	assert.InDelta(t, 0.49, pair.TrackScore, 0.0001)
	assert.Equal(t, duplicates.TierC, pair.Tier)
	assert.False(t, pair.Preselected)
	assert.Equal(t, duplicates.TrackMatchJaccard, pair.TrackMatch)
	require.Len(t, pair.MatchedTracks, 3)
	require.Len(t, pair.UnmatchedSourceTracks, 2)
	require.Len(t, pair.UnmatchedTargetTracks, 1)
	assert.Equal(t, "Только у цели", pair.UnmatchedTargetTracks[0].Title)
	assert.Equal(t, int64(5), pair.ListensToTransfer)
	assert.Equal(t, int64(1), pair.ListenConflicts)
	assert.Contains(t, pair.AliasesToPreserve, "ЧБ (Deluxe Version)")
	assert.Contains(t, pair.AliasesToPreserve, "ЧБ Делюкс")
	assert.NotContains(t, pair.AliasesToPreserve, "ЧБ")
	assert.True(t, previewHasWarning(pair.Warnings, duplicates.WarningListenConflicts))

	var foundMatchedAliasRedirect, foundMovedRedirect bool
	for _, redirect := range pair.Redirects {
		assert.Equal(t, "ЧБ (Deluxe Version)", redirect.SourceAlbum)
		if redirect.SourceTitle == "Pesik" && redirect.TargetTrackID == toTracks[0] {
			foundMatchedAliasRedirect = true
		}
		if redirect.SourceTitle == "Bonus Track" && redirect.TargetTrackID == fromTracks[4] {
			foundMovedRedirect = true
		}
	}
	assert.True(t, foundMatchedAliasRedirect)
	assert.True(t, foundMovedRedirect)

	fromRelease := previewRelease(t, preview, fromID)
	assert.Contains(t, fromRelease.Image.Small, fromImage.String())
	require.NotNil(t, fromRelease.MusicBrainzID)
	assert.Equal(t, fromMBID, *fromRelease.MusicBrainzID)
	assert.Equal(t, []string{"ЧБ Делюкс"}, fromRelease.Aliases)

	component := preview.Components[0]
	assert.Equal(t, []int32{fromID, toID}, component.ReleaseIDs)
	assert.Equal(t, toID, component.SuggestedSurvivorID)
	assert.Equal(t, "ЧБ", component.PrimaryTitle)
	assert.Equal(t, int64(5), component.ListensToTransfer)
	assert.Equal(t, int64(1), component.ListenConflicts)
	assert.Equal(t, 2, component.UnmatchedTrackCount)
	require.Len(t, component.Merges, 1)
	assert.Equal(t, fromID, component.Merges[0].SourceReleaseID)
	assert.Equal(t, toID, component.Merges[0].TargetReleaseID)

	t.Run("self merge rejected", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, toID, toID)
		require.ErrorIs(t, err, application.ErrInvalidInput)
	})

	t.Run("invalid ids rejected", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, 0, toID)
		require.ErrorIs(t, err, application.ErrInvalidInput)
	})

	t.Run("missing album returns not found", func(t *testing.T) {
		_, err := svc.PreviewAlbumMerge(ctx, toID, 99999)
		require.ErrorIs(t, err, application.ErrNotFound)
	})
}
