package duplicates

import (
	"sort"
	"strings"

	"github.com/gabehf/koito/internal/db"
)

type PreviewOptions struct {
	Mode          Mode
	FromArtistID  int32
	ToArtistID    int32
	FromReleaseID int32
	ToReleaseID   int32
	Releases      []*db.ReleaseDuplicateData
}

func BuildPreview(options PreviewOptions) Preview {
	opts := analyzedOptions{
		mode:         options.Mode,
		fromArtistID: options.FromArtistID,
		toArtistID:   options.ToArtistID,
		fromRelease:  options.FromReleaseID,
		toRelease:    options.ToReleaseID,
	}
	releases := analyzeReleases(options.Releases)
	byID := make(map[int32]*analyzedRelease, len(releases))
	for _, release := range releases {
		byID[release.data.ID] = release
	}

	preview := Preview{
		Mode: options.Mode,
		Scope: PreviewScope{
			FromArtistID:  options.FromArtistID,
			ToArtistID:    options.ToArtistID,
			FromReleaseID: options.FromReleaseID,
			ToReleaseID:   options.ToReleaseID,
		},
		Releases:   []ReleasePreview{},
		Pairs:      []PairPreview{},
		Components: []ComponentPreview{},
	}

	var evaluated []PairPreview
	switch options.Mode {
	case ModeAlbumMerge:
		from := byID[options.FromReleaseID]
		to := byID[options.ToReleaseID]
		if from != nil && to != nil && from.data.ID != to.data.ID {
			pair, _ := evaluatePair(from, to, opts, true)
			evaluated = append(evaluated, pair)
		}
	case ModeArtistMerge:
		candidates := candidateReleasePairs(releases)
		for _, candidate := range candidates {
			a := releases[candidate[0]]
			b := releases[candidate[1]]
			pair, keep := evaluatePair(a, b, opts, false)
			if !keep {
				continue
			}
			evaluated = append(evaluated, pair)
		}
	}
	sort.Slice(evaluated, func(i, j int) bool {
		if evaluated[i].Confidence != evaluated[j].Confidence {
			return evaluated[i].Confidence > evaluated[j].Confidence
		}
		if evaluated[i].FromReleaseID != evaluated[j].FromReleaseID {
			return evaluated[i].FromReleaseID < evaluated[j].FromReleaseID
		}
		return evaluated[i].ToReleaseID < evaluated[j].ToReleaseID
	})
	preview.Pairs = evaluated

	if options.Mode == ModeAlbumMerge {
		if len(evaluated) == 1 {
			preview.Components = append(preview.Components, buildComponent(
				byID, []*analyzedRelease{byID[evaluated[0].FromReleaseID], byID[evaluated[0].ToReleaseID]}, evaluated, opts, true,
			))
		}
	} else {
		preview.Components = buildComponents(byID, evaluated, opts)
	}

	involved := make(map[int32]struct{})
	for _, pair := range preview.Pairs {
		involved[pair.FromReleaseID] = struct{}{}
		involved[pair.ToReleaseID] = struct{}{}
	}
	for _, component := range preview.Components {
		for _, id := range component.ReleaseIDs {
			involved[id] = struct{}{}
		}
	}
	ids := make([]int32, 0, len(involved))
	for id := range involved {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if release, ok := byID[id]; ok {
			preview.Releases = append(preview.Releases, releasePreview(release))
		}
	}

	return preview
}

func analyzeReleases(data []*db.ReleaseDuplicateData) []*analyzedRelease {
	seen := make(map[int32]struct{}, len(data))
	releases := make([]*analyzedRelease, 0, len(data))
	for _, item := range data {
		if item == nil {
			continue
		}
		if _, ok := seen[item.ID]; ok {
			continue
		}
		seen[item.ID] = struct{}{}
		releases = append(releases, newAnalyzedRelease(item))
	}
	sort.Slice(releases, func(i, j int) bool { return releases[i].data.ID < releases[j].data.ID })
	return releases
}

func candidateReleasePairs(releases []*analyzedRelease) [][2]int {
	nameIndex := make(map[string][]int)
	baseIndex := make(map[string][]int)
	trackIndex := make(map[string][]int)
	for index, release := range releases {
		if release.keys.N3 != "" {
			nameIndex[release.keys.N3] = append(nameIndex[release.keys.N3], index)
		}
		if release.keys.Base != "" && release.keys.Base != release.keys.N3 {
			baseIndex[release.keys.Base] = append(baseIndex[release.keys.Base], index)
		}
		seenTracks := make(map[string]struct{}, len(release.tracks))
		for i := range release.tracks {
			key := release.tracks[i].keys.N3
			if key == "" {
				continue
			}
			if _, ok := seenTracks[key]; ok {
				continue
			}
			seenTracks[key] = struct{}{}
			trackIndex[key] = append(trackIndex[key], index)
		}
	}
	candidates := make(map[[2]int]struct{})
	addBuckets := func(index map[string][]int) {
		for _, bucket := range index {
			for i := 0; i < len(bucket); i++ {
				for j := i + 1; j < len(bucket); j++ {
					candidates[[2]int{bucket[i], bucket[j]}] = struct{}{}
				}
			}
		}
	}
	addBuckets(nameIndex)
	addBuckets(baseIndex)
	addBuckets(trackIndex)
	out := make([][2]int, 0, len(candidates))
	for pair := range candidates {
		out = append(out, pair)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i][0] != out[j][0] {
			return out[i][0] < out[j][0]
		}
		return out[i][1] < out[j][1]
	})
	return out
}

func betterReleaseForSurvival(a, b *analyzedRelease, opts analyzedOptions) bool {
	if a.hasMBID() != b.hasMBID() {
		return a.hasMBID()
	}
	if a.listenCount != b.listenCount {
		return a.listenCount > b.listenCount
	}
	aTarget := a.belongsToTargetArtist(opts)
	bTarget := b.belongsToTargetArtist(opts)
	if aTarget != bTarget {
		return aTarget
	}
	return a.data.ID < b.data.ID
}

func chooseSurvivor(members []*analyzedRelease, opts analyzedOptions) *analyzedRelease {
	if len(members) == 0 {
		return nil
	}
	if opts.mode == ModeAlbumMerge {
		for _, member := range members {
			if member.data.ID == opts.toRelease {
				return member
			}
		}
	}
	best := members[0]
	for _, member := range members[1:] {
		if betterReleaseForSurvival(member, best, opts) {
			best = member
		}
	}
	return best
}

func choosePrimaryTitleSource(members []*analyzedRelease, survivor *analyzedRelease, opts analyzedOptions) *analyzedRelease {
	if opts.mode == ModeAlbumMerge {
		for _, member := range members {
			if member.data.ID == opts.toRelease {
				return member
			}
		}
		return survivor
	}
	if survivor != nil && survivor.belongsToTargetArtist(opts) {
		return survivor
	}
	var targetMembers []*analyzedRelease
	for _, member := range members {
		if member.belongsToTargetArtist(opts) {
			targetMembers = append(targetMembers, member)
		}
	}
	if len(targetMembers) == 0 {
		return survivor
	}
	best := targetMembers[0]
	for _, member := range targetMembers[1:] {
		if betterReleaseForSurvival(member, best, opts) {
			best = member
		}
	}
	return best
}

func primaryTitleFor(members []*analyzedRelease, survivor *analyzedRelease, opts analyzedOptions) string {
	primarySource := choosePrimaryTitleSource(members, survivor, opts)
	if primarySource != nil && strings.TrimSpace(primarySource.data.Title) != "" {
		return primarySource.data.Title
	}
	if survivor != nil && strings.TrimSpace(survivor.data.Title) != "" {
		return survivor.data.Title
	}
	for _, member := range members {
		if strings.TrimSpace(member.data.Title) != "" {
			return member.data.Title
		}
	}
	return ""
}

func alternativeTitlesFor(members []*analyzedRelease, primaryTitle string) []string {
	titles := make([]string, 0, len(members))
	for _, member := range members {
		if member.data.Title == primaryTitle {
			continue
		}
		titles = append(titles, member.data.Title)
	}
	return uniqueTitles(titles)
}

func evaluatePair(a, b *analyzedRelease, opts analyzedOptions, includeHidden bool) (PairPreview, bool) {
	score := scorePair(a, b, opts)
	if score.tier == TierHidden && !includeHidden {
		return PairPreview{}, false
	}
	survivor := chooseSurvivor([]*analyzedRelease{a, b}, opts)
	from, to := a, b
	if survivor == b {
		from, to = a, b
	} else {
		from, to = b, a
	}
	members := []*analyzedRelease{a, b}
	survivor = chooseSurvivor(members, opts)
	primaryTitle := primaryTitleFor(members, survivor, opts)
	alternativeTitles := alternativeTitlesFor(members, primaryTitle)
	targetState := cloneReleaseWithMutableListens(to)
	details := buildMergePlan(from, targetState, opts, primaryTitle, score.warnings, true)
	pair := PairPreview{
		FromReleaseID:         from.data.ID,
		ToReleaseID:           to.data.ID,
		Confidence:            score.confidence,
		Tier:                  score.tier,
		Preselected:           score.preselected,
		TitleMatch:            score.titleMatch,
		TitleBonus:            score.titleBonus,
		TrackMatch:            score.trackMatch,
		TrackScore:            score.trackScore,
		SuggestedSurvivorID:   to.data.ID,
		PrimaryTitle:          primaryTitle,
		AlternativeTitles:     alternativeTitles,
		MatchedTracks:         details.MatchedTracks,
		UnmatchedSourceTracks: details.UnmatchedSourceTracks,
		UnmatchedTargetTracks: details.UnmatchedTargetTracks,
		ListensToTransfer:     details.ListensToTransfer,
		ListenConflicts:       details.ListenConflicts,
		AliasesToPreserve:     details.AliasesToPreserve,
		Redirects:             details.Redirects,
		Warnings:              details.Warnings,
	}
	return pair, true
}

func cloneReleaseWithMutableListens(r *analyzedRelease) *analyzedRelease {
	clone := &analyzedRelease{
		data:        r.data,
		keys:        r.keys,
		trackByID:   make(map[int32]*analyzedTrack, len(r.tracks)),
		listenCount: r.listenCount,
		artistIDs:   r.artistIDs,
	}
	clone.tracks = make([]analyzedTrack, len(r.tracks))
	for i := range r.tracks {
		clone.tracks[i] = r.tracks[i]
		clone.tracks[i].listenSet = cloneListenSet(r.tracks[i].listenSet)
	}
	for i := range clone.tracks {
		clone.trackByID[clone.tracks[i].data.ID] = &clone.tracks[i]
	}
	return clone
}

func cloneListenSet(set map[int64]struct{}) map[int64]struct{} {
	clone := make(map[int64]struct{}, len(set))
	for time := range set {
		clone[time] = struct{}{}
	}
	return clone
}

func buildMergePlan(source, targetState *analyzedRelease, opts analyzedOptions, primaryTitle string, baseWarnings []Warning, updateState bool) ReleaseMergePreview {
	matched, unmatchedSource, unmatchedTarget := matchTracks(source, targetState)
	details := ReleaseMergePreview{
		SourceReleaseID:       source.data.ID,
		TargetReleaseID:       targetState.data.ID,
		MatchedTracks:         make([]MatchedTrack, 0, len(matched)),
		UnmatchedSourceTracks: make([]TrackPreview, 0, len(unmatchedSource)),
		UnmatchedTargetTracks: make([]TrackPreview, 0, len(unmatchedTarget)),
		AliasesToPreserve:     aliasesToPreserve(source, targetState, primaryTitle),
		Redirects:             []RedirectPreview{},
		Warnings:              append([]Warning{}, baseWarnings...),
	}
	matchedTargetBySource := make(map[int32]int32, len(matched))
	for _, pair := range matched {
		matchedTargetBySource[pair.source.data.ID] = pair.target.data.ID
		details.MatchedTracks = append(details.MatchedTracks, MatchedTrack{
			SourceTrackID: pair.source.data.ID,
			TargetTrackID: pair.target.data.ID,
			SourceTitle:   pair.source.data.Title,
			TargetTitle:   pair.target.data.Title,
		})
		for _, listenedAt := range pair.source.data.ListenTimes {
			if _, exists := pair.target.listenSet[listenedAt]; exists {
				details.ListenConflicts++
				continue
			}
			details.ListensToTransfer++
			if updateState {
				pair.target.listenSet[listenedAt] = struct{}{}
			}
		}
	}
	for _, track := range unmatchedSource {
		details.UnmatchedSourceTracks = append(details.UnmatchedSourceTracks, trackPreview(track))
		details.ListensToTransfer += track.listenCount()
	}
	for _, track := range unmatchedTarget {
		details.UnmatchedTargetTracks = append(details.UnmatchedTargetTracks, trackPreview(track))
	}
	details.Redirects = buildRedirects(source, matchedTargetBySource)
	if details.ListenConflicts > 0 {
		details.Warnings = append(details.Warnings, Warning{Code: WarningListenConflicts, Message: "conflicting listens will be discarded"})
	}
	details.Warnings = dedupeWarnings(details.Warnings)

	if updateState {
		for _, track := range unmatchedSource {
			moved := analyzedTrack{
				data:      track.data,
				keys:      track.keys,
				listenSet: cloneListenSet(track.listenSet),
			}
			targetState.tracks = append(targetState.tracks, moved)
			targetState.trackByID[moved.data.ID] = &targetState.tracks[len(targetState.tracks)-1]
		}
	}
	return details
}

func aliasesToPreserve(source, target *analyzedRelease, primaryTitle string) []string {
	candidates := make([]string, 0, len(source.data.Aliases)+2)
	candidates = append(candidates, source.data.Title)
	candidates = append(candidates, source.data.Aliases...)
	if target.data.Title != "" && target.data.Title != primaryTitle {
		candidates = append(candidates, target.data.Title)
	}
	var aliases []string
	for _, alias := range uniqueTitles(candidates) {
		if alias == primaryTitle {
			continue
		}
		aliases = append(aliases, alias)
	}
	if aliases == nil {
		return []string{}
	}
	return aliases
}

func buildRedirects(source *analyzedRelease, targetBySource map[int32]int32) []RedirectPreview {
	seen := make(map[RedirectPreview]struct{})
	redirects := make([]RedirectPreview, 0)
	for i := range source.tracks {
		track := &source.tracks[i]
		targetID, ok := targetBySource[track.data.ID]
		if !ok {
			targetID = track.data.ID
		}
		titles := uniqueTitles(append([]string{track.data.Title}, track.data.Aliases...))
		artists := make([]string, 0, len(track.data.Artists))
		for _, artist := range track.data.Artists {
			if strings.TrimSpace(artist.Name) == "" {
				continue
			}
			artists = append(artists, artist.Name)
		}
		artists = uniqueTitles(artists)
		if len(artists) == 0 {
			for _, artist := range source.data.Artists {
				if strings.TrimSpace(artist.Name) == "" {
					continue
				}
				artists = append(artists, artist.Name)
			}
			artists = uniqueTitles(artists)
		}
		if len(artists) == 0 {
			artists = []string{""}
		}
		for _, artist := range artists {
			for _, title := range titles {
				redirect := RedirectPreview{
					SourceArtist:  artist,
					SourceTitle:   title,
					SourceAlbum:   source.data.Title,
					TargetTrackID: targetID,
				}
				if _, ok := seen[redirect]; ok {
					continue
				}
				seen[redirect] = struct{}{}
				redirects = append(redirects, redirect)
			}
		}
	}
	sort.Slice(redirects, func(i, j int) bool {
		if redirects[i].TargetTrackID != redirects[j].TargetTrackID {
			return redirects[i].TargetTrackID < redirects[j].TargetTrackID
		}
		if redirects[i].SourceArtist != redirects[j].SourceArtist {
			return redirects[i].SourceArtist < redirects[j].SourceArtist
		}
		return redirects[i].SourceTitle < redirects[j].SourceTitle
	})
	return redirects
}

type unionFind struct {
	parent map[int32]int32
}

func newUnionFind() *unionFind {
	return &unionFind{parent: make(map[int32]int32)}
}

func (u *unionFind) find(id int32) int32 {
	if _, ok := u.parent[id]; !ok {
		u.parent[id] = id
		return id
	}
	if u.parent[id] == id {
		return id
	}
	u.parent[id] = u.find(u.parent[id])
	return u.parent[id]
}

func (u *unionFind) union(a, b int32) {
	ra := u.find(a)
	rb := u.find(b)
	if ra == rb {
		return
	}
	if ra < rb {
		u.parent[rb] = ra
	} else {
		u.parent[ra] = rb
	}
}

func buildComponents(byID map[int32]*analyzedRelease, pairs []PairPreview, opts analyzedOptions) []ComponentPreview {
	uf := newUnionFind()
	participates := make(map[int32]struct{})
	for _, pair := range pairs {
		if pair.Tier != TierA && pair.Tier != TierB {
			continue
		}
		uf.union(pair.FromReleaseID, pair.ToReleaseID)
		participates[pair.FromReleaseID] = struct{}{}
		participates[pair.ToReleaseID] = struct{}{}
	}
	groups := make(map[int32][]*analyzedRelease)
	for id := range participates {
		release, ok := byID[id]
		if !ok {
			continue
		}
		root := uf.find(id)
		groups[root] = append(groups[root], release)
	}
	roots := make([]int32, 0, len(groups))
	for root := range groups {
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i] < roots[j] })
	components := make([]ComponentPreview, 0, len(roots))
	for _, root := range roots {
		members := groups[root]
		sort.Slice(members, func(i, j int) bool { return members[i].data.ID < members[j].data.ID })
		components = append(components, buildComponent(byID, members, pairs, opts, false))
	}
	return components
}

func buildComponent(byID map[int32]*analyzedRelease, members []*analyzedRelease, pairs []PairPreview, opts analyzedOptions, includeHidden bool) ComponentPreview {
	sort.Slice(members, func(i, j int) bool { return members[i].data.ID < members[j].data.ID })
	memberIDs := make([]int32, 0, len(members))
	memberSet := make(map[int32]struct{}, len(members))
	for _, member := range members {
		memberIDs = append(memberIDs, member.data.ID)
		memberSet[member.data.ID] = struct{}{}
	}
	survivor := chooseSurvivor(members, opts)
	primaryTitle := primaryTitleFor(members, survivor, opts)
	component := ComponentPreview{
		ReleaseIDs:          memberIDs,
		SuggestedSurvivorID: survivor.data.ID,
		PrimaryTitle:        primaryTitle,
		AlternativeTitles:   alternativeTitlesFor(members, primaryTitle),
		Warnings:            []Warning{},
		Merges:              []ReleaseMergePreview{},
	}

	var edgePairs []PairPreview
	minConfidence := 101
	allPreselected := true
	for _, pair := range pairs {
		if _, ok := memberSet[pair.FromReleaseID]; !ok {
			continue
		}
		if _, ok := memberSet[pair.ToReleaseID]; !ok {
			continue
		}
		if !includeHidden && pair.Tier != TierA && pair.Tier != TierB {
			continue
		}
		edgePairs = append(edgePairs, pair)
		if pair.Confidence < minConfidence {
			minConfidence = pair.Confidence
		}
		if !pair.Preselected {
			allPreselected = false
		}
	}
	if len(edgePairs) == 0 {
		minConfidence = 0
		allPreselected = false
	}
	component.Confidence = minConfidence
	component.Tier = tierForConfidence(minConfidence)
	component.Preselected = allPreselected && len(edgePairs) > 0
	for _, pair := range edgePairs {
		component.Warnings = append(component.Warnings, pair.Warnings...)
	}

	targetState := cloneReleaseWithMutableListens(survivor)
	for _, member := range members {
		if member.data.ID == survivor.data.ID {
			continue
		}
		baseWarnings := scorePair(member, survivor, opts).warnings
		merge := buildMergePlan(member, targetState, opts, primaryTitle, baseWarnings, true)
		component.Merges = append(component.Merges, merge)
		component.ListensToTransfer += merge.ListensToTransfer
		component.ListenConflicts += merge.ListenConflicts
		component.UnmatchedTrackCount += len(merge.UnmatchedSourceTracks)
		component.Warnings = append(component.Warnings, merge.Warnings...)
	}
	component.Warnings = dedupeWarnings(component.Warnings)
	if component.AlternativeTitles == nil {
		component.AlternativeTitles = []string{}
	}
	return component
}
