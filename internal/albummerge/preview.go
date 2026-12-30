package albummerge

import (
	"sort"
	"strings"

	"github.com/gabehf/koito/internal/db"
)

type PreviewOptions struct {
	Mode           Mode
	SourceArtistID int32
	TargetArtistID int32
	SourceAlbumID  int32
	TargetAlbumID  int32
	Albums         []*db.AlbumMergeData
}

func BuildPreview(options PreviewOptions) Preview {
	opts := analyzedOptions{
		mode:           options.Mode,
		sourceArtistID: options.SourceArtistID,
		targetArtistID: options.TargetArtistID,
		targetAlbumID:  options.TargetAlbumID,
	}
	albums := analyzeAlbums(options.Albums)
	byID := make(map[int32]*analyzedAlbum, len(albums))
	for _, album := range albums {
		byID[album.data.ID] = album
	}

	preview := Preview{
		Mode: options.Mode,
		Scope: PreviewScope{
			SourceArtistID: options.SourceArtistID,
			TargetArtistID: options.TargetArtistID,
			SourceAlbumID:  options.SourceAlbumID,
			TargetAlbumID:  options.TargetAlbumID,
		},
		Albums:     []AlbumPreview{},
		Pairs:      []PairPreview{},
		Components: []ComponentPreview{},
	}

	evaluated := make([]PairPreview, 0)
	switch options.Mode {
	case ModeAlbumMerge:
		source := byID[options.SourceAlbumID]
		target := byID[options.TargetAlbumID]
		if source != nil && target != nil && source.data.ID != target.data.ID {
			pair, _ := evaluatePair(source, target, opts, true)
			evaluated = append(evaluated, pair)
		}
	case ModeArtistMerge:
		candidates := candidateAlbumPairs(albums)
		for _, candidate := range candidates {
			a := albums[candidate[0]]
			b := albums[candidate[1]]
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
		if evaluated[i].SourceAlbumID != evaluated[j].SourceAlbumID {
			return evaluated[i].SourceAlbumID < evaluated[j].SourceAlbumID
		}
		return evaluated[i].TargetAlbumID < evaluated[j].TargetAlbumID
	})
	preview.Pairs = evaluated

	if options.Mode == ModeAlbumMerge {
		if len(evaluated) == 1 {
			preview.Components = append(preview.Components, buildComponent(
				[]*analyzedAlbum{byID[evaluated[0].SourceAlbumID], byID[evaluated[0].TargetAlbumID]},
				evaluated, opts, true,
			))
		}
	} else {
		preview.Components = buildComponents(byID, evaluated, opts)
	}

	involved := make(map[int32]struct{})
	for _, pair := range preview.Pairs {
		involved[pair.SourceAlbumID] = struct{}{}
		involved[pair.TargetAlbumID] = struct{}{}
	}
	for _, component := range preview.Components {
		for _, id := range component.AlbumIDs {
			involved[id] = struct{}{}
		}
	}
	ids := make([]int32, 0, len(involved))
	for id := range involved {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if album, ok := byID[id]; ok {
			preview.Albums = append(preview.Albums, albumPreview(album))
		}
	}

	return preview
}

func analyzeAlbums(data []*db.AlbumMergeData) []*analyzedAlbum {
	seen := make(map[int32]struct{}, len(data))
	albums := make([]*analyzedAlbum, 0, len(data))
	for _, item := range data {
		if item == nil {
			continue
		}
		if _, ok := seen[item.ID]; ok {
			continue
		}
		seen[item.ID] = struct{}{}
		albums = append(albums, newAnalyzedAlbum(item))
	}
	sort.Slice(albums, func(i, j int) bool { return albums[i].data.ID < albums[j].data.ID })
	return albums
}

func candidateAlbumPairs(albums []*analyzedAlbum) [][2]int {
	nameIndex := make(map[string][]int)
	baseIndex := make(map[string][]int)
	trackIndex := make(map[string][]int)
	for index, album := range albums {
		if album.keys.N3 != "" {
			nameIndex[album.keys.N3] = append(nameIndex[album.keys.N3], index)
		}
		if album.keys.Base != "" && album.keys.Base != album.keys.N3 {
			baseIndex[album.keys.Base] = append(baseIndex[album.keys.Base], index)
		}
		seenTracks := make(map[string]struct{}, len(album.tracks))
		for i := range album.tracks {
			key := album.tracks[i].keys.N3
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

func betterTargetAlbum(a, b *analyzedAlbum, opts analyzedOptions) bool {
	if hasMBID(a.data.MusicBrainzID) != hasMBID(b.data.MusicBrainzID) {
		return hasMBID(a.data.MusicBrainzID)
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

func chooseTarget(members []*analyzedAlbum, opts analyzedOptions) *analyzedAlbum {
	if len(members) == 0 {
		return nil
	}
	if opts.mode == ModeAlbumMerge {
		for _, member := range members {
			if member.data.ID == opts.targetAlbumID {
				return member
			}
		}
	}
	best := members[0]
	for _, member := range members[1:] {
		if betterTargetAlbum(member, best, opts) {
			best = member
		}
	}
	return best
}

func choosePrimaryTitleAlbum(members []*analyzedAlbum, target *analyzedAlbum, opts analyzedOptions) *analyzedAlbum {
	if opts.mode == ModeAlbumMerge {
		for _, member := range members {
			if member.data.ID == opts.targetAlbumID {
				return member
			}
		}
		return target
	}
	if target != nil && target.belongsToTargetArtist(opts) {
		return target
	}
	var targetMembers []*analyzedAlbum
	for _, member := range members {
		if member.belongsToTargetArtist(opts) {
			targetMembers = append(targetMembers, member)
		}
	}
	if len(targetMembers) == 0 {
		return target
	}
	best := targetMembers[0]
	for _, member := range targetMembers[1:] {
		if betterTargetAlbum(member, best, opts) {
			best = member
		}
	}
	return best
}

func primaryTitleFor(members []*analyzedAlbum, target *analyzedAlbum, opts analyzedOptions) string {
	primarySource := choosePrimaryTitleAlbum(members, target, opts)
	if primarySource != nil && strings.TrimSpace(primarySource.data.Title) != "" {
		return primarySource.data.Title
	}
	if target != nil && strings.TrimSpace(target.data.Title) != "" {
		return target.data.Title
	}
	for _, member := range members {
		if strings.TrimSpace(member.data.Title) != "" {
			return member.data.Title
		}
	}
	return ""
}

func alternativeTitlesFor(members []*analyzedAlbum, primaryTitle string) []string {
	titles := make([]string, 0, len(members))
	for _, member := range members {
		if member.data.Title == primaryTitle {
			continue
		}
		titles = append(titles, member.data.Title)
	}
	return uniqueTitles(titles)
}

func evaluatePair(a, b *analyzedAlbum, opts analyzedOptions, includeHidden bool) (PairPreview, bool) {
	score := scoreAlbumPair(a, b, opts)
	if score.tier == TierHidden && !includeHidden {
		return PairPreview{}, false
	}
	members := []*analyzedAlbum{a, b}
	targetAlbum := chooseTarget(members, opts)
	sourceAlbum := a
	if targetAlbum == a {
		sourceAlbum = b
	}
	primaryTitle := primaryTitleFor(members, targetAlbum, opts)
	alternativeTitles := alternativeTitlesFor(members, primaryTitle)
	targetState := cloneAlbumWithMutableListens(targetAlbum)
	details := buildMergePlan(sourceAlbum, targetState, primaryTitle, score.warnings)
	return PairPreview{
		SourceAlbumID:         sourceAlbum.data.ID,
		TargetAlbumID:         targetAlbum.data.ID,
		Confidence:            score.confidence,
		Tier:                  score.tier,
		Preselected:           score.preselected,
		TitleMatch:            score.titleMatch,
		TitleBonus:            score.titleBonus,
		TrackMatch:            score.trackMatch,
		TrackScore:            score.trackScore,
		SuggestedTargetID:     targetAlbum.data.ID,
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
	}, true
}
