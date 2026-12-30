package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
)

func TestCatalogServiceMergeArtistsWithAlbumMergesPreviewComponent(t *testing.T) {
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
			seed := albumTrackSeed{title: title}
			if i == 0 {
				for j := 0; j < listens; j++ {
					seed.listens = append(seed.listens, start+int64(j))
				}
			}
			out = append(out, seed)
		}
		return out
	}
	sourceImage := uuid.New()
	album4193, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
		Image:     sourceImage,
		ImageSrc:  "https://example.test/source.jpg",
		Aliases:   []string{"Грустная девчонка"},
	}, makeTracks(ruTracks, 18, 1000))
	album8365, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleRu,
		ArtistIDs: []int32{sourceArtist.ID},
	}, makeTracks(ruTracks, 8, 2000))
	album8617, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title:     titleEn,
		ArtistIDs: []int32{targetArtist.ID},
		Aliases:   []string{"Target Release Alias"},
	}, makeTracks(enTracks, 78, 3000))

	preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
	require.NoError(t, err)
	require.Len(t, preview.Components, 1)
	component := preview.Components[0]
	require.Equal(t, []int32{album4193, album8365, album8617}, component.AlbumIDs)
	require.Equal(t, album8617, component.SuggestedTargetID)

	result, err := svc.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []application.AlbumMergeSelection{
		{AlbumIDs: component.AlbumIDs, TargetAlbumID: component.SuggestedTargetID},
	})
	require.NoError(t, err)
	require.Len(t, result.AlbumMerges, 2)
	assert.Equal(t, int64(26), result.ListensTransferred)
	assert.Zero(t, result.ListenConflicts)

	_, err = store.GetArtist(ctx, db.GetArtistOpts{ID: sourceArtist.ID})
	require.ErrorIs(t, err, db.ErrNotFound)
	gotArtist, err := store.GetArtist(ctx, db.GetArtistOpts{ID: targetArtist.ID})
	require.NoError(t, err)
	assert.Equal(t, "Poshlaya Molly", gotArtist.Name)
	assert.Equal(t, int64(104), gotArtist.ListenCount)

	for _, removed := range []int32{album4193, album8365} {
		_, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: removed})
		require.ErrorIs(t, err, db.ErrNotFound)
	}
	gotAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: album8617})
	require.NoError(t, err)
	assert.Equal(t, titleEn, gotAlbum.Title)
	assert.Equal(t, int64(104), gotAlbum.ListenCount)
	assert.Contains(t, gotAlbum.Image.Small, sourceImage.String())
	aliases, err := store.GetAllAlbumAliases(ctx, album8617)
	require.NoError(t, err)
	aliasByValue := make(map[string]bool)
	for _, alias := range aliases {
		aliasByValue[alias.Alias] = alias.Primary
	}
	assert.True(t, aliasByValue[titleEn])
	assert.False(t, aliasByValue[titleRu])
	assert.False(t, aliasByValue["Грустная девчонка"])
	assert.False(t, aliasByValue["Target Release Alias"])

	mergedAlbums, err := store.ListAlbumMergeData(ctx, db.AlbumMergeDataOpts{AlbumIDs: []int32{album8617}})
	require.NoError(t, err)
	require.Len(t, mergedAlbums, 1)
	assert.Len(t, mergedAlbums[0].Tracks, 6)

	found, err := store.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{sourceArtist.Name},
		Title:       "Буду твоим пёсиком",
		Album:       titleRu,
	})
	require.NoError(t, err)
	redirectedTrack, err := store.GetTrack(ctx, db.GetTrackOpts{ID: found.TargetTrackID})
	require.NoError(t, err)
	assert.Equal(t, album8617, redirectedTrack.AlbumID)
	assert.Equal(t, "Budu tvoim pesikom", redirectedTrack.Title)
}

func TestCatalogServiceMergeArtistsWithAlbumMergesExplicitBlockedPair(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Nine Inch Nails"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "NIN"})
	require.NoError(t, err)
	sourceMBID := uuid.New()
	targetMBID := uuid.New()
	album3224, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "The Downward Spiral (Deluxe Edition)", ArtistIDs: []int32{sourceArtist.ID}, MusicBrainzID: sourceMBID,
	}, []albumTrackSeed{
		{title: "A", listens: []int64{100, 101}},
		{title: "B"},
	})
	album6710, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "The Downward Spiral", ArtistIDs: []int32{targetArtist.ID}, MusicBrainzID: targetMBID,
	}, []albumTrackSeed{
		{title: "A", listens: []int64{200, 201, 202, 203, 204, 205}},
		{title: "B"},
	})

	preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
	require.NoError(t, err)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	require.False(t, pair.Preselected)
	require.Equal(t, album6710, pair.SuggestedTargetID)

	_, err = svc.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []application.AlbumMergeSelection{
		{AlbumIDs: []int32{album3224, album6710}, TargetAlbumID: album3224},
	})
	require.ErrorIs(t, err, application.ErrInvalidInput)
	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: album3224})
	require.NoError(t, err)

	result, err := svc.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []application.AlbumMergeSelection{
		{AlbumIDs: []int32{album3224, album6710}, TargetAlbumID: album6710},
	})
	require.NoError(t, err)
	require.Len(t, result.AlbumMerges, 1)
	assert.Contains(t, result.AlbumMerges[0].Warnings, string(albummerge.WarningDifferentMBID))
	assert.True(t, result.AlbumMerges[0].AlbumMBIDConflict)

	gotAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: album6710})
	require.NoError(t, err)
	assert.Equal(t, "The Downward Spiral", gotAlbum.Title)
	require.NotNil(t, gotAlbum.MbzID)
	assert.Equal(t, targetMBID, *gotAlbum.MbzID)
	assert.Equal(t, int64(8), gotAlbum.ListenCount)
	aliases, err := store.GetAllAlbumAliases(ctx, album6710)
	require.NoError(t, err)
	aliasMap := make(map[string]bool)
	for _, alias := range aliases {
		aliasMap[alias.Alias] = alias.Primary
	}
	assert.True(t, aliasMap["The Downward Spiral"])
	assert.False(t, aliasMap["The Downward Spiral (Deluxe Edition)"])
}

func TestCatalogServiceMergeAlbumsWithResultUsesNewEngine(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	sourceID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "Old Title", ArtistIDs: []int32{artist.ID}, Aliases: []string{"Old Alias"},
	}, []albumTrackSeed{
		{title: "Song", listens: []int64{100, 200}, aliases: []string{"Song Alias"}},
		{title: "Bonus", listens: []int64{300}},
	})
	targetID, targetTracks := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "New Title", ArtistIDs: []int32{artist.ID},
	}, []albumTrackSeed{
		{title: "song", listens: []int64{200, 250}},
	})

	result, err := svc.MergeAlbumsWithResult(ctx, sourceID, targetID, false)
	require.NoError(t, err)
	assert.Equal(t, 1, result.MatchedTracks)
	assert.Equal(t, 1, result.MovedTracks)
	assert.Equal(t, int64(2), result.ListensTransferred)
	assert.Equal(t, int64(1), result.ListenConflicts)

	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: sourceID})
	require.ErrorIs(t, err, db.ErrNotFound)
	gotAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: targetID})
	require.NoError(t, err)
	assert.Equal(t, "New Title", gotAlbum.Title)
	assert.Equal(t, int64(4), gotAlbum.ListenCount)
	mergedAlbums, err := store.ListAlbumMergeData(ctx, db.AlbumMergeDataOpts{AlbumIDs: []int32{targetID}})
	require.NoError(t, err)
	require.Len(t, mergedAlbums, 1)
	assert.Len(t, mergedAlbums[0].Tracks, 2)
	gotTrack, err := store.GetTrack(ctx, db.GetTrackOpts{ID: targetTracks[0]})
	require.NoError(t, err)
	assert.Equal(t, int64(3), gotTrack.ListenCount)
	redirects, err := store.ListTrackRedirects(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, redirects)

	_, err = svc.MergeAlbumsWithResult(ctx, targetID, targetID, false)
	require.ErrorIs(t, err, application.ErrInvalidInput)
	err = svc.MergeAlbums(ctx, targetID, targetID, false)
	require.ErrorIs(t, err, application.ErrInvalidInput)
}

func TestCatalogServiceMergeArtistsWithAlbumMergesValidation(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target"})
	require.NoError(t, err)
	sourceID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "Same", ArtistIDs: []int32{sourceArtist.ID},
	}, []albumTrackSeed{{title: "Track", listens: []int64{100}}})
	targetID, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "Same", ArtistIDs: []int32{targetArtist.ID},
	}, []albumTrackSeed{{title: "Track", listens: []int64{200}}})

	tests := []struct {
		name       string
		fromID     int32
		toID       int32
		selections []application.AlbumMergeSelection
	}{
		{name: "self merge", fromID: sourceArtist.ID, toID: sourceArtist.ID},
		{name: "short selection", fromID: sourceArtist.ID, toID: targetArtist.ID, selections: []application.AlbumMergeSelection{{AlbumIDs: []int32{sourceID}, TargetAlbumID: sourceID}}},
		{name: "missing target in selection", fromID: sourceArtist.ID, toID: targetArtist.ID, selections: []application.AlbumMergeSelection{{AlbumIDs: []int32{sourceID, targetID}, TargetAlbumID: 9999}}},
		{name: "duplicate album in selection", fromID: sourceArtist.ID, toID: targetArtist.ID, selections: []application.AlbumMergeSelection{{AlbumIDs: []int32{sourceID, sourceID, targetID}, TargetAlbumID: targetID}}},
		{name: "overlapping selections", fromID: sourceArtist.ID, toID: targetArtist.ID, selections: []application.AlbumMergeSelection{
			{AlbumIDs: []int32{sourceID, targetID}, TargetAlbumID: targetID},
			{AlbumIDs: []int32{sourceID, targetID}, TargetAlbumID: targetID},
		}},
		{name: "wrong suggested target", fromID: sourceArtist.ID, toID: targetArtist.ID, selections: []application.AlbumMergeSelection{{AlbumIDs: []int32{sourceID, targetID}, TargetAlbumID: sourceID}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.MergeArtistsWithAlbumMerges(ctx, tt.fromID, tt.toID, false, false, tt.selections)
			require.ErrorIs(t, err, application.ErrInvalidInput)
		})
	}
	stillSource, err := store.GetArtist(ctx, db.GetArtistOpts{ID: sourceArtist.ID})
	require.NoError(t, err)
	assert.Equal(t, "Source", stillSource.Name)
	stillAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: sourceID})
	require.NoError(t, err)
	assert.Equal(t, int64(1), stillAlbum.ListenCount)
	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: targetID})
	require.NoError(t, err)
}

func TestCatalogServiceMergeArtistsWithAlbumMergesKeepsTargetSidePrimaryTitle(t *testing.T) {
	ctx := context.Background()
	svc, store := newAlbumMergeTestService(t)

	sourceArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Source Artist"})
	require.NoError(t, err)
	targetArtist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Target Artist"})
	require.NoError(t, err)
	sourceAlbum, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "Source Title", ArtistIDs: []int32{sourceArtist.ID},
	}, []albumTrackSeed{{title: "A", listens: []int64{100, 101, 102}}})
	targetAlbum, _ := seedMergeAlbum(t, store, db.SaveAlbumOpts{
		Title: "Target Title", ArtistIDs: []int32{targetArtist.ID},
	}, []albumTrackSeed{{title: "A", listens: []int64{200}}})

	preview, err := svc.PreviewArtistMerge(ctx, sourceArtist.ID, targetArtist.ID)
	require.NoError(t, err)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	require.Equal(t, sourceAlbum, pair.SuggestedTargetID)
	require.Equal(t, "Target Title", pair.PrimaryTitle)

	result, err := svc.MergeArtistsWithAlbumMerges(ctx, sourceArtist.ID, targetArtist.ID, false, false, []application.AlbumMergeSelection{
		{AlbumIDs: []int32{sourceAlbum, targetAlbum}, TargetAlbumID: sourceAlbum},
	})
	require.NoError(t, err)
	require.Len(t, result.AlbumMerges, 1)
	_, err = store.GetAlbum(ctx, db.GetAlbumOpts{ID: targetAlbum})
	require.ErrorIs(t, err, db.ErrNotFound)

	gotAlbum, err := store.GetAlbum(ctx, db.GetAlbumOpts{ID: sourceAlbum})
	require.NoError(t, err)
	assert.Equal(t, "Target Title", gotAlbum.Title)
	require.Len(t, gotAlbum.Artists, 1)
	assert.Equal(t, targetArtist.ID, gotAlbum.Artists[0].ID)
	aliases, err := store.GetAllAlbumAliases(ctx, sourceAlbum)
	require.NoError(t, err)
	aliasByValue := make(map[string]bool)
	for _, alias := range aliases {
		aliasByValue[alias.Alias] = alias.Primary
	}
	assert.True(t, aliasByValue["Target Title"])
	assert.False(t, aliasByValue["Source Title"])
}

func TestCatalogServiceMergeRejectsNonPositiveIDs(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		call func(*application.CatalogService) error
	}{
		{
			name: "merge albums zero source",
			call: func(svc *application.CatalogService) error {
				return svc.MergeAlbums(ctx, 0, 2, false)
			},
		},
		{
			name: "merge albums negative target",
			call: func(svc *application.CatalogService) error {
				return svc.MergeAlbums(ctx, 2, -1, false)
			},
		},
		{
			name: "merge albums with result zero source",
			call: func(svc *application.CatalogService) error {
				_, err := svc.MergeAlbumsWithResult(ctx, 0, 2, false)
				return err
			},
		},
		{
			name: "merge albums with result negative target",
			call: func(svc *application.CatalogService) error {
				_, err := svc.MergeAlbumsWithResult(ctx, 2, -1, false)
				return err
			},
		},
		{
			name: "merge artists zero source",
			call: func(svc *application.CatalogService) error {
				return svc.MergeArtists(ctx, 0, 2, false, false)
			},
		},
		{
			name: "merge artists negative target",
			call: func(svc *application.CatalogService) error {
				return svc.MergeArtists(ctx, 2, -1, false, false)
			},
		},
		{
			name: "merge artists with album merges zero source",
			call: func(svc *application.CatalogService) error {
				_, err := svc.MergeArtistsWithAlbumMerges(ctx, 0, 2, false, false, nil)
				return err
			},
		},
		{
			name: "merge artists with album merges negative target",
			call: func(svc *application.CatalogService) error {
				_, err := svc.MergeArtistsWithAlbumMerges(ctx, 2, -1, false, false, nil)
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeCatalogRepository()
			cache := newFakeCache()
			svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})
			err := tt.call(svc)
			require.ErrorIs(t, err, application.ErrInvalidInput)
			assert.Empty(t, repo.calls)
			assert.Zero(t, cache.deletedCount)
		})
	}
}
