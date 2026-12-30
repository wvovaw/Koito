package albummerge

import (
	"sort"
	"strings"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

func cloneAlbumWithMutableListens(album *analyzedAlbum) *analyzedAlbum {
	clone := &analyzedAlbum{
		data:        album.data,
		keys:        album.keys,
		listenCount: album.listenCount,
		artistIDs:   album.artistIDs,
	}
	clone.tracks = make([]analyzedTrack, len(album.tracks))
	for i := range album.tracks {
		clone.tracks[i] = album.tracks[i]
		clone.tracks[i].listenSet = cloneListenSet(album.tracks[i].listenSet)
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

func buildMergePlan(source, targetState *analyzedAlbum, primaryTitle string, baseWarnings []Warning) AlbumMergePreview {
	matching := matchAlbumTracks(source, targetState)
	matched := matching.mergePairs
	unmatchedSource := matching.unmatchedSource
	unmatchedTarget := matching.unmatchedTarget
	details := AlbumMergePreview{
		SourceAlbumID:         source.data.ID,
		TargetAlbumID:         targetState.data.ID,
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
			pair.target.listenSet[listenedAt] = struct{}{}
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
	details.Warnings = uniqueWarnings(details.Warnings)

	for _, track := range unmatchedSource {
		moved := analyzedTrack{
			data:      track.data,
			keys:      track.keys,
			listenSet: cloneListenSet(track.listenSet),
		}
		targetState.tracks = append(targetState.tracks, moved)
	}
	return details
}

func aliasesToPreserve(source, target *analyzedAlbum, primaryTitle string) []string {
	candidates := make([]string, 0, len(source.data.Aliases)+2)
	candidates = append(candidates, source.data.Title)
	candidates = append(candidates, source.data.Aliases...)
	if target.data.Title != "" && target.data.Title != primaryTitle {
		candidates = append(candidates, target.data.Title)
	}
	aliases := make([]string, 0, len(candidates))
	for _, alias := range uniqueTitles(candidates) {
		if alias == primaryTitle {
			continue
		}
		aliases = append(aliases, alias)
	}
	return aliases
}

func redirectArtists(track *analyzedTrack, source *analyzedAlbum) []string {
	artists := make([]string, 0, len(track.data.Artists))
	for _, artist := range track.data.Artists {
		artists = append(artists, artist.Name)
	}
	artists = uniqueTitles(artists)
	if len(artists) > 0 {
		return artists
	}
	for _, artist := range source.data.Artists {
		artists = append(artists, artist.Name)
	}
	artists = uniqueTitles(artists)
	if len(artists) == 0 {
		return []string{""}
	}
	return artists
}

type redirectUniqueKey struct {
	sourceArtist string
	sourceTitle  string
	sourceAlbum  string
}

func buildRedirects(source *analyzedAlbum, targetBySource map[int32]int32) []RedirectPreview {
	seen := make(map[redirectUniqueKey]struct{})
	redirects := make([]RedirectPreview, 0)
	sourceAlbum := utils.NormalizeName(source.data.Title)
	displayAlbum := source.data.Title
	for i := range source.tracks {
		track := &source.tracks[i]
		targetID, ok := targetBySource[track.data.ID]
		if !ok {
			targetID = track.data.ID
		}
		titles := uniqueTitles(append([]string{track.data.Title}, track.data.Aliases...))
		artists := redirectArtists(track, source)
		for _, artist := range artists {
			normalizedArtist := utils.NormalizeName(artist)
			for _, title := range titles {
				normalizedTitle := utils.NormalizeName(title)
				key := redirectUniqueKey{
					sourceArtist: normalizedArtist,
					sourceTitle:  normalizedTitle,
					sourceAlbum:  sourceAlbum,
				}
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}
				redirects = append(redirects, RedirectPreview{
					SourceArtist:  normalizedArtist,
					SourceTitle:   normalizedTitle,
					SourceAlbum:   sourceAlbum,
					DisplayArtist: artist,
					DisplayTitle:  title,
					DisplayAlbum:  displayAlbum,
					TargetTrackID: targetID,
				})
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
		if redirects[i].SourceTitle != redirects[j].SourceTitle {
			return redirects[i].SourceTitle < redirects[j].SourceTitle
		}
		return redirects[i].SourceAlbum < redirects[j].SourceAlbum
	})
	return redirects
}

type MergePlanOptions struct {
	Mode           Mode
	SourceArtistID int32
	TargetArtistID int32
	PrimaryTitle   string
}

func PlanAlbumMerge(source, target *db.AlbumMergeData, options MergePlanOptions) AlbumMergePreview {
	if source == nil || target == nil {
		return AlbumMergePreview{}
	}
	src := newAnalyzedAlbum(source)
	tgt := newAnalyzedAlbum(target)
	primaryTitle := options.PrimaryTitle
	if strings.TrimSpace(primaryTitle) == "" {
		primaryTitle = target.Title
	}
	mode := options.Mode
	if mode == "" {
		mode = ModeAlbumMerge
	}
	opts := analyzedOptions{
		mode:           mode,
		sourceArtistID: options.SourceArtistID,
		targetArtistID: options.TargetArtistID,
		targetAlbumID:  target.ID,
	}
	baseWarnings := scoreAlbumPair(src, tgt, opts).warnings
	return buildMergePlan(src, tgt, primaryTitle, baseWarnings)
}
