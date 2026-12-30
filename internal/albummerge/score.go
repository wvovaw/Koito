package albummerge

import (
	"math"
	"sort"
	"strings"
)

func trackKeyCounts(album *analyzedAlbum) map[string]int {
	counts := make(map[string]int, len(album.tracks))
	for i := range album.tracks {
		key := album.tracks[i].keys.N3
		if key == "" {
			continue
		}
		counts[key]++
	}
	return counts
}

func nonEmptyKey(a, b string) bool {
	return a != "" && b != "" && a == b
}

func titleMatchFor(a, b *analyzedAlbum, trackOverlap bool) (TitleMatchKind, int) {
	if a.keys.N3 == "" || b.keys.N3 == "" {
		return TitleMatchNone, 0
	}
	if strings.TrimSpace(a.keys.Raw) != "" && a.keys.Raw == b.keys.Raw {
		return TitleMatchRaw, 12
	}
	if nonEmptyKey(a.keys.N1, b.keys.N1) {
		return TitleMatchN1, 11
	}
	if nonEmptyKey(a.keys.N2, b.keys.N2) {
		return TitleMatchN2, 10
	}
	if nonEmptyKey(a.keys.N3, b.keys.N3) {
		return TitleMatchN3, 7
	}
	if nonEmptyKey(a.keys.Base, b.keys.Base) {
		return TitleMatchBase, 5
	}
	if trackOverlap {
		tokenA := fuzzyTokenKey(a.keys.Base)
		tokenB := fuzzyTokenKey(b.keys.Base)
		if tokenA != "" && tokenA == tokenB {
			return TitleMatchFuzzyHi, 5
		}
		similarity := fuzzySimilarity(a.keys.N3, b.keys.N3)
		if similarity >= 0.85 {
			return TitleMatchFuzzyHi, 5
		}
		if similarity >= 0.65 {
			return TitleMatchFuzzyMid, 2
		}
	}
	return TitleMatchNone, 0
}

func scoreTrackMatch(a, b *analyzedAlbum, matching trackMatchResult) (TrackMatchKind, float64) {
	countsA := trackKeyCounts(a)
	countsB := trackKeyCounts(b)
	totalA, totalB := 0, 0
	for _, count := range countsA {
		totalA += count
	}
	for _, count := range countsB {
		totalB += count
	}
	inter := len(matching.pairs)
	minSize := totalA
	if totalB < minSize {
		minSize = totalB
	}
	maxSize := totalA
	if totalB > maxSize {
		maxSize = totalB
	}
	union := totalA + totalB - inter

	exactMultiset := len(countsA) == len(countsB)
	if exactMultiset {
		for key, count := range countsA {
			if countsB[key] != count {
				exactMultiset = false
				break
			}
		}
	}

	var kind TrackMatchKind
	s := 0.0
	switch {
	case inter > 0 && exactMultiset && totalA >= 2:
		kind = TrackMatchExactMultitrack
		s = 0.88
	case inter > 0 && totalA == 1 && totalB == 1:
		kind = TrackMatchExactSingle
		s = 0.45
	case inter > 0 && minSize >= 2 && float64(inter)/float64(minSize) >= 0.8:
		kind = TrackMatchContainment
		s = 0.62
	case inter > 0 && minSize == 1 && maxSize >= 2:
		kind = TrackMatchSingleSubset
		s = 0.28
	case inter > 0 && union > 0 && float64(inter)/float64(union) >= 0.5:
		kind = TrackMatchJaccard
		s = 0.45
	case inter > 0 && union > 0 && (float64(inter)/float64(union) >= 0.25 || (minSize > 0 && float64(inter)/float64(minSize) >= 0.5)):
		kind = TrackMatchPartialOverlap
		s = 0.32
	case inter > 0:
		kind = TrackMatchSmallOverlap
		s = 0.12
	default:
		kind = TrackMatchDisjoint
		s = 0
	}

	comparable := 0
	closeCount := 0
	mismatchCount := 0
	for _, pair := range matching.pairs {
		d1 := pair.source.data.Duration
		d2 := pair.target.data.Duration
		if d1 <= 0 || d2 <= 0 {
			continue
		}
		comparable++
		if durationMismatch(d1, d2) {
			mismatchCount++
			continue
		}
		if durationClose(d1, d2) {
			closeCount++
		}
	}
	if comparable > 0 {
		if mismatchCount > 0 {
			s -= 0.08
		} else if closeCount == comparable {
			s += 0.04
		}
	}
	if s < 0 {
		s = 0
	}
	return kind, s
}

func tierForConfidence(confidence int) Tier {
	switch {
	case confidence >= 96:
		return TierA
	case confidence >= 80:
		return TierB
	case confidence >= 50:
		return TierC
	case confidence >= 25:
		return TierD
	default:
		return TierHidden
	}
}

func tierRank(tier Tier) int {
	switch tier {
	case TierA:
		return 0
	case TierB:
		return 1
	case TierC:
		return 2
	case TierD:
		return 3
	default:
		return 4
	}
}

func effectiveArtistSet(album *analyzedAlbum, opts analyzedOptions) map[int32]struct{} {
	set := make(map[int32]struct{}, len(album.artistIDs))
	for id := range album.artistIDs {
		if opts.mode == ModeArtistMerge && opts.sourceArtistID != 0 && opts.targetArtistID != 0 && id == opts.sourceArtistID {
			set[opts.targetArtistID] = struct{}{}
			continue
		}
		set[id] = struct{}{}
	}
	return set
}

func sameIDSet(a, b map[int32]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for id := range a {
		if _, ok := b[id]; !ok {
			return false
		}
	}
	return true
}

func multiArtistConflict(a, b *analyzedAlbum, opts analyzedOptions) bool {
	if len(a.artistIDs) <= 1 && len(b.artistIDs) <= 1 {
		return false
	}
	return !sameIDSet(effectiveArtistSet(a, opts), effectiveArtistSet(b, opts))
}

func pairWarnings(a, b *analyzedAlbum, opts analyzedOptions, titleMatch TitleMatchKind, trackMBIDConflict bool) ([]Warning, bool, bool, bool) {
	var warnings []Warning
	mbidConflict := mbidsConflict(a.data.MusicBrainzID, b.data.MusicBrainzID)
	if mbidConflict {
		warnings = append(warnings, Warning{Code: WarningDifferentMBID, Message: "albums have different MBIDs"})
	}
	if trackMBIDConflict {
		warnings = append(warnings, Warning{Code: WarningDifferentTrackMBID, Message: "tracks with the same title have different MBIDs"})
	}
	artistConflict := multiArtistConflict(a, b, opts)
	if artistConflict {
		warnings = append(warnings, Warning{Code: WarningMultiArtist, Message: "multi-artist albums have different artist sets"})
	}
	if editionSignature(a.data.Title) != editionSignature(b.data.Title) {
		warnings = append(warnings, Warning{Code: WarningEdition, Message: "albums differ by edition, remaster or deluxe version"})
	}
	editionConflict := meaningfulEditionSignature(a.data.Title) != meaningfulEditionSignature(b.data.Title)
	if editionConflict {
		warnings = append(warnings, Warning{Code: WarningDifferentEdition, Message: "albums are different editions (live, instrumental, acoustic, remix, demo or part)"})
	}
	if titleMatch == TitleMatchN3 {
		warnings = append(warnings, Warning{Code: WarningTransliteration, Message: "album titles match only after transliteration"})
	}
	return uniqueWarnings(warnings), mbidConflict, artistConflict, editionConflict
}

func uniqueWarnings(warnings []Warning) []Warning {
	if len(warnings) == 0 {
		return []Warning{}
	}
	seen := make(map[Warning]struct{}, len(warnings))
	out := make([]Warning, 0, len(warnings))
	for _, warning := range warnings {
		if _, ok := seen[warning]; ok {
			continue
		}
		seen[warning] = struct{}{}
		out = append(out, warning)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Message < out[j].Message
	})
	return out
}

type scoredPair struct {
	confidence  int
	tier        Tier
	preselected bool
	titleMatch  TitleMatchKind
	titleBonus  int
	trackMatch  TrackMatchKind
	trackScore  float64
	warnings    []Warning
}

func scoreAlbumPair(a, b *analyzedAlbum, opts analyzedOptions) scoredPair {
	matching := matchAlbumTracks(a, b)
	trackKind, s := scoreTrackMatch(a, b, matching)
	titleKind, titleBonus := titleMatchFor(a, b, len(matching.pairs) > 0)
	if trackKind == TrackMatchExactSingle && titleBonus >= 10 {
		s += 0.39
	}
	confidence := int(math.Round(100*s + float64(titleBonus)))
	if confidence < 0 {
		confidence = 0
	}
	if confidence > 100 {
		confidence = 100
	}
	inter := len(matching.pairs)
	sameN3 := nonEmptyKey(a.keys.N3, b.keys.N3)
	if sameN3 && inter == 0 && confidence < 25 {
		confidence = 25
	}
	sameN1OrN2 := nonEmptyKey(a.keys.N1, b.keys.N1) || nonEmptyKey(a.keys.N2, b.keys.N2)
	if sameN1OrN2 && inter > 0 && confidence < 50 {
		confidence = 50
	}
	warnings, mbidConflict, artistConflict, editionConflict := pairWarnings(a, b, opts, titleKind, matching.mbidConflict)
	if (mbidConflict || matching.mbidConflict) && confidence > 95 {
		confidence = 95
	}
	if editionConflict && confidence > 79 {
		confidence = 79
	}
	tier := tierForConfidence(confidence)
	preselected := (tier == TierA || tier == TierB) && !mbidConflict && !artistConflict && !matching.mbidConflict && !editionConflict
	return scoredPair{
		confidence:  confidence,
		tier:        tier,
		preselected: preselected,
		titleMatch:  titleKind,
		titleBonus:  titleBonus,
		trackMatch:  trackKind,
		trackScore:  s,
		warnings:    warnings,
	}
}
