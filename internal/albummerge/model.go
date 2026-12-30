package albummerge

import (
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type analyzedTrack struct {
	data      *db.AlbumMergeTrackData
	keys      TitleKeys
	listenSet map[int64]struct{}
}

func (t *analyzedTrack) listenCount() int64 {
	return int64(len(t.data.ListenTimes))
}

type analyzedAlbum struct {
	data        *db.AlbumMergeData
	keys        TitleKeys
	tracks      []analyzedTrack
	listenCount int64
	artistIDs   map[int32]struct{}
}

type analyzedOptions struct {
	mode           Mode
	sourceArtistID int32
	targetArtistID int32
	targetAlbumID  int32
}

func newAnalyzedAlbum(data *db.AlbumMergeData) *analyzedAlbum {
	album := &analyzedAlbum{
		data:      data,
		keys:      NormalizeTitle(data.Title),
		artistIDs: make(map[int32]struct{}, len(data.Artists)),
	}
	for _, artist := range data.Artists {
		album.artistIDs[artist.ID] = struct{}{}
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
		album.tracks = append(album.tracks, track)
		album.listenCount += track.listenCount()
	}
	return album
}

func (a *analyzedAlbum) belongsToTargetArtist(opts analyzedOptions) bool {
	if opts.mode != ModeArtistMerge || opts.targetArtistID == 0 {
		return false
	}
	_, ok := a.artistIDs[opts.targetArtistID]
	return ok
}

func albumPreview(album *analyzedAlbum) AlbumPreview {
	preview := AlbumPreview{
		ID:            album.data.ID,
		Title:         album.data.Title,
		MusicBrainzID: album.data.MusicBrainzID,
		Image:         album.data.Image,
		Artists:       artistRefs(album.data.Artists),
		Aliases:       append([]string{}, album.data.Aliases...),
		ListenCount:   album.listenCount,
		Tracks:        make([]TrackPreview, 0, len(album.tracks)),
	}
	for i := range album.tracks {
		preview.Tracks = append(preview.Tracks, trackPreview(&album.tracks[i]))
	}
	return preview
}

func trackPreview(track *analyzedTrack) TrackPreview {
	return TrackPreview{
		ID:            track.data.ID,
		Title:         track.data.Title,
		MusicBrainzID: track.data.MusicBrainzID,
		Duration:      track.data.Duration,
		Aliases:       append([]string{}, track.data.Aliases...),
		Artists:       artistRefs(track.data.Artists),
		ListenCount:   track.listenCount(),
	}
}

func artistRefs(artists []models.SimpleArtist) []ArtistRef {
	out := make([]ArtistRef, 0, len(artists))
	for _, artist := range artists {
		out = append(out, ArtistRef{ID: artist.ID, Name: artist.Name})
	}
	return out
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

func hasMBID(id *uuid.UUID) bool {
	return id != nil && *id != uuid.Nil
}

func mbidsConflict(a, b *uuid.UUID) bool {
	return hasMBID(a) && hasMBID(b) && *a != *b
}
