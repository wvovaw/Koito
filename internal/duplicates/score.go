package duplicates

import (
	"math"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type analyzedTrack struct {
	data      *db.ReleaseDuplicateTrackData
	keys      TitleKeys
	listenSet map[int64]struct{}
}

func (t *analyzedTrack) listenCount() int64 {
	return int64(len(t.data.ListenTimes))
}

type analyzedRelease struct {
	data        *db.ReleaseDuplicateData
	keys        TitleKeys
	tracks      []analyzedTrack
	trackByID   map[int32]*analyzedTrack
	listenCount int64
	artistIDs   map[int32]struct{}
}

type analyzedOptions struct {
	mode         Mode
	fromArtistID int32
	toArtistID   int32
	fromRelease  int32
	toRelease    int32
}

func newAnalyzedRelease(data *db.ReleaseDuplicateData) *analyzedRelease {
	r := &analyzedRelease{
		data:      data,
		keys:      NormalizeTitle(data.Title),
		trackByID: make(map[int32]*analyzedTrack, len(data.Tracks)),
		artistIDs: make(map[int32]struct{}, len(data.Artists)),
	}
	for _, artist := range data.Artists {
		r.artistIDs[artist.ID] = struct{}{}
	}
	for i := range data.Tracks {
		trackData := &data.Tracks[i]
		track := analyzedTrack{
			data:      trackData,
			keys:      NormalizeTitle(trackData.Title),
			listenSet: make(map[int64]struct{}, len(trackData.ListenTimes)),
		}
		for _, listenedAt := range trackData.ListenTimes {
			track.listenSet[listenedAt] = struct{}{}
		}
		r.tracks = append(r.tracks, track)
	}
	for i := range r.tracks {
		ptr := &r.tracks[i]
		r.trackByID[ptr.data.ID] = ptr
		r.listenCount += ptr.listenCount()
	}
	return r
}

func (r *analyzedRelease) hasMBID() bool {
	return r.data.MusicBrainzID != nil && *r.data.MusicBrainzID != uuid.Nil
}

func (r *analyzedRelease) belongsToTargetArtist(opts analyzedOptions) bool {
	if opts.mode != ModeArtistMerge || opts.toArtistID == 0 {
		return false
	}
	_, ok := r.artistIDs[opts.toArtistID]
	return ok
}

func releasePreview(r *analyzedRelease) ReleasePreview {
	release := ReleasePreview{
		ID:            r.data.ID,
		Title:         r.data.Title,
		MusicBrainzID: r.data.MusicBrainzID,
		Image:         r.data.Image,
		Artists:       artistRefs(r.data.Artists),
		Aliases:       append([]string{}, r.data.Aliases...),
		ListenCount:   r.listenCount,
		Tracks:        make([]TrackPreview, 0, len(r.tracks)),
	}
	for i := range r.tracks {
		release.Tracks = append(release.Tracks, trackPreview(&r.tracks[i]))
	}
	return release
}

func trackPreview(t *analyzedTrack) TrackPreview {
	return TrackPreview{
		ID:            t.data.ID,
		Title:         t.data.Title,
		MusicBrainzID: t.data.MusicBrainzID,
		Duration:      t.data.Duration,
		Aliases:       append([]string{}, t.data.Aliases...),
		Artists:       artistRefs(t.data.Artists),
		ListenCount:   t.listenCount(),
	}
}

func artistRefs(artists []models.SimpleArtist) []ArtistRef {
	out := make([]ArtistRef, 0, len(artists))
	for _, artist := range artists {
		out = append(out, ArtistRef{ID: artist.ID, Name: artist.Name})
	}
	return out
}

type trackPair struct {
	source *analyzedTrack
	target *analyzedTrack
}

func trackKeyCounts(r *analyzedRelease) map[string]int {
	counts := make(map[string]int, len(r.tracks))
	for i := range r.tracks {
		key := r.tracks[i].keys.N3
		if key == "" {
			continue
		}
		counts[key]++
	}
	return counts
}

func matchTracks(source, target *analyzedRelease) ([]trackPair, []*analyzedTrack, []*analyzedTrack) {
	sourceGroups := make(map[string][]int)
	for i := range source.tracks {
		key := source.tracks[i].keys.N3
		if key == "" {
			continue
		}
		sourceGroups[key] = append(sourceGroups[key], i)
	}
	targetGroups := make(map[string][]int)
	for i := range target.tracks {
		key := target.tracks[i].keys.N3
		if key == "" {
			continue
		}
		targetGroups[key] = append(targetGroups[key], i)
	}
	keySet := make(map[string]struct{}, len(sourceGroups)+len(targetGroups))
	for key := range sourceGroups {
		keySet[key] = struct{}{}
	}
	for key := range targetGroups {
		keySet[key] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for key := range keySet {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	matchedSource := make(map[int]struct{})
	matchedTarget := make(map[int]struct{})
	var pairs []trackPair
	for _, key := range keys {
		sIdx := sourceGroups[key]
		tIdx := targetGroups[key]
		if len(sIdx) == 0 || len(tIdx) == 0 {
			continue
		}
		copyPairs := matchCopies(sIdx, tIdx, source.tracks, target.tracks)
		for _, cp := range copyPairs {
			matchedSource[cp.sourceIndex] = struct{}{}
			matchedTarget[cp.targetIndex] = struct{}{}
			pairs = append(pairs, trackPair{source: &source.tracks[cp.sourceIndex], target: &target.tracks[cp.targetIndex]})
		}
	}
	var unmatchedSource []*analyzedTrack
	for i := range source.tracks {
		if _, ok := matchedSource[i]; ok {
			continue
		}
		unmatchedSource = append(unmatchedSource, &source.tracks[i])
	}
	var unmatchedTarget []*analyzedTrack
	for i := range target.tracks {
		if _, ok := matchedTarget[i]; ok {
			continue
		}
		unmatchedTarget = append(unmatchedTarget, &target.tracks[i])
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].source.data.ID != pairs[j].source.data.ID {
			return pairs[i].source.data.ID < pairs[j].source.data.ID
		}
		return pairs[i].target.data.ID < pairs[j].target.data.ID
	})
	return pairs, unmatchedSource, unmatchedTarget
}

type copyCandidate struct {
	sourceIndex int
	targetIndex int
	diff        int64
}

type indexedCopyPair struct {
	sourceIndex int
	targetIndex int
}

func matchCopies(sIdx, tIdx []int, source, target []analyzedTrack) []indexedCopyPair {
	usedSource := make(map[int]struct{})
	usedTarget := make(map[int]struct{})
	var candidates []copyCandidate
	for _, si := range sIdx {
		for _, ti := range tIdx {
			d1 := source[si].data.Duration
			d2 := target[ti].data.Duration
			if d1 <= 0 || d2 <= 0 {
				continue
			}
			if durationClose(d1, d2) {
				diff := int64(d1) - int64(d2)
				if diff < 0 {
					diff = -diff
				}
				candidates = append(candidates, copyCandidate{sourceIndex: si, targetIndex: ti, diff: diff})
			}
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].diff != candidates[j].diff {
			return candidates[i].diff < candidates[j].diff
		}
		if candidates[i].sourceIndex != candidates[j].sourceIndex {
			return candidates[i].sourceIndex < candidates[j].sourceIndex
		}
		return candidates[i].targetIndex < candidates[j].targetIndex
	})
	var pairs []indexedCopyPair
	for _, candidate := range candidates {
		if _, used := usedSource[candidate.sourceIndex]; used {
			continue
		}
		if _, used := usedTarget[candidate.targetIndex]; used {
			continue
		}
		usedSource[candidate.sourceIndex] = struct{}{}
		usedTarget[candidate.targetIndex] = struct{}{}
		pairs = append(pairs, indexedCopyPair{sourceIndex: candidate.sourceIndex, targetIndex: candidate.targetIndex})
	}
	si, ti := 0, 0
	for si < len(sIdx) && ti < len(tIdx) {
		for si < len(sIdx) {
			if _, used := usedSource[sIdx[si]]; !used {
				break
			}
			si++
		}
		for ti < len(tIdx) {
			if _, used := usedTarget[tIdx[ti]]; !used {
				break
			}
			ti++
		}
		if si >= len(sIdx) || ti >= len(tIdx) {
			break
		}
		usedSource[sIdx[si]] = struct{}{}
		usedTarget[tIdx[ti]] = struct{}{}
		pairs = append(pairs, indexedCopyPair{sourceIndex: sIdx[si], targetIndex: tIdx[ti]})
		si++
		ti++
	}
	return pairs
}

func durationClose(a, b int32) bool {
	diff := float64(a - b)
	if diff < 0 {
		diff = -diff
	}
	larger := float64(a)
	if b > a {
		larger = float64(b)
	}
	return diff <= 5 || diff <= 0.03*larger
}

func durationMismatch(a, b int32) bool {
	diff := float64(a - b)
	if diff < 0 {
		diff = -diff
	}
	larger := float64(a)
	if b > a {
		larger = float64(b)
	}
	return diff > 0.15*larger
}

func nonEmptyKey(a, b string) bool {
	return a != "" && b != "" && a == b
}

func titleMatchFor(a, b *analyzedRelease, trackOverlap bool) (TitleMatchKind, int) {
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

func scoreTrackMatch(a, b *analyzedRelease, matched []trackPair) (TrackMatchKind, float64, int, int) {
	countsA := trackKeyCounts(a)
	countsB := trackKeyCounts(b)
	totalA, totalB := 0, 0
	for _, count := range countsA {
		totalA += count
	}
	for _, count := range countsB {
		totalB += count
	}
	inter := len(matched)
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
	uniqueKeys := len(countsA)
	if len(countsB) < uniqueKeys {
		uniqueKeys = len(countsB)
	}

	var kind TrackMatchKind
	s := 0.0
	switch {
	case inter > 0 && exactMultiset && uniqueKeys >= 2:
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
	for _, pair := range matched {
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
	return kind, s, inter, uniqueKeys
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

func releaseMBIDConflict(a, b *analyzedRelease) bool {
	if a.data.MusicBrainzID == nil || b.data.MusicBrainzID == nil {
		return false
	}
	if *a.data.MusicBrainzID == uuid.Nil || *b.data.MusicBrainzID == uuid.Nil {
		return false
	}
	return *a.data.MusicBrainzID != *b.data.MusicBrainzID
}

func effectiveArtistSet(r *analyzedRelease, opts analyzedOptions) map[int32]struct{} {
	set := make(map[int32]struct{}, len(r.artistIDs))
	for id := range r.artistIDs {
		if opts.mode == ModeArtistMerge && opts.fromArtistID != 0 && opts.toArtistID != 0 && id == opts.fromArtistID {
			set[opts.toArtistID] = struct{}{}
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

func multiArtistConflict(a, b *analyzedRelease, opts analyzedOptions) bool {
	if len(a.artistIDs) <= 1 && len(b.artistIDs) <= 1 {
		return false
	}
	return !sameIDSet(effectiveArtistSet(a, opts), effectiveArtistSet(b, opts))
}

func pairWarnings(a, b *analyzedRelease, opts analyzedOptions, titleMatch TitleMatchKind) ([]Warning, bool, bool) {
	var warnings []Warning
	mbidConflict := releaseMBIDConflict(a, b)
	if mbidConflict {
		warnings = append(warnings, Warning{Code: WarningDifferentMBID, Message: "releases have different MBIDs"})
	}
	artistConflict := multiArtistConflict(a, b, opts)
	if artistConflict {
		warnings = append(warnings, Warning{Code: WarningMultiArtist, Message: "multi-artist releases have different artist sets"})
	}
	if titleMatch == TitleMatchBase || HasEditionMarker(a.data.Title) || HasEditionMarker(b.data.Title) {
		warnings = append(warnings, Warning{Code: WarningEdition, Message: "releases differ by edition, remaster or deluxe version"})
	}
	if titleMatch == TitleMatchN3 {
		warnings = append(warnings, Warning{Code: WarningTransliteration, Message: "release titles match only after transliteration"})
	}
	return dedupeWarnings(warnings), mbidConflict, artistConflict
}

func dedupeWarnings(warnings []Warning) []Warning {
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
	confidence     int
	tier           Tier
	preselected    bool
	titleMatch     TitleMatchKind
	titleBonus     int
	trackMatch     TrackMatchKind
	trackScore     float64
	warnings       []Warning
	mbidConflict   bool
	artistConflict bool
}

func scorePair(a, b *analyzedRelease, opts analyzedOptions) scoredPair {
	matched, _, _ := matchTracks(a, b)
	trackKind, s, inter, _ := scoreTrackMatch(a, b, matched)
	titleKind, titleBonus := titleMatchFor(a, b, inter > 0)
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
	sameN3 := nonEmptyKey(a.keys.N3, b.keys.N3)
	if sameN3 && inter == 0 && confidence < 25 {
		confidence = 25
	}
	sameN1OrN2 := nonEmptyKey(a.keys.N1, b.keys.N1) || nonEmptyKey(a.keys.N2, b.keys.N2)
	if sameN1OrN2 && inter > 0 && confidence < 50 {
		confidence = 50
	}
	warnings, mbidConflict, artistConflict := pairWarnings(a, b, opts, titleKind)
	if mbidConflict && confidence > 95 {
		confidence = 95
	}
	tier := tierForConfidence(confidence)
	preselected := (tier == TierA || tier == TierB) && !mbidConflict && !artistConflict
	return scoredPair{
		confidence:     confidence,
		tier:           tier,
		preselected:    preselected,
		titleMatch:     titleKind,
		titleBonus:     titleBonus,
		trackMatch:     trackKind,
		trackScore:     s,
		warnings:       warnings,
		mbidConflict:   mbidConflict,
		artistConflict: artistConflict,
	}
}

func uniqueTitles(titles []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(titles))
	for _, title := range titles {
		if strings.TrimSpace(title) == "" {
			continue
		}
		if _, ok := seen[title]; ok {
			continue
		}
		seen[title] = struct{}{}
		out = append(out, title)
	}
	return out
}
