package duplicates_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/duplicates"
)

func TestPreviewResearchGroup4193(t *testing.T) {
	titleRu := "Грустная девчонка с глазами как у собаки"
	titleEn := "Grustnaja devchonka s glazami kak u sobaki"
	tracksRu := []string{
		"Буду твоим пёсиком",
		"Все хотят меня поцеловать",
		"Райские цветы",
		"Гласс",
		"Типичная вечеринка с бассейном",
		"Значит дружба",
	}
	tracksEn := []string{
		"Budu tvoim pesikom",
		"Vse khotjat menja potselovat'",
		"Rajskie cvety",
		"Glass",
		"Tipichnaja vecherinka s basseynom",
		"Znachit druzhba",
	}
	r4193 := makeRelease(4193, titleRu, []int32{1}, nil, withListenCount(tracksWithPrefix(41930, tracksRu...), 1000, 18)...)
	r8365 := makeRelease(8365, titleRu, []int32{1}, nil, withListenCount(tracksWithPrefix(83650, tracksRu...), 2000, 8)...)
	r8617 := makeRelease(8617, titleEn, []int32{2}, nil, withListenCount(tracksWithPrefix(86170, tracksEn...), 3000, 78)...)

	preview := duplicates.BuildPreview(duplicates.PreviewOptions{
		Mode:         duplicates.ModeArtistMerge,
		FromArtistID: 1,
		ToArtistID:   2,
		Releases:     []*dbRelease{r4193, r8365, r8617},
	})

	assert.Equal(t, duplicates.ModeArtistMerge, preview.Mode)
	assert.Equal(t, int32(1), preview.Scope.FromArtistID)
	assert.Equal(t, int32(2), preview.Scope.ToArtistID)
	require.Len(t, preview.Releases, 3)
	require.Len(t, preview.Pairs, 3)
	require.Len(t, preview.Components, 1)

	pairA := findPair(t, preview, 4193, 8365)
	assert.Equal(t, 100, pairA.Confidence)
	assert.Equal(t, duplicates.TierA, pairA.Tier)
	assert.True(t, pairA.Preselected)
	assert.Equal(t, duplicates.TitleMatchRaw, pairA.TitleMatch)
	assert.Equal(t, duplicates.TrackMatchExactMultitrack, pairA.TrackMatch)
	assert.Equal(t, int32(4193), pairA.SuggestedSurvivorID)
	assert.Equal(t, titleRu, pairA.PrimaryTitle)
	assert.Len(t, pairA.MatchedTracks, 6)
	assert.Empty(t, pairA.UnmatchedSourceTracks)
	assert.Empty(t, pairA.UnmatchedTargetTracks)

	pairB := findPair(t, preview, 4193, 8617)
	assert.Equal(t, 95, pairB.Confidence)
	assert.Equal(t, duplicates.TierB, pairB.Tier)
	assert.True(t, pairB.Preselected)
	assert.Equal(t, duplicates.TitleMatchN3, pairB.TitleMatch)
	assert.Equal(t, duplicates.TrackMatchExactMultitrack, pairB.TrackMatch)
	assert.True(t, hasWarningCode(pairB.Warnings, duplicates.WarningTransliteration))
	assert.Equal(t, int32(8617), pairB.SuggestedSurvivorID)
	assert.Equal(t, titleEn, pairB.PrimaryTitle)
	assert.Len(t, pairB.MatchedTracks, 6)
	assert.Equal(t, int64(18), pairB.ListensToTransfer)
	assert.Zero(t, pairB.ListenConflicts)

	component := preview.Components[0]
	assert.Equal(t, []int32{4193, 8365, 8617}, component.ReleaseIDs)
	assert.Equal(t, int32(8617), component.SuggestedSurvivorID)
	assert.Equal(t, titleEn, component.PrimaryTitle)
	assert.Contains(t, component.AlternativeTitles, titleRu)
	assert.Equal(t, 95, component.Confidence)
	assert.Equal(t, duplicates.TierB, component.Tier)
	assert.True(t, component.Preselected)
	require.Len(t, component.Merges, 2)
	assert.Equal(t, int64(26), component.ListensToTransfer)
	assert.Zero(t, component.ListenConflicts)
	assert.Zero(t, component.UnmatchedTrackCount)
	assert.True(t, hasWarningCode(component.Warnings, duplicates.WarningTransliteration))
	for _, merge := range component.Merges {
		assert.Equal(t, int32(8617), merge.TargetReleaseID)
		assert.Len(t, merge.MatchedTracks, 6)
	}

	release4193, ok := releaseByID(preview, 4193)
	require.True(t, ok)
	assert.Equal(t, titleRu, release4193.Title)
	assert.Equal(t, int64(18), release4193.ListenCount)
	require.Len(t, release4193.Tracks, 6)
	release8617, ok := releaseByID(preview, 8617)
	require.True(t, ok)
	assert.Equal(t, int64(78), release8617.ListenCount)
}

func TestPreviewDuplicateTrack4473(t *testing.T) {
	r4473 := makeRelease(4473, "Грустная девчонка с глазами как у собаки", []int32{1}, nil,
		trackSpec{id: 10, title: "Буду твоим пёсиком", listens: []int64{1, 2}},
		trackSpec{id: 11, title: "Буду твоим песиком", listens: []int64{3}},
		trackSpec{id: 12, title: "Райские цветы"},
		trackSpec{id: 13, title: "Гласс"},
		trackSpec{id: 14, title: "Значит дружба"},
	)
	r8648 := makeRelease(8648, "Grustnaja devchonka s glazami kak u sobaki", []int32{1}, nil,
		trackSpec{id: 20, title: "Budu tvoim pesikom"},
		trackSpec{id: 21, title: "Rajskie cvety"},
		trackSpec{id: 22, title: "Glass"},
		trackSpec{id: 23, title: "Znachit druzhba"},
	)
	preview := albumPairPreview(r4473, r8648)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, 69, pair.Confidence)
	assert.Equal(t, duplicates.TierC, pair.Tier)
	assert.False(t, pair.Preselected)
	assert.Equal(t, duplicates.TitleMatchN3, pair.TitleMatch)
	assert.Equal(t, duplicates.TrackMatchContainment, pair.TrackMatch)
	assert.Equal(t, int32(8648), pair.SuggestedSurvivorID)
	assert.Len(t, pair.MatchedTracks, 4)
	require.Len(t, pair.UnmatchedSourceTracks, 1)
	assert.Equal(t, "Буду твоим песиком", pair.UnmatchedSourceTracks[0].Title)
	assert.Equal(t, int64(3), pair.ListensToTransfer)
	assert.Zero(t, pair.ListenConflicts)

	require.Len(t, preview.Components, 1)
	component := preview.Components[0]
	assert.Equal(t, int32(8648), component.SuggestedSurvivorID)
	assert.Equal(t, 1, component.UnmatchedTrackCount)
	require.Len(t, component.Merges, 1)
	merge := component.Merges[0]
	assert.Equal(t, int32(4473), merge.SourceReleaseID)
	assert.Equal(t, int32(8648), merge.TargetReleaseID)
	assert.Len(t, merge.MatchedTracks, 4)
	require.Len(t, merge.UnmatchedSourceTracks, 1)
	assert.Equal(t, int64(3), merge.ListensToTransfer)
}

func TestPreviewDisjointGroup5707(t *testing.T) {
	r5707 := singleTrackRelease(5707, "8 способов как бросить...", "Супермаркет", 0)
	r6938 := singleTrackRelease(6938, "8 способов как бросить...", "Любимая песня твоей сестры", 0)
	r7637 := makeRelease(7637, "8 способов как бросить...", []int32{2}, nil,
		trackSpec{id: 763700, title: "Lin Ansty"},
	)
	preview := duplicates.BuildPreview(duplicates.PreviewOptions{
		Mode:         duplicates.ModeArtistMerge,
		FromArtistID: 1,
		ToArtistID:   2,
		Releases:     []*dbRelease{r5707, r6938, r7637},
	})
	require.Len(t, preview.Pairs, 3)
	for _, pair := range preview.Pairs {
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, duplicates.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.Equal(t, duplicates.TrackMatchDisjoint, pair.TrackMatch)
		assert.Empty(t, pair.MatchedTracks)
	}
	assert.Empty(t, preview.Components)
}

func TestPreviewMBIDConflictAndMultiArtist(t *testing.T) {
	t.Run("different mbid component is not preselected", func(t *testing.T) {
		mbid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		mbid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
		r3224 := makeRelease(3224, "The Downward Spiral (Deluxe Edition)", []int32{1}, &mbid1,
			withListenCount(tracksWithPrefix(32240, "A", "B"), 100, 2)...)
		r6710 := makeRelease(6710, "The Downward Spiral", []int32{2}, &mbid2,
			withListenCount(tracksWithPrefix(67100, "A", "B"), 200, 6)...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{r3224, r6710},
		})
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, 93, pair.Confidence)
		assert.Equal(t, duplicates.TierB, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, hasWarningCode(pair.Warnings, duplicates.WarningDifferentMBID))
		assert.True(t, hasWarningCode(pair.Warnings, duplicates.WarningEdition))
		assert.Equal(t, int32(6710), pair.SuggestedSurvivorID)
		assert.Equal(t, "The Downward Spiral", pair.PrimaryTitle)
		require.Len(t, preview.Components, 1)
		assert.False(t, preview.Components[0].Preselected)
		assert.True(t, hasWarningCode(preview.Components[0].Warnings, duplicates.WarningDifferentMBID))
	})

	t.Run("multi artist different sets not preselected", func(t *testing.T) {
		r241 := makeRelease(241, "D&G", []int32{1, 2, 3}, nil,
			tracksWithPrefix(2410, "A", "B", "C")...)
		r1606 := makeRelease(1606, "D&G", []int32{3}, nil,
			tracksWithPrefix(16060, "X", "Y")...)
		preview := albumPairPreview(r241, r1606)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, duplicates.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, hasWarningCode(pair.Warnings, duplicates.WarningMultiArtist))
	})

	t.Run("artist merge maps source artist to target when comparing sets", func(t *testing.T) {
		r1 := makeRelease(1, "Same", []int32{1, 3}, nil, tracksWithPrefix(10, "A", "B")...)
		r2 := makeRelease(2, "Same", []int32{2, 3}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{r1, r2},
		})
		require.Len(t, preview.Pairs, 1)
		assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, duplicates.WarningMultiArtist))
		assert.True(t, preview.Pairs[0].Preselected)
	})
}

func TestPreviewSurvivorAndPrimaryTitlePriority(t *testing.T) {
	t.Run("mbid beats listens", func(t *testing.T) {
		mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		from := makeRelease(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 100)...)
		to := makeRelease(200, "Target Title", []int32{2}, &mbid, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 1)...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{from, to},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(200), pair.SuggestedSurvivorID)
		assert.Equal(t, "Target Title", pair.PrimaryTitle)
	})

	t.Run("listens beat target side and primary title still follows target", func(t *testing.T) {
		from := makeRelease(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 50)...)
		to := makeRelease(200, "Target Title", []int32{2}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 5)...)
		from.MusicBrainzID = nil
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{from, to},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(100), pair.SuggestedSurvivorID)
		assert.Equal(t, int32(100), pair.ToReleaseID)
		assert.Equal(t, int32(200), pair.FromReleaseID)
		assert.Equal(t, "Target Title", pair.PrimaryTitle)
		assert.Contains(t, pair.AlternativeTitles, "Source Title")
		assert.Contains(t, pair.AliasesToPreserve, "Source Title")
		require.Len(t, preview.Components, 1)
		component := preview.Components[0]
		assert.Equal(t, int32(100), component.SuggestedSurvivorID)
		assert.Equal(t, "Target Title", component.PrimaryTitle)
		assert.Contains(t, component.AlternativeTitles, "Source Title")
	})

	t.Run("target side beats smaller id", func(t *testing.T) {
		from := makeRelease(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 10)...)
		to := makeRelease(200, "Target Title", []int32{2}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 10)...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{from, to},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(200), pair.SuggestedSurvivorID)
	})

	t.Run("smaller id within same side", func(t *testing.T) {
		a := makeRelease(100, "Same", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 10)...)
		b := makeRelease(200, "Same", []int32{1}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 10)...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{a, b},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(100), pair.SuggestedSurvivorID)
		assert.Equal(t, "Same", pair.PrimaryTitle)
	})

	t.Run("manual album merge keeps target as survivor and title", func(t *testing.T) {
		mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		from := makeRelease(300, "From Title", []int32{1}, &mbid, withListenCount(tracksWithPrefix(3000, "A", "B"), 100, 100)...)
		to := makeRelease(400, "To Title", []int32{1}, nil, withListenCount(tracksWithPrefix(4000, "A", "B"), 500, 1)...)
		preview := albumPairPreview(from, to)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, int32(300), pair.FromReleaseID)
		assert.Equal(t, int32(400), pair.ToReleaseID)
		assert.Equal(t, int32(400), pair.SuggestedSurvivorID)
		assert.Equal(t, "To Title", pair.PrimaryTitle)
		assert.Contains(t, pair.AlternativeTitles, "From Title")
		assert.Contains(t, pair.AliasesToPreserve, "From Title")
		require.Len(t, preview.Components, 1)
		component := preview.Components[0]
		assert.Equal(t, int32(400), component.SuggestedSurvivorID)
		assert.Equal(t, "To Title", component.PrimaryTitle)
		assert.Contains(t, component.AlternativeTitles, "From Title")
	})
}

func TestPreviewListenConflictsAliasesAndRedirects(t *testing.T) {
	from := makeRelease(300, "Old Title", []int32{1}, nil,
		trackSpec{id: 10, title: "Song", aliases: []string{"Song Alias"}, listens: []int64{100, 200}},
		trackSpec{id: 11, title: "Bonus", listens: []int64{400, 500}},
	)
	from.Aliases = []string{"Old Alias"}
	to := makeRelease(400, "New Title", []int32{1}, nil,
		trackSpec{id: 20, title: "Song", listens: []int64{200, 300}},
	)
	preview := albumPairPreview(from, to)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, int64(3), pair.ListensToTransfer)
	assert.Equal(t, int64(1), pair.ListenConflicts)
	assert.True(t, hasWarningCode(pair.Warnings, duplicates.WarningListenConflicts))
	assert.Equal(t, "New Title", pair.PrimaryTitle)
	assert.Equal(t, []string{"Old Title", "Old Alias"}, pair.AliasesToPreserve)
	require.Len(t, pair.MatchedTracks, 1)
	assert.Equal(t, int32(10), pair.MatchedTracks[0].SourceTrackID)
	assert.Equal(t, int32(20), pair.MatchedTracks[0].TargetTrackID)
	require.Len(t, pair.UnmatchedSourceTracks, 1)
	assert.Equal(t, int32(11), pair.UnmatchedSourceTracks[0].ID)
	assert.NotEmpty(t, pair.Redirects)
	var foundAliasRedirect, foundMovedRedirect bool
	for _, redirect := range pair.Redirects {
		assert.Equal(t, "Old Title", redirect.SourceAlbum)
		if redirect.SourceTitle == "Song Alias" && redirect.TargetTrackID == 20 {
			foundAliasRedirect = true
		}
		if redirect.SourceTitle == "Bonus" && redirect.TargetTrackID == 11 {
			foundMovedRedirect = true
		}
	}
	assert.True(t, foundAliasRedirect)
	assert.True(t, foundMovedRedirect)
	require.Len(t, preview.Components, 1)
	assert.Equal(t, int64(1), preview.Components[0].ListenConflicts)
	assert.Equal(t, int64(3), preview.Components[0].ListensToTransfer)
	assert.Equal(t, 1, preview.Components[0].UnmatchedTrackCount)
}

func TestPreviewAlbumMergeIncludesLowConfidencePair(t *testing.T) {
	from := makeRelease(1, "Alpha", []int32{1}, nil, trackSpec{id: 10, title: "A"})
	to := makeRelease(2, "Beta", []int32{1}, nil, trackSpec{id: 20, title: "B"})
	preview := albumPairPreview(from, to)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, duplicates.TierHidden, pair.Tier)
	assert.Equal(t, 0, pair.Confidence)
	assert.False(t, pair.Preselected)
	require.Len(t, preview.Components, 1)
	assert.Equal(t, duplicates.TierHidden, preview.Components[0].Tier)
	assert.Equal(t, int32(2), preview.Components[0].SuggestedSurvivorID)
}
