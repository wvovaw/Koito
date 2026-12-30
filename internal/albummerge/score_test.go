package albummerge_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/albummerge"
)

func TestPairScoringLevels(t *testing.T) {
	mbid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	mbid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	tests := []struct {
		name            string
		from            func() *dbAlbum
		to              func() *dbAlbum
		wantConfidence  int
		wantTier        albummerge.Tier
		wantPreselected bool
		wantTitleMatch  albummerge.TitleMatchKind
		wantTrackMatch  albummerge.TrackMatchKind
		wantWarnings    []albummerge.WarningCode
	}{
		{
			name: "exact multitrack raw title",
			from: func() *dbAlbum {
				return makeAlbum(1, "Наука", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Наука", []int32{1}, nil, tracksWithPrefix(20, "Трек 1", "Трек 2")...)
			},
			wantConfidence:  100,
			wantTier:        albummerge.TierA,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "exact single raw title",
			from: func() *dbAlbum {
				return singleTrackAlbum(1, "#HABIBATI", "#HABIBATI", 0)
			},
			to: func() *dbAlbum {
				return singleTrackAlbum(2, "#HABIBATI", "#HABIBATI", 0)
			},
			wantConfidence:  96,
			wantTier:        albummerge.TierA,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchExactSingle,
		},
		{
			name: "exact single n1 title",
			from: func() *dbAlbum {
				return singleTrackAlbum(1, "Контракт", "Контракт", 0)
			},
			to: func() *dbAlbum {
				return singleTrackAlbum(2, "КОНТРАКТ", "Контракт", 0)
			},
			wantConfidence:  95,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchN1,
			wantTrackMatch:  albummerge.TrackMatchExactSingle,
		},
		{
			name: "exact single transliterated title stays partial",
			from: func() *dbAlbum {
				return singleTrackAlbum(1, "Контракт", "Контракт", 0)
			},
			to: func() *dbAlbum {
				return singleTrackAlbum(2, "Kontrakt", "Kontrakt", 0)
			},
			wantConfidence:  52,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchN3,
			wantTrackMatch:  albummerge.TrackMatchExactSingle,
			wantWarnings:    []albummerge.WarningCode{albummerge.WarningTransliteration},
		},
		{
			name: "containment of multitrack",
			from: func() *dbAlbum {
				return makeAlbum(1, "45", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2", "Трек 3")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "45", []int32{1}, nil, tracksWithPrefix(20, "Трек 1", "Трек 2", "Трек 3", "Трек 4", "Трек 5")...)
			},
			wantConfidence:  74,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchContainment,
		},
		{
			name: "single subset with same title bumped to partial",
			from: func() *dbAlbum {
				return makeAlbum(1, "Знак Огня", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Знак Огня", []int32{1}, nil, tracksWithPrefix(20, "Трек 1")...)
			},
			wantConfidence:  50,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchSingleSubset,
		},
		{
			name: "jaccard overlap",
			from: func() *dbAlbum {
				return makeAlbum(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "B", "C", "E", "F")...)
			},
			wantConfidence:  57,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchJaccard,
		},
		{
			name: "partial overlap",
			from: func() *dbAlbum {
				return makeAlbum(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "B", "E", "F", "G")...)
			},
			wantConfidence:  50,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchPartialOverlap,
		},
		{
			name: "small overlap with same title bumped to partial",
			from: func() *dbAlbum {
				return makeAlbum(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "E", "F", "G", "H", "I")...)
			},
			wantConfidence:  50,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchSmallOverlap,
		},
		{
			name: "same title disjoint tracks is disputed",
			from: func() *dbAlbum {
				return singleTrackAlbum(1, "D&G", "Track A", 0)
			},
			to: func() *dbAlbum {
				return singleTrackAlbum(2, "D&G", "Track B", 0)
			},
			wantConfidence:  25,
			wantTier:        albummerge.TierD,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchDisjoint,
		},
		{
			name: "same n1 title partial overlap bumped to 50",
			from: func() *dbAlbum {
				return makeAlbum(1, "Время N", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "  время   n ", []int32{1}, nil, tracksWithPrefix(20, "A", "C")...)
			},
			wantConfidence:  50,
			wantTier:        albummerge.TierC,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchN1,
			wantTrackMatch:  albummerge.TrackMatchPartialOverlap,
		},
		{
			name: "exact single with different titles stays disputed",
			from: func() *dbAlbum {
				return singleTrackAlbum(1, "Alpha", "Same Song", 0)
			},
			to: func() *dbAlbum {
				return singleTrackAlbum(2, "Beta", "Same Song", 0)
			},
			wantConfidence:  45,
			wantTier:        albummerge.TierD,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchNone,
			wantTrackMatch:  albummerge.TrackMatchExactSingle,
		},
		{
			name: "exact multitrack single key multiset",
			from: func() *dbAlbum {
				return makeAlbum(1, "Alpha", []int32{1}, nil,
					trackSpec{id: 10, title: "Same Song"},
					trackSpec{id: 11, title: "Same Song"},
				)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Beta", []int32{1}, nil,
					trackSpec{id: 20, title: "Same Song"},
					trackSpec{id: 21, title: "Same Song"},
				)
			},
			wantConfidence:  88,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchNone,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "transliterated multitrack is tier B with checkbox",
			from: func() *dbAlbum {
				return makeAlbum(1, "Грустная девчонка", []int32{1}, nil, tracksWithPrefix(10, "Буду твоим пёсиком", "Все хотят меня поцеловать")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Grustnaja devchonka", []int32{1}, nil, tracksWithPrefix(20, "Budu tvoim pesikom", "Vse khotjat menja potselovat'")...)
			},
			wantConfidence:  95,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchN3,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
			wantWarnings:    []albummerge.WarningCode{albummerge.WarningTransliteration},
		},
		{
			name: "deluxe edition multitrack is tier B with checkbox",
			from: func() *dbAlbum {
				return makeAlbum(1, "ЧБ (Deluxe Version)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "ЧБ", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchBase,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
			wantWarnings:    []albummerge.WarningCode{albummerge.WarningEdition},
		},
		{
			name: "different mbid caps tier at B and disables preselection",
			from: func() *dbAlbum {
				return makeAlbum(1, "Same", []int32{1}, &mbid1, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Same", []int32{1}, &mbid2, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  95,
			wantTier:        albummerge.TierB,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
			wantWarnings:    []albummerge.WarningCode{albummerge.WarningDifferentMBID},
		},
		{
			name: "multi artist mismatch warns and disables preselection",
			from: func() *dbAlbum {
				return makeAlbum(1, "Same", []int32{1, 2}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Same", []int32{2}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  100,
			wantTier:        albummerge.TierA,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchRaw,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
			wantWarnings:    []albummerge.WarningCode{albummerge.WarningMultiArtist},
		},
		{
			name: "fuzzy high matches part synonyms with track overlap",
			from: func() *dbAlbum {
				return makeAlbum(1, "Song Part 1", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Song Pt. 1", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchFuzzyHi,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy high sequence matcher boundary",
			from: func() *dbAlbum {
				return makeAlbum(1, "GOD", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Gold", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchFuzzyHi,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy uses sequence matcher not lcs",
			from: func() *dbAlbum {
				return makeAlbum(1, "aaaaaa", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "aabaaa", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  88,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchNone,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy high transliterated part synonyms",
			from: func() *dbAlbum {
				return makeAlbum(1, "Песня Часть 1", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Песня Pt. 1", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchFuzzyHi,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy high bracket part synonyms",
			from: func() *dbAlbum {
				return makeAlbum(1, "ОЧЕНЬ СТРАШНАЯ МОЛЛИ 3 (Часть 1)", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "OCHEN' STRASHNAJA MOLLI 3 (Pt. 1)", []int32{1}, nil, tracksWithPrefix(20, "A", "B", "C")...)
			},
			wantConfidence:  93,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchFuzzyHi,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy mid matches similar titles with track overlap",
			from: func() *dbAlbum {
				return makeAlbum(1, "Alpha Beta Gamma", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Alpha Beta Delta", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  90,
			wantTier:        albummerge.TierB,
			wantPreselected: true,
			wantTitleMatch:  albummerge.TitleMatchFuzzyMid,
			wantTrackMatch:  albummerge.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy title without track overlap does not match",
			from: func() *dbAlbum {
				return makeAlbum(1, "Song Part 1", []int32{1}, nil, tracksWithPrefix(10, "A")...)
			},
			to: func() *dbAlbum {
				return makeAlbum(2, "Song Pt. 1", []int32{1}, nil, tracksWithPrefix(20, "B")...)
			},
			wantConfidence:  0,
			wantTier:        albummerge.TierHidden,
			wantPreselected: false,
			wantTitleMatch:  albummerge.TitleMatchNone,
			wantTrackMatch:  albummerge.TrackMatchDisjoint,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			preview := albumPairPreview(tc.from(), tc.to())
			require.Len(t, preview.Pairs, 1)
			pair := preview.Pairs[0]
			assert.Equal(t, tc.wantConfidence, pair.Confidence)
			assert.Equal(t, tc.wantTier, pair.Tier)
			assert.Equal(t, tc.wantPreselected, pair.Preselected)
			assert.Equal(t, tc.wantTitleMatch, pair.TitleMatch)
			assert.Equal(t, tc.wantTrackMatch, pair.TrackMatch)
			for _, code := range tc.wantWarnings {
				assert.True(t, hasWarningCode(pair.Warnings, code), "missing warning %s in %+v", code, pair.Warnings)
			}
		})
	}
}

func TestPairDurationAdjustments(t *testing.T) {
	tests := []struct {
		name      string
		fromDur   int32
		toDur     int32
		wantScore float64
	}{
		{name: "close durations bonus", fromDur: 200, toDur: 204, wantScore: 92},
		{name: "neutral duration difference", fromDur: 200, toDur: 220, wantScore: 88},
		{name: "clear mismatch penalty", fromDur: 200, toDur: 250, wantScore: 80},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			from := makeAlbum(1, "Alpha", []int32{1}, nil,
				trackSpec{id: 10, title: "Track A", duration: tc.fromDur},
				trackSpec{id: 11, title: "Track B", duration: 180},
			)
			to := makeAlbum(2, "Beta", []int32{1}, nil,
				trackSpec{id: 20, title: "Track A", duration: tc.toDur},
				trackSpec{id: 21, title: "Track B", duration: 180},
			)
			preview := albumPairPreview(from, to)
			require.Len(t, preview.Pairs, 1)
			pair := preview.Pairs[0]
			assert.Equal(t, albummerge.TrackMatchExactMultitrack, pair.TrackMatch)
			assert.InDelta(t, tc.wantScore/100.0, pair.TrackScore, 0.0001)
			assert.Equal(t, int(tc.wantScore), pair.Confidence)
		})
	}
}

func TestEmptyAndSymbolicTitlesAreGuarded(t *testing.T) {
	t.Run("empty titles hidden in artist scope", func(t *testing.T) {
		a := makeAlbum(1, "   ", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeAlbum(2, "   ", []int32{2}, nil, trackSpec{id: 20, title: "B"})
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{a, b},
		})
		assert.Empty(t, preview.Pairs)
		assert.Empty(t, preview.Components)
	})

	t.Run("apostrophe only title has no title match", func(t *testing.T) {
		a := makeAlbum(1, "'''", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeAlbum(2, "'''", []int32{1}, nil, trackSpec{id: 20, title: "B"})
		preview := albumPairPreview(a, b)
		require.Len(t, preview.Pairs, 1)
		assert.Equal(t, albummerge.TitleMatchNone, preview.Pairs[0].TitleMatch)
		assert.Equal(t, albummerge.TierHidden, preview.Pairs[0].Tier)
	})

	t.Run("symbol titles do not collapse to equal keys", func(t *testing.T) {
		a := makeAlbum(1, "[]}[[}}}[]", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeAlbum(2, "⿻⿻…", []int32{2}, nil, trackSpec{id: 20, title: "B"})
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{a, b},
		})
		assert.Empty(t, preview.Pairs)
	})

	t.Run("small overlap with unrelated title stays hidden in artist scope", func(t *testing.T) {
		a := makeAlbum(1, "Alpha", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
		b := makeAlbum(2, "Beta", []int32{2}, nil, tracksWithPrefix(20, "A", "E", "F", "G", "H", "I")...)
		preview := albummerge.BuildPreview(albummerge.PreviewOptions{
			Mode:           albummerge.ModeArtistMerge,
			SourceArtistID: 1,
			TargetArtistID: 2,
			Albums:         []*dbAlbum{a, b},
		})
		assert.Empty(t, preview.Pairs)
	})
}

func TestTrackMBIDMatchingAndWarnings(t *testing.T) {
	mbid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	mbid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	t.Run("different mbid with matching duration matches with warning", func(t *testing.T) {
		source := makeAlbum(1, "Same", []int32{1}, nil,
			trackSpec{id: 10, title: "Song", mbid: &mbid1, duration: 200},
			trackSpec{id: 11, title: "Other", mbid: &mbid1, duration: 180},
		)
		target := makeAlbum(2, "Same", []int32{1}, nil,
			trackSpec{id: 20, title: "Song", mbid: &mbid2, duration: 202},
			trackSpec{id: 21, title: "Other", mbid: &mbid2, duration: 180},
		)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, albummerge.TrackMatchExactMultitrack, pair.TrackMatch)
		assert.Equal(t, 95, pair.Confidence)
		assert.Equal(t, albummerge.TierB, pair.Tier)
		assert.False(t, pair.Preselected)
		assert.Len(t, pair.MatchedTracks, 2)
		assert.Empty(t, pair.UnmatchedSourceTracks)
		assert.Empty(t, pair.UnmatchedTargetTracks)
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentTrackMBID))
	})

	t.Run("different mbid without duration stays unmatched with warning", func(t *testing.T) {
		source := singleTrackAlbum(1, "Same", "Song", 0)
		source.Tracks[0].MusicBrainzID = &mbid1
		target := singleTrackAlbum(2, "Same", "Song", 0)
		target.Tracks[0].MusicBrainzID = &mbid2
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Equal(t, albummerge.TrackMatchDisjoint, pair.TrackMatch)
		assert.Equal(t, albummerge.TierD, pair.Tier)
		assert.Equal(t, 25, pair.Confidence)
		assert.Empty(t, pair.MatchedTracks)
		assert.Len(t, pair.UnmatchedSourceTracks, 1)
		assert.Len(t, pair.UnmatchedTargetTracks, 1)
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentTrackMBID))
	})

	t.Run("different mbid with mismatching duration stays unmatched", func(t *testing.T) {
		source := singleTrackAlbum(1, "Same", "Song", 200)
		source.Tracks[0].MusicBrainzID = &mbid1
		target := singleTrackAlbum(2, "Same", "Song", 300)
		target.Tracks[0].MusicBrainzID = &mbid2
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Empty(t, pair.MatchedTracks)
		assert.Len(t, pair.UnmatchedSourceTracks, 1)
		assert.Len(t, pair.UnmatchedTargetTracks, 1)
		assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentTrackMBID))
	})

	t.Run("same track mbid matches without warning", func(t *testing.T) {
		source := singleTrackAlbum(1, "Same", "Song", 0)
		source.Tracks[0].MusicBrainzID = &mbid1
		target := singleTrackAlbum(2, "Same", "Song", 0)
		target.Tracks[0].MusicBrainzID = &mbid1
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.Len(t, pair.MatchedTracks, 1)
		assert.True(t, pair.Preselected)
		assert.False(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentTrackMBID))
	})
}

func TestEditionWarningsOnlyForDifferentEditions(t *testing.T) {
	t.Run("identical deluxe titles do not warn", func(t *testing.T) {
		source := makeAlbum(1, "ЧБ (Deluxe Version)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "ЧБ (Deluxe Version)", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningEdition))
	})

	t.Run("ordinary version and part words do not warn", func(t *testing.T) {
		for _, title := range []string{"Version of Me", "Part of Me", "The Version"} {
			source := makeAlbum(1, title, []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			target := makeAlbum(2, title, []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			preview := albumPairPreview(source, target)
			require.Len(t, preview.Pairs, 1)
			assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningEdition), title)
		}
	})

	t.Run("different editions warn", func(t *testing.T) {
		source := makeAlbum(1, "ЧБ (Deluxe Version)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "ЧБ", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		assert.True(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningEdition))
	})

	t.Run("same part in different languages does not warn", func(t *testing.T) {
		source := makeAlbum(1, "ЧБ (Часть 1)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "ЧБ (Pt. 1)", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningEdition))
	})

	t.Run("different parts warn", func(t *testing.T) {
		source := makeAlbum(1, "ЧБ (Pt. 1)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "ЧБ (Pt. 2)", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		assert.True(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningEdition))
	})
}

func TestProtectedEditionsBlockPreselection(t *testing.T) {
	tests := []struct {
		name   string
		source string
		target string
	}{
		{name: "live vs studio", source: "Концерт (Live)", target: "Концерт"},
		{name: "instrumental vs studio", source: "Концерт (Инструментал)", target: "Концерт"},
		{name: "acoustic vs studio", source: "Концерт (Акустика)", target: "Концерт"},
		{name: "remix vs original", source: "Song (Remix)", target: "Song"},
		{name: "part one vs part two", source: "Song (Pt. 1)", target: "Song (Pt. 2)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			source := makeAlbum(1, tc.source, []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			target := makeAlbum(2, tc.target, []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			preview := albumPairPreview(source, target)
			require.Len(t, preview.Pairs, 1)
			pair := preview.Pairs[0]
			assert.False(t, pair.Preselected)
			assert.Equal(t, albummerge.TierC, pair.Tier)
			assert.LessOrEqual(t, pair.Confidence, 79)
			assert.True(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentEdition))
		})
	}

	t.Run("same protected edition does not block", func(t *testing.T) {
		source := makeAlbum(1, "Концерт (Live)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "Концерт (Live)", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		assert.True(t, pair.Preselected)
		assert.Equal(t, albummerge.TierA, pair.Tier)
		assert.False(t, hasWarningCode(pair.Warnings, albummerge.WarningDifferentEdition))
	})
}

func TestCanonicalEditionTokenForms(t *testing.T) {
	tests := []struct {
		name   string
		source string
		target string
	}{
		{name: "instrumental adjective", source: "Концерт (инструментальная версия)", target: "Концерт (Instrumental)"},
		{name: "acoustic adjective", source: "Концерт (акустическая версия)", target: "Концерт (Acoustic)"},
		{name: "live russian borrowing", source: "Концерт (лайв)", target: "Концерт (Live)"},
		{name: "remix plural", source: "Song (ремиксы)", target: "Song (Remixes)"},
		{name: "demo russian", source: "Song (демо)", target: "Song (Demo)"},
		{name: "intro russian", source: "Song (интро)", target: "Song (Intro)"},
		{name: "part russian cases", source: "Song (Часть 2)", target: "Song (Part 2)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			source := makeAlbum(1, tc.source, []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			target := makeAlbum(2, tc.target, []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			preview := albumPairPreview(source, target)
			require.Len(t, preview.Pairs, 1)
			assert.False(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningDifferentEdition), tc.name)
		})
	}

	t.Run("different Part case still blocks", func(t *testing.T) {
		source := makeAlbum(1, "Song (первая часть)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
		target := makeAlbum(2, "Song (Part 2)", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
		preview := albumPairPreview(source, target)
		require.Len(t, preview.Pairs, 1)
		assert.True(t, hasWarningCode(preview.Pairs[0].Warnings, albummerge.WarningDifferentEdition))
		assert.False(t, preview.Pairs[0].Preselected)
	})
}
