package albummerge_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/albummerge"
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
	r4193 := makeAlbum(4193, titleRu, []int32{1}, nil, withListenCount(tracksWithPrefix(41930, tracksRu...), 1000, 18)...)
	r8365 := makeAlbum(8365, titleRu, []int32{1}, nil, withListenCount(tracksWithPrefix(83650, tracksRu...), 2000, 8)...)
	r8617 := makeAlbum(8617, titleEn, []int32{2}, nil, withListenCount(tracksWithPrefix(86170, tracksEn...), 3000, 78)...)

	preview := albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:           albummerge.ModeArtistMerge,
		SourceArtistID: 1,
		TargetArtistID: 2,
		Albums:         []*dbAlbum{r4193, r8365, r8617},
	})

	assert.Equal(t, albummerge.ModeArtistMerge, preview.Mode)
	assert.Equal(t, int32(1), preview.Scope.SourceArtistID)
	assert.Equal(t, int32(2), preview.Scope.TargetArtistID)
	require.Len(t, preview.Albums, 3)
	require.Len(t, preview.Pairs, 3)
	require.Len(t, preview.Components, 1)

	pairA := findPair(t, preview, 4193, 8365)
	assert.Equal(t, 100, pairA.Confidence)
	assert.Equal(t, albummerge.TierA, pairA.Tier)
	assert.True(t, pairA.Preselected)
	assert.Equal(t, albummerge.TitleMatchRaw, pairA.TitleMatch)
	assert.Equal(t, albummerge.TrackMatchExactMultitrack, pairA.TrackMatch)
	assert.Equal(t, int32(4193), pairA.SuggestedTargetID)
	assert.Equal(t, titleRu, pairA.PrimaryTitle)
	assert.Len(t, pairA.MatchedTracks, 6)
	assert.Empty(t, pairA.UnmatchedSourceTracks)
	assert.Empty(t, pairA.UnmatchedTargetTracks)

	pairB := findPair(t, preview, 4193, 8617)
	assert.Equal(t, 95, pairB.Confidence)
	assert.Equal(t, albummerge.TierB, pairB.Tier)
	assert.True(t, pairB.Preselected)
	assert.Equal(t, albummerge.TitleMatchN3, pairB.TitleMatch)
	assert.Equal(t, albummerge.TrackMatchExactMultitrack, pairB.TrackMatch)
	assert.True(t, hasWarningCode(pairB.Warnings, albummerge.WarningTransliteration))
	assert.Equal(t, int32(8617), pairB.SuggestedTargetID)
	assert.Equal(t, titleEn, pairB.PrimaryTitle)
	assert.Len(t, pairB.MatchedTracks, 6)
	assert.Equal(t, int64(18), pairB.ListensToTransfer)
	assert.Zero(t, pairB.ListenConflicts)

	pairC := findPair(t, preview, 8365, 8617)
	assert.Equal(t, 95, pairC.Confidence)
	assert.Equal(t, albummerge.TierB, pairC.Tier)
	assert.True(t, pairC.Preselected)
	assert.Equal(t, albummerge.TitleMatchN3, pairC.TitleMatch)
	assert.Equal(t, albummerge.TrackMatchExactMultitrack, pairC.TrackMatch)
	assert.Equal(t, int32(8617), pairC.SuggestedTargetID)
	assert.Len(t, pairC.MatchedTracks, 6)
	assert.Equal(t, int64(8), pairC.ListensToTransfer)

	component := preview.Components[0]
	assert.Equal(t, []int32{4193, 8365, 8617}, component.AlbumIDs)
	assert.Equal(t, int32(8617), component.SuggestedTargetID)
	assert.Equal(t, titleEn, component.PrimaryTitle)
	assert.Contains(t, component.AlternativeTitles, titleRu)
	assert.Equal(t, 95, component.Confidence)
	assert.Equal(t, albummerge.TierB, component.Tier)
	assert.True(t, component.Preselected)
	require.Len(t, component.Merges, 2)
	assert.Equal(t, int64(26), component.ListensToTransfer)
	assert.Zero(t, component.ListenConflicts)
	assert.Zero(t, component.UnmatchedTrackCount)
	assert.True(t, hasWarningCode(component.Warnings, albummerge.WarningTransliteration))
	for _, merge := range component.Merges {
		assert.Equal(t, int32(8617), merge.TargetAlbumID)
		assert.Len(t, merge.MatchedTracks, 6)
	}

	album4193, ok := albumByID(preview, 4193)
	require.True(t, ok)
	assert.Equal(t, titleRu, album4193.Title)
	assert.Equal(t, int64(18), album4193.ListenCount)
	require.Len(t, album4193.Tracks, 6)
	album8617, ok := albumByID(preview, 8617)
	require.True(t, ok)
	assert.Equal(t, int64(78), album8617.ListenCount)
}

func TestPreviewRepeatedTrack4473(t *testing.T) {
	r4473 := makeAlbum(4473, "Грустная девчонка с глазами как у собаки", []int32{1}, nil,
		trackSpec{id: 10, title: "Буду твоим пёсиком", listens: []int64{1, 2}},
		trackSpec{id: 11, title: "Буду твоим песиком", listens: []int64{3}},
		trackSpec{id: 12, title: "Райские цветы"},
		trackSpec{id: 13, title: "Гласс"},
		trackSpec{id: 14, title: "Значит дружба"},
	)
	r8648 := makeAlbum(8648, "Grustnaja devchonka s glazami kak u sobaki", []int32{1}, nil,
		trackSpec{id: 20, title: "Budu tvoim pesikom"},
		trackSpec{id: 21, title: "Rajskie cvety"},
		trackSpec{id: 22, title: "Glass"},
		trackSpec{id: 23, title: "Znachit druzhba"},
	)
	preview := albumPairPreview(r4473, r8648)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, 69, pair.Confidence)
	assert.Equal(t, albummerge.TierC, pair.Tier)
	assert.False(t, pair.Preselected)
	assert.Equal(t, albummerge.TitleMatchN3, pair.TitleMatch)
	assert.Equal(t, albummerge.TrackMatchContainment, pair.TrackMatch)
	assert.Equal(t, int32(8648), pair.SuggestedTargetID)
	require.Len(t, pair.MatchedTracks, 5)
	assert.Empty(t, pair.UnmatchedSourceTracks)
	assert.Empty(t, pair.UnmatchedTargetTracks)
	repeatedTargetCounts := make(map[int32]int)
	for _, matched := range pair.MatchedTracks {
		if matched.SourceTrackID == 10 || matched.SourceTrackID == 11 {
			repeatedTargetCounts[matched.TargetTrackID]++
		}
	}
	assert.Equal(t, map[int32]int{20: 2}, repeatedTargetCounts)
	assert.Equal(t, int64(3), pair.ListensToTransfer)
	assert.Zero(t, pair.ListenConflicts)

	require.Len(t, preview.Components, 1)
	component := preview.Components[0]
	assert.Equal(t, int32(8648), component.SuggestedTargetID)
	assert.Zero(t, component.UnmatchedTrackCount)
	require.Len(t, component.Merges, 1)
	merge := component.Merges[0]
	assert.Equal(t, int32(4473), merge.SourceAlbumID)
	assert.Equal(t, int32(8648), merge.TargetAlbumID)
	assert.Len(t, merge.MatchedTracks, 5)
	assert.Empty(t, merge.UnmatchedSourceTracks)
	assert.Equal(t, int64(3), merge.ListensToTransfer)
}

func TestPreviewDisjointGroup5707(t *testing.T) {
	r5707 := singleTrackAlbum(5707, "8 способов как бросить...", "Супермаркет", 0)
	r6938 := singleTrackAlbum(6938, "8 способов как бросить...", "Любимая песня твоей сестры", 0)
	r7637 := makeAlbum(7637, "8 способов как бросить...", []int32{2}, nil,
		trackSpec{id: 763700, title: "Lin Ansty"},
	)
	preview := albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:           albummerge.ModeArtistMerge,
		SourceArtistID: 1,
		TargetArtistID: 2,
		Albums:         []*dbAlbum{r5707, r6938, r7637},
	})
	require.Len(t, preview.Pairs, 3)
	for _, pair := range preview.Pairs {
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, albummerge.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.Equal(t, albummerge.TrackMatchDisjoint, pair.TrackMatch)
		assert.Empty(t, pair.MatchedTracks)
	}
	assert.Empty(t, preview.Components)
}

func TestPreviewMBIDConflictAndMultiArtist(t *testing.T) {
	t.Run("different mbid component is not preselected", func(t *testing.T) {
		mbid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		mbid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
		r3224 := makeAlbum(3224, "The Downward Spiral (Deluxe Edition)", []int32{1}, &mbid1,
			withListenCount(tracksWithPrefix(32240, "A", "B"), 100, 2)...)
		r6710 := makeAlbum(6710, "The Downward Spiral", []int32{2}, &mbid2,
			withListenCount(tracksWithPrefix(67100, "A", "B"), 200, 6)...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{r3224, r6710},
		})
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, 93, pair.Confidence)
		assert.Equal(t, albummerge.TierB, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentMBID))
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningEdition))
		assert.Equal(t, int32(6710), pair.SuggestedTargetID)
		assert.Equal(t, "The Downward Spiral", pair.PrimaryTitle)
		require.Len(t, preview.Components, 1)
		assert.False(t, preview.Components[0].Preselected)
		assert.True(t, hasWarningCode(preview.Components[0].Warnings, albummerge.WarningDifferentMBID))
	})

	t.Run("multi artist different sets not preselected", func(t *testing.T) {
		r241 := makeAlbum(241, "D&G", []int32{1, 2, 3}, nil,
			tracksWithPrefix(2410, "A", "B", "C")...)
		r1606 := makeAlbum(1606, "D&G", []int32{3}, nil,
			tracksWithPrefix(16060, "X", "Y")...)
		preview := albumPairPreview(r241, r1606)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, 25, pair.Confidence)
		assert.Equal(t, albummerge.TierD, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningMultiArtist))
	})

	t.Run("artist merge maps source artist to target when comparing sets", func(t *testing.T) {
		r1 := makeAlbum(1, "Same", []int32{1, 3}, nil, tracksWithPrefix(10, "A", "B")...)
		r2 := makeAlbum(2, "Same", []int32{2, 3}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{r1, r2},
		})
		require.Len(t, preview.Pairs, 1)
		assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningMultiArtist))
		assert.True(t, preview.Pairs[0].Preselected)
	})
}

func TestPreviewTargetAndPrimaryTitlePriority(t *testing.T) {
	t.Run("mbid beats listens", func(t *testing.T) {
		mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		source := makeAlbum(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 100)...)
		target := makeAlbum(200, "Target Title", []int32{2}, &mbid, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 1)...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{source, target},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(200), pair.SuggestedTargetID)
		assert.Equal(t, "Target Title", pair.PrimaryTitle)
	})

	t.Run("listens beat target side and primary title still follows target", func(t *testing.T) {
		source := makeAlbum(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 50)...)
		target := makeAlbum(200, "Target Title", []int32{2}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 5)...)
		source.MusicBrainzID = nil
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{source, target},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(100), pair.SuggestedTargetID)
		assert.Equal(t, int32(100), pair.TargetAlbumID)
		assert.Equal(t, int32(200), pair.SourceAlbumID)
		assert.Equal(t, "Target Title", pair.PrimaryTitle)
		assert.Contains(t, pair.AlternativeTitles, "Source Title")
		assert.Contains(t, pair.AliasesToPreserve, "Source Title")
		require.Len(t, preview.Components, 1)
		component := preview.Components[0]
		assert.Equal(t, int32(100), component.SuggestedTargetID)
		assert.Equal(t, "Target Title", component.PrimaryTitle)
		assert.Contains(t, component.AlternativeTitles, "Source Title")
	})

	t.Run("target side beats smaller id", func(t *testing.T) {
		source := makeAlbum(100, "Source Title", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 10)...)
		target := makeAlbum(200, "Target Title", []int32{2}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 10)...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{source, target},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(200), pair.SuggestedTargetID)
	})

	t.Run("smaller id within same side", func(t *testing.T) {
		a := makeAlbum(100, "Same", []int32{1}, nil, withListenCount(tracksWithPrefix(1000, "A", "B"), 100, 10)...)
		b := makeAlbum(200, "Same", []int32{1}, nil, withListenCount(tracksWithPrefix(2000, "A", "B"), 500, 10)...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{a, b},
		})
		pair := findPair(t, preview, 100, 200)
		assert.Equal(t, int32(100), pair.SuggestedTargetID)
		assert.Equal(t, "Same", pair.PrimaryTitle)
	})

	t.Run("manual album merge keeps the target album and title", func(t *testing.T) {
		mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
		source := makeAlbum(300, "From Title", []int32{1}, &mbid, withListenCount(tracksWithPrefix(3000, "A", "B"), 100, 100)...)
		target := makeAlbum(400, "To Title", []int32{1}, nil, withListenCount(tracksWithPrefix(4000, "A", "B"), 500, 1)...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, int32(300), pair.SourceAlbumID)
		assert.Equal(t, int32(400), pair.TargetAlbumID)
		assert.Equal(t, int32(400), pair.SuggestedTargetID)
		assert.Equal(t, "To Title", pair.PrimaryTitle)
		assert.Contains(t, pair.AlternativeTitles, "From Title")
		assert.Contains(t, pair.AliasesToPreserve, "From Title")
		require.Len(t, preview.Components, 1)
		component := preview.Components[0]
		assert.Equal(t, int32(400), component.SuggestedTargetID)
		assert.Equal(t, "To Title", component.PrimaryTitle)
		assert.Contains(t, component.AlternativeTitles, "From Title")
	})
}

func TestPreviewListenConflictsAliasesAndRedirects(t *testing.T) {
	source := makeAlbum(300, "Old Title", []int32{1}, nil,
		trackSpec{id: 10, title: "Song", aliases: []string{"Song Alias"}, listens: []int64{100, 200}},
		trackSpec{id: 11, title: "Bonus", listens: []int64{400, 500}},
	)
	source.Aliases = []string{"Old Alias"}
	target := makeAlbum(400, "New Title", []int32{1}, nil,
		trackSpec{id: 20, title: "Song", listens: []int64{200, 300}},
	)
	preview := albumPairPreview(source, target)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, int64(3), pair.ListensToTransfer)
	assert.Equal(t, int64(1), pair.ListenConflicts)
	assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningListenConflicts))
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
		assert.Equal(t, "old title", redirect.SourceAlbum)
		assert.Equal(t, "Old Title", redirect.DisplayAlbum)
		if redirect.SourceTitle == "song alias" && redirect.DisplayTitle == "Song Alias" && redirect.TargetTrackID == 20 {
			foundAliasRedirect = true
		}
		if redirect.SourceTitle == "bonus" && redirect.DisplayTitle == "Bonus" && redirect.TargetTrackID == 11 {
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
	source := makeAlbum(1, "Alpha", []int32{1}, nil, trackSpec{id: 10, title: "A"})
	target := makeAlbum(2, "Beta", []int32{1}, nil, trackSpec{id: 20, title: "B"})
	preview := albumPairPreview(source, target)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	assert.Equal(t, albummerge.TierHidden, pair.Tier)
	assert.Equal(t, 0, pair.Confidence)
	assert.False(t, pair.Preselected)
	require.Len(t, preview.Components, 1)
	assert.Equal(t, albummerge.TierHidden, preview.Components[0].Tier)
	assert.Equal(t, int32(2), preview.Components[0].SuggestedTargetID)
}

func TestPreviewTransitiveComponentConsistency(t *testing.T) {
	mbidA := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	mbidC := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	first := makeAlbum(1, "Same", []int32{1}, nil,
		trackSpec{id: 10, title: "Track A", mbid: &mbidA},
		trackSpec{id: 11, title: "Track B", mbid: &mbidA},
	)
	middle := makeAlbum(2, "Same", []int32{1}, nil,
		trackSpec{id: 20, title: "Track A"},
		trackSpec{id: 21, title: "Track B"},
	)
	last := makeAlbum(3, "Same", []int32{1}, nil,
		trackSpec{id: 30, title: "Track A", mbid: &mbidC},
		trackSpec{id: 31, title: "Track B", mbid: &mbidC},
	)
	preview := albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:           albummerge.ModeArtistMerge,
		SourceArtistID: 1,
		TargetArtistID: 2,
		Albums:         []*dbAlbum{first, middle, last},
	})
	require.Len(t, preview.Pairs, 3)
	require.Len(t, preview.Components, 1)

	pairAB := findPair(t, preview, 1, 2)
	assert.Equal(t, albummerge.TierA, pairAB.Tier)
	assert.True(t, pairAB.Preselected)
	pairBC := findPair(t, preview, 2, 3)
	assert.Equal(t, albummerge.TierA, pairBC.Tier)
	assert.True(t, pairBC.Preselected)
	pairAC := findPair(t, preview, 1, 3)
	assert.Equal(t, albummerge.TierD, pairAC.Tier)
	assert.False(t, pairAC.Preselected)
	assert.True(t, hasWarningCode(pairAC.Warnings, albummerge.WarningDifferentTrackMBID))

	component := preview.Components[0]
	assert.Equal(t, []int32{1, 2, 3}, component.AlbumIDs)
	assert.Equal(t, int32(1), component.SuggestedTargetID)
	assert.False(t, component.Preselected)
	assert.True(t, hasWarningCode(component.Warnings, albummerge.WarningTransitiveMerge))
	require.Len(t, component.Merges, 2)
	memberSet := make(map[int32]struct{}, len(component.AlbumIDs))
	for _, id := range component.AlbumIDs {
		memberSet[id] = struct{}{}
	}
	for _, pair := range preview.Pairs {
		if !pair.Preselected {
			continue
		}
		_, sourceIn := memberSet[pair.SourceAlbumID]
		_, targetIn := memberSet[pair.TargetAlbumID]
		assert.True(t, sourceIn && targetIn, "preselected pair %d<->%d is split across components", pair.SourceAlbumID, pair.TargetAlbumID)
	}
}

func TestPreviewRedirectsCollapseByNormalizedSourceKey(t *testing.T) {
	source := makeAlbum(300, "Album", []int32{1}, nil,
		trackSpec{id: 10, title: "Song", aliases: []string{" Song "}},
	)
	target := makeAlbum(400, "Album", []int32{1}, nil,
		trackSpec{id: 20, title: "Song"},
	)
	preview := albumPairPreview(source, target)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	require.Len(t, pair.MatchedTracks, 1)

	var redirects []albummerge.RedirectPreview
	for _, redirect := range pair.Redirects {
		if redirect.SourceTitle == "song" {
			redirects = append(redirects, redirect)
		}
	}
	require.Len(t, redirects, 1)
	assert.Equal(t, "album", redirects[0].SourceAlbum)
	assert.Equal(t, "song", redirects[0].SourceTitle)
	assert.Equal(t, "Song", redirects[0].DisplayTitle)
	assert.Equal(t, "Album", redirects[0].DisplayAlbum)
	assert.Equal(t, int32(20), redirects[0].TargetTrackID)
}

func TestPreviewRedirectsCollapseDifferentTargetsAfterNormalization(t *testing.T) {
	source := makeAlbum(300, "Album", []int32{1}, nil,
		trackSpec{id: 10, title: "Song"},
		trackSpec{id: 11, title: " song "},
	)
	target := makeAlbum(400, "Album", []int32{1}, nil,
		trackSpec{id: 20, title: "Song"},
		trackSpec{id: 21, title: "song"},
	)
	preview := albumPairPreview(source, target)
	require.Len(t, preview.Pairs, 1)
	pair := preview.Pairs[0]
	var redirects []albummerge.RedirectPreview
	for _, redirect := range pair.Redirects {
		if redirect.SourceTitle == "song" {
			redirects = append(redirects, redirect)
		}
	}
	require.Len(t, redirects, 1)
	assert.Equal(t, "Song", redirects[0].DisplayTitle)
	assert.Equal(t, int32(20), redirects[0].TargetTrackID)
}
