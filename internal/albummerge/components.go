package albummerge

import "sort"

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

func hasDirectMergeEdge(a, b int32, pairs []PairPreview) bool {
	for _, pair := range pairs {
		if pair.Tier != TierA && pair.Tier != TierB {
			continue
		}
		if (pair.SourceAlbumID == a && pair.TargetAlbumID == b) || (pair.SourceAlbumID == b && pair.TargetAlbumID == a) {
			return true
		}
	}
	return false
}

func buildComponents(byID map[int32]*analyzedAlbum, pairs []PairPreview, opts analyzedOptions) []ComponentPreview {
	uf := newUnionFind()
	participates := make(map[int32]struct{})
	for _, pair := range pairs {
		if pair.Tier != TierA && pair.Tier != TierB {
			continue
		}
		uf.union(pair.SourceAlbumID, pair.TargetAlbumID)
		participates[pair.SourceAlbumID] = struct{}{}
		participates[pair.TargetAlbumID] = struct{}{}
	}
	groups := make(map[int32][]*analyzedAlbum)
	for id := range participates {
		album, ok := byID[id]
		if !ok {
			continue
		}
		root := uf.find(id)
		groups[root] = append(groups[root], album)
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
		if len(members) < 2 {
			continue
		}
		components = append(components, buildComponent(members, pairs, opts, false))
	}
	return components
}

func buildComponent(members []*analyzedAlbum, pairs []PairPreview, opts analyzedOptions, includeHidden bool) ComponentPreview {
	sort.Slice(members, func(i, j int) bool { return members[i].data.ID < members[j].data.ID })
	albumIDs := make([]int32, 0, len(members))
	memberSet := make(map[int32]struct{}, len(members))
	for _, member := range members {
		albumIDs = append(albumIDs, member.data.ID)
		memberSet[member.data.ID] = struct{}{}
	}
	target := chooseTarget(members, opts)
	primaryTitle := primaryTitleFor(members, target, opts)
	component := ComponentPreview{
		AlbumIDs:          albumIDs,
		SuggestedTargetID: target.data.ID,
		PrimaryTitle:      primaryTitle,
		AlternativeTitles: alternativeTitlesFor(members, primaryTitle),
		Warnings:          []Warning{},
		Merges:            []AlbumMergePreview{},
	}

	var edgePairs []PairPreview
	minConfidence := 101
	weakestTier := TierA
	allPreselected := true
	for _, pair := range pairs {
		if _, ok := memberSet[pair.SourceAlbumID]; !ok {
			continue
		}
		if _, ok := memberSet[pair.TargetAlbumID]; !ok {
			continue
		}
		if !includeHidden && pair.Tier != TierA && pair.Tier != TierB {
			continue
		}
		edgePairs = append(edgePairs, pair)
		if pair.Confidence < minConfidence {
			minConfidence = pair.Confidence
		}
		if tierRank(pair.Tier) > tierRank(weakestTier) {
			weakestTier = pair.Tier
		}
		if !pair.Preselected {
			allPreselected = false
		}
	}
	if len(edgePairs) == 0 {
		minConfidence = 0
		weakestTier = TierHidden
		allPreselected = false
	}
	component.Confidence = minConfidence
	component.Tier = weakestTier
	component.Preselected = allPreselected && len(edgePairs) > 0
	for _, pair := range edgePairs {
		component.Warnings = append(component.Warnings, pair.Warnings...)
	}

	targetState := cloneAlbumWithMutableListens(target)
	transitiveMerge := false
	for _, member := range members {
		if member.data.ID == target.data.ID {
			continue
		}
		baseWarnings := scoreAlbumPair(member, target, opts).warnings
		if !hasDirectMergeEdge(member.data.ID, target.data.ID, pairs) {
			transitiveMerge = true
			baseWarnings = append(baseWarnings, Warning{
				Code:    WarningTransitiveMerge,
				Message: "album has no direct mergeable pair with the suggested target",
			})
		}
		merge := buildMergePlan(member, targetState, primaryTitle, baseWarnings)
		component.Merges = append(component.Merges, merge)
		component.ListensToTransfer += merge.ListensToTransfer
		component.ListenConflicts += merge.ListenConflicts
		component.UnmatchedTrackCount += len(merge.UnmatchedSourceTracks)
		component.Warnings = append(component.Warnings, merge.Warnings...)
	}
	if transitiveMerge {
		component.Preselected = false
	}
	component.Warnings = uniqueWarnings(component.Warnings)
	if component.AlternativeTitles == nil {
		component.AlternativeTitles = []string{}
	}
	return component
}
