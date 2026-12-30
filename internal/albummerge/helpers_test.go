package albummerge_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/albummerge"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type dbAlbum = db.AlbumMergeData

type trackSpec struct {
	id       int32
	title    string
	mbid     *uuid.UUID
	duration int32
	listens  []int64
	aliases  []string
	artists  []int32
}

func artist(id int32) models.SimpleArtist {
	return models.SimpleArtist{ID: id, Name: fmt.Sprintf("Artist %d", id)}
}

func makeAlbum(id int32, title string, artistIDs []int32, mbid *uuid.UUID, tracks ...trackSpec) *db.AlbumMergeData {
	album := &db.AlbumMergeData{
		ID:            id,
		Title:         title,
		MusicBrainzID: mbid,
	}
	for _, aid := range artistIDs {
		album.Artists = append(album.Artists, artist(aid))
	}
	for _, spec := range tracks {
		trackArtists := spec.artists
		if len(trackArtists) == 0 {
			trackArtists = artistIDs
		}
		track := db.AlbumMergeTrackData{
			ID:            spec.id,
			Title:         spec.title,
			MusicBrainzID: spec.mbid,
			Duration:      spec.duration,
			ListenTimes:   append([]int64{}, spec.listens...),
			Aliases:       append([]string{}, spec.aliases...),
		}
		for _, aid := range trackArtists {
			track.Artists = append(track.Artists, artist(aid))
		}
		album.Tracks = append(album.Tracks, track)
	}
	return album
}

func singleTrackAlbum(id int32, title, trackTitle string, duration int32, listens ...int64) *db.AlbumMergeData {
	return makeAlbum(id, title, []int32{1}, nil, trackSpec{id: id * 100, title: trackTitle, duration: duration, listens: listens})
}

func tracksWithPrefix(prefix int32, titles ...string) []trackSpec {
	tracks := make([]trackSpec, 0, len(titles))
	for i, title := range titles {
		tracks = append(tracks, trackSpec{id: prefix + int32(i) + 1, title: title})
	}
	return tracks
}

func withListenCount(tracks []trackSpec, start int64, total int) []trackSpec {
	out := make([]trackSpec, len(tracks))
	copy(out, tracks)
	if len(out) == 0 {
		return out
	}
	for i := 0; i < total; i++ {
		index := i % len(out)
		out[index].listens = append(out[index].listens, start+int64(i))
	}
	return out
}

func albumPairPreview(source, target *db.AlbumMergeData) albummerge.Preview {
	return albummerge.BuildPreview(albummerge.PreviewOptions{
		Mode:          albummerge.ModeAlbumMerge,
		SourceAlbumID: source.ID,
		TargetAlbumID: target.ID,
		Albums:        []*db.AlbumMergeData{source, target},
	})
}

func findPair(t *testing.T, preview albummerge.Preview, firstID, secondID int32) albummerge.PairPreview {
	t.Helper()
	for _, pair := range preview.Pairs {
		if pair.SourceAlbumID == firstID && pair.TargetAlbumID == secondID {
			return pair
		}
	}
	for _, pair := range preview.Pairs {
		if pair.SourceAlbumID == secondID && pair.TargetAlbumID == firstID {
			return pair
		}
	}
	t.Fatalf("pair %d<->%d not found in %+v", firstID, secondID, preview.Pairs)
	return albummerge.PairPreview{}
}

func albumByID(preview albummerge.Preview, id int32) (albummerge.AlbumPreview, bool) {
	for _, album := range preview.Albums {
		if album.ID == id {
			return album, true
		}
	}
	return albummerge.AlbumPreview{}, false
}

func hasWarningCode(warnings []albummerge.Warning, code albummerge.WarningCode) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
