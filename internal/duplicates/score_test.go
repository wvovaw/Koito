package duplicates_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/duplicates"
)

func TestPairScoringLevels(t *testing.T) {
	mbid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	mbid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	tests := []struct {
		name            string
		from            func() *dbRelease
		to              func() *dbRelease
		wantConfidence  int
		wantTier        duplicates.Tier
		wantPreselected bool
		wantTitleMatch  duplicates.TitleMatchKind
		wantTrackMatch  duplicates.TrackMatchKind
		wantWarnings    []duplicates.WarningCode
	}{
		{
			name: "exact multitrack raw title",
			from: func() *dbRelease {
				return makeRelease(1, "Наука", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Наука", []int32{1}, nil, tracksWithPrefix(20, "Трек 1", "Трек 2")...)
			},
			wantConfidence:  100,
			wantTier:        duplicates.TierA,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
		},
		{
			name: "exact single raw title",
			from: func() *dbRelease {
				return singleTrackRelease(1, "#HABIBATI", "#HABIBATI", 0)
			},
			to: func() *dbRelease {
				return singleTrackRelease(2, "#HABIBATI", "#HABIBATI", 0)
			},
			wantConfidence:  96,
			wantTier:        duplicates.TierA,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchExactSingle,
		},
		{
			name: "exact single n1 title",
			from: func() *dbRelease {
				return singleTrackRelease(1, "Контракт", "Контракт", 0)
			},
			to: func() *dbRelease {
				return singleTrackRelease(2, "КОНТРАКТ", "Контракт", 0)
			},
			wantConfidence:  95,
			wantTier:        duplicates.TierB,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchN1,
			wantTrackMatch:  duplicates.TrackMatchExactSingle,
		},
		{
			name: "exact single transliterated title stays partial",
			from: func() *dbRelease {
				return singleTrackRelease(1, "Контракт", "Контракт", 0)
			},
			to: func() *dbRelease {
				return singleTrackRelease(2, "Kontrakt", "Kontrakt", 0)
			},
			wantConfidence:  52,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchN3,
			wantTrackMatch:  duplicates.TrackMatchExactSingle,
			wantWarnings:    []duplicates.WarningCode{duplicates.WarningTransliteration},
		},
		{
			name: "containment of multitrack",
			from: func() *dbRelease {
				return makeRelease(1, "45", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2", "Трек 3")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "45", []int32{1}, nil, tracksWithPrefix(20, "Трек 1", "Трек 2", "Трек 3", "Трек 4", "Трек 5")...)
			},
			wantConfidence:  74,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchContainment,
		},
		{
			name: "single subset with same title bumped to partial",
			from: func() *dbRelease {
				return makeRelease(1, "Знак Огня", []int32{1}, nil, tracksWithPrefix(10, "Трек 1", "Трек 2")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Знак Огня", []int32{1}, nil, tracksWithPrefix(20, "Трек 1")...)
			},
			wantConfidence:  50,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchSingleSubset,
		},
		{
			name: "jaccard overlap",
			from: func() *dbRelease {
				return makeRelease(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "B", "C", "E", "F")...)
			},
			wantConfidence:  57,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchJaccard,
		},
		{
			name: "partial overlap",
			from: func() *dbRelease {
				return makeRelease(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "B", "E", "F", "G")...)
			},
			wantConfidence:  50,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchPartialOverlap,
		},
		{
			name: "small overlap with same title bumped to partial",
			from: func() *dbRelease {
				return makeRelease(1, "Album", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Album", []int32{1}, nil, tracksWithPrefix(20, "A", "E", "F", "G", "H", "I")...)
			},
			wantConfidence:  50,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchSmallOverlap,
		},
		{
			name: "same title disjoint tracks is disputed",
			from: func() *dbRelease {
				return singleTrackRelease(1, "D&G", "Track A", 0)
			},
			to: func() *dbRelease {
				return singleTrackRelease(2, "D&G", "Track B", 0)
			},
			wantConfidence:  25,
			wantTier:        duplicates.TierD,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchDisjoint,
		},
		{
			name: "same n1 title partial overlap bumped to 50",
			from: func() *dbRelease {
				return makeRelease(1, "Время N", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Время N", []int32{1}, nil, tracksWithPrefix(20, "A", "C")...)
			},
			wantConfidence:  50,
			wantTier:        duplicates.TierC,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchPartialOverlap,
		},
		{
			name: "transliterated multitrack is tier B with checkbox",
			from: func() *dbRelease {
				return makeRelease(1, "Грустная девчонка", []int32{1}, nil, tracksWithPrefix(10, "Буду твоим пёсиком", "Все хотят меня поцеловать")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Grustnaja devchonka", []int32{1}, nil, tracksWithPrefix(20, "Budu tvoim pesikom", "Vse khotjat menja potselovat'")...)
			},
			wantConfidence:  95,
			wantTier:        duplicates.TierB,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchN3,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
			wantWarnings:    []duplicates.WarningCode{duplicates.WarningTransliteration},
		},
		{
			name: "deluxe edition multitrack is tier B with checkbox",
			from: func() *dbRelease {
				return makeRelease(1, "ЧБ (Deluxe Version)", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "ЧБ", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        duplicates.TierB,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchBase,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
			wantWarnings:    []duplicates.WarningCode{duplicates.WarningEdition},
		},
		{
			name: "different mbid caps tier at B and disables preselection",
			from: func() *dbRelease {
				return makeRelease(1, "Same", []int32{1}, &mbid1, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Same", []int32{1}, &mbid2, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  95,
			wantTier:        duplicates.TierB,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
			wantWarnings:    []duplicates.WarningCode{duplicates.WarningDifferentMBID},
		},
		{
			name: "multi artist mismatch warns and disables preselection",
			from: func() *dbRelease {
				return makeRelease(1, "Same", []int32{1, 2}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Same", []int32{2}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  100,
			wantTier:        duplicates.TierA,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchRaw,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
			wantWarnings:    []duplicates.WarningCode{duplicates.WarningMultiArtist},
		},
		{
			name: "fuzzy high matches part synonyms with track overlap",
			from: func() *dbRelease {
				return makeRelease(1, "Song Part 1", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Song Pt. 1", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  93,
			wantTier:        duplicates.TierB,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchFuzzyHi,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy mid matches similar titles with track overlap",
			from: func() *dbRelease {
				return makeRelease(1, "Alpha Beta Gamma", []int32{1}, nil, tracksWithPrefix(10, "A", "B")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Alpha Beta Delta", []int32{1}, nil, tracksWithPrefix(20, "A", "B")...)
			},
			wantConfidence:  90,
			wantTier:        duplicates.TierB,
			wantPreselected: true,
			wantTitleMatch:  duplicates.TitleMatchFuzzyMid,
			wantTrackMatch:  duplicates.TrackMatchExactMultitrack,
		},
		{
			name: "fuzzy title without track overlap does not match",
			from: func() *dbRelease {
				return makeRelease(1, "Song Part 1", []int32{1}, nil, tracksWithPrefix(10, "A")...)
			},
			to: func() *dbRelease {
				return makeRelease(2, "Song Pt. 1", []int32{1}, nil, tracksWithPrefix(20, "B")...)
			},
			wantConfidence:  0,
			wantTier:        duplicates.TierHidden,
			wantPreselected: false,
			wantTitleMatch:  duplicates.TitleMatchNone,
			wantTrackMatch:  duplicates.TrackMatchDisjoint,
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
			from := makeRelease(1, "Alpha", []int32{1}, nil,
				trackSpec{id: 10, title: "Track A", duration: tc.fromDur},
				trackSpec{id: 11, title: "Track B", duration: 180},
			)
			to := makeRelease(2, "Beta", []int32{1}, nil,
				trackSpec{id: 20, title: "Track A", duration: tc.toDur},
				trackSpec{id: 21, title: "Track B", duration: 180},
			)
			preview := albumPairPreview(from, to)
			require.Len(t, preview.Pairs, 1)
			pair := preview.Pairs[0]
			assert.Equal(t, duplicates.TrackMatchExactMultitrack, pair.TrackMatch)
			assert.InDelta(t, tc.wantScore/100.0, pair.TrackScore, 0.0001)
			assert.Equal(t, int(tc.wantScore), pair.Confidence)
		})
	}
}

func TestEmptyAndSymbolicTitlesAreGuarded(t *testing.T) {
	t.Run("empty titles hidden in artist scope", func(t *testing.T) {
		a := makeRelease(1, "   ", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeRelease(2, "   ", []int32{2}, nil, trackSpec{id: 20, title: "B"})
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{a, b},
		})
		assert.Empty(t, preview.Pairs)
		assert.Empty(t, preview.Components)
	})

	t.Run("apostrophe only title has no title match", func(t *testing.T) {
		a := makeRelease(1, "'''", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeRelease(2, "'''", []int32{1}, nil, trackSpec{id: 20, title: "B"})
		preview := albumPairPreview(a, b)
		require.Len(t, preview.Pairs, 1)
		assert.Equal(t, duplicates.TitleMatchNone, preview.Pairs[0].TitleMatch)
		assert.Equal(t, duplicates.TierHidden, preview.Pairs[0].Tier)
	})

	t.Run("symbol titles do not collapse to equal keys", func(t *testing.T) {
		a := makeRelease(1, "[]}[[}}}[]", []int32{1}, nil, trackSpec{id: 10, title: "A"})
		b := makeRelease(2, "⿻⿻…", []int32{2}, nil, trackSpec{id: 20, title: "B"})
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{a, b},
		})
		assert.Empty(t, preview.Pairs)
	})

	t.Run("small overlap with unrelated title stays hidden in artist scope", func(t *testing.T) {
		a := makeRelease(1, "Alpha", []int32{1}, nil, tracksWithPrefix(10, "A", "B", "C", "D")...)
		b := makeRelease(2, "Beta", []int32{2}, nil, tracksWithPrefix(20, "A", "E", "F", "G", "H", "I")...)
		preview := duplicates.BuildPreview(duplicates.PreviewOptions{
			Mode:         duplicates.ModeArtistMerge,
			FromArtistID: 1,
			ToArtistID:   2,
			Releases:     []*dbRelease{a, b},
		})
		assert.Empty(t, preview.Pairs)
	})
}
