package albummerge

import (
	"math"
	"sort"
)

type trackPair struct {
	source *analyzedTrack
	target *analyzedTrack
}

type trackMatchResult struct {
	pairs           []trackPair
	mergePairs      []trackPair
	unmatchedSource []*analyzedTrack
	unmatchedTarget []*analyzedTrack
	mbidConflict    bool
}

type indexedCopyPair struct {
	sourceIndex int
	targetIndex int
}

func matchAlbumTracks(source, target *analyzedAlbum) trackMatchResult {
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

	result := trackMatchResult{}
	matchedSource := make(map[int]struct{})
	matchedTarget := make(map[int]struct{})
	for _, key := range keys {
		sIdx := sourceGroups[key]
		tIdx := targetGroups[key]
		if len(sIdx) == 0 || len(tIdx) == 0 {
			continue
		}
		for _, si := range sIdx {
			for _, ti := range tIdx {
				if mbidsConflict(source.tracks[si].data.MusicBrainzID, target.tracks[ti].data.MusicBrainzID) {
					result.mbidConflict = true
				}
			}
		}
		scoringPairs := matchScoringCopies(sIdx, tIdx, source.tracks, target.tracks)
		for _, pair := range scoringPairs {
			result.pairs = append(result.pairs, trackPair{
				source: &source.tracks[pair.sourceIndex],
				target: &target.tracks[pair.targetIndex],
			})
			matchedSource[pair.sourceIndex] = struct{}{}
			matchedTarget[pair.targetIndex] = struct{}{}
		}
		for _, si := range sIdx {
			if _, ok := matchedSource[si]; ok {
				continue
			}
			ti, ok := chooseCompatibleTarget(si, tIdx, source.tracks, target.tracks)
			if !ok {
				continue
			}
			result.mergePairs = append(result.mergePairs, trackPair{
				source: &source.tracks[si],
				target: &target.tracks[ti],
			})
			matchedSource[si] = struct{}{}
			matchedTarget[ti] = struct{}{}
		}
	}
	result.mergePairs = append(result.mergePairs, result.pairs...)
	for i := range source.tracks {
		if _, ok := matchedSource[i]; ok {
			continue
		}
		result.unmatchedSource = append(result.unmatchedSource, &source.tracks[i])
	}
	for i := range target.tracks {
		if _, ok := matchedTarget[i]; ok {
			continue
		}
		result.unmatchedTarget = append(result.unmatchedTarget, &target.tracks[i])
	}
	sortTrackPairs(result.pairs)
	sortTrackPairs(result.mergePairs)
	sort.Slice(result.unmatchedSource, func(i, j int) bool {
		return result.unmatchedSource[i].data.ID < result.unmatchedSource[j].data.ID
	})
	sort.Slice(result.unmatchedTarget, func(i, j int) bool {
		return result.unmatchedTarget[i].data.ID < result.unmatchedTarget[j].data.ID
	})
	return result
}

func sortTrackPairs(pairs []trackPair) {
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].source.data.ID != pairs[j].source.data.ID {
			return pairs[i].source.data.ID < pairs[j].source.data.ID
		}
		return pairs[i].target.data.ID < pairs[j].target.data.ID
	})
}

func trackPairCompatible(source, target *analyzedTrack) bool {
	if !mbidsConflict(source.data.MusicBrainzID, target.data.MusicBrainzID) {
		return true
	}
	d1 := source.data.Duration
	d2 := target.data.Duration
	return d1 > 0 && d2 > 0 && durationClose(d1, d2)
}

type copyCandidate struct {
	sourceIndex int
	targetIndex int
	diff        int64
}

func matchScoringCopies(sIdx, tIdx []int, source, target []analyzedTrack) []indexedCopyPair {
	usedSource := make(map[int]struct{})
	usedTarget := make(map[int]struct{})
	var candidates []copyCandidate
	for _, si := range sIdx {
		for _, ti := range tIdx {
			if !trackPairCompatible(&source[si], &target[ti]) {
				continue
			}
			d1 := source[si].data.Duration
			d2 := target[ti].data.Duration
			if d1 <= 0 || d2 <= 0 || !durationClose(d1, d2) {
				continue
			}
			candidates = append(candidates, copyCandidate{
				sourceIndex: si,
				targetIndex: ti,
				diff:        absInt64(int64(d1) - int64(d2)),
			})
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
	for _, si := range sIdx {
		if _, used := usedSource[si]; used {
			continue
		}
		for _, ti := range tIdx {
			if _, used := usedTarget[ti]; used {
				continue
			}
			if !trackPairCompatible(&source[si], &target[ti]) {
				continue
			}
			usedSource[si] = struct{}{}
			usedTarget[ti] = struct{}{}
			pairs = append(pairs, indexedCopyPair{sourceIndex: si, targetIndex: ti})
			break
		}
	}
	return pairs
}

func chooseCompatibleTarget(si int, tIdx []int, source, target []analyzedTrack) (int, bool) {
	best := -1
	var bestDiff int64
	bestClose := false
	for _, ti := range tIdx {
		if !trackPairCompatible(&source[si], &target[ti]) {
			continue
		}
		d1 := source[si].data.Duration
		d2 := target[ti].data.Duration
		closeMatch := false
		var diff int64
		if d1 > 0 && d2 > 0 {
			diff = absInt64(int64(d1) - int64(d2))
			closeMatch = durationClose(d1, d2)
		}
		if best == -1 {
			best = ti
			bestDiff = diff
			bestClose = closeMatch
			continue
		}
		if closeMatch && !bestClose {
			best = ti
			bestDiff = diff
			bestClose = true
			continue
		}
		if closeMatch == bestClose && diff < bestDiff {
			best = ti
			bestDiff = diff
		}
	}
	if best == -1 {
		return 0, false
	}
	return best, true
}

func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

func durationDistance(a, b int32) (int64, float64) {
	diff := math.Abs(float64(a) - float64(b))
	larger := math.Max(float64(a), float64(b))
	return int64(diff), larger
}

func durationClose(a, b int32) bool {
	if a <= 0 || b <= 0 {
		return false
	}
	diff, larger := durationDistance(a, b)
	return diff <= 5 || float64(diff) <= 0.03*larger
}

func durationMismatch(a, b int32) bool {
	if a <= 0 || b <= 0 {
		return false
	}
	diff, larger := durationDistance(a, b)
	return float64(diff) > 0.15*larger
}
