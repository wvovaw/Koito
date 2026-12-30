package duplicates_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/duplicates"
	"github.com/gabehf/koito/internal/models"
)

type dbRelease = db.ReleaseDuplicateData

type trackSpec struct {
	id       int32
	title    string
	duration int32
	listens  []int64
	aliases  []string
	artists  []int32
}

func artist(id int32) models.SimpleArtist {
	return models.SimpleArtist{ID: id, Name: fmt.Sprintf("Artist %d", id)}
}

func makeRelease(id int32, title string, artistIDs []int32, mbid *uuid.UUID, tracks ...trackSpec) *db.ReleaseDuplicateData {
	release := &db.ReleaseDuplicateData{
		ID:            id,
		Title:         title,
		MusicBrainzID: mbid,
		Artists:       nil,
	}
	for _, aid := range artistIDs {
		release.Artists = append(release.Artists, artist(aid))
	}
	for _, spec := range tracks {
		trackArtists := spec.artists
		if len(trackArtists) == 0 {
			trackArtists = artistIDs
		}
		track := db.ReleaseDuplicateTrackData{
			ID:          spec.id,
			Title:       spec.title,
			Duration:    spec.duration,
			ListenTimes: append([]int64{}, spec.listens...),
			Aliases:     append([]string{}, spec.aliases...),
		}
		for _, aid := range trackArtists {
			track.Artists = append(track.Artists, artist(aid))
		}
		release.Tracks = append(release.Tracks, track)
	}
	return release
}

func singleTrackRelease(id int32, title, trackTitle string, duration int32, listens ...int64) *db.ReleaseDuplicateData {
	return makeRelease(id, title, []int32{1}, nil, trackSpec{id: id * 100, title: trackTitle, duration: duration, listens: listens})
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

func albumPairPreview(from, to *db.ReleaseDuplicateData) duplicates.Preview {
	return duplicates.BuildPreview(duplicates.PreviewOptions{
		Mode:          duplicates.ModeAlbumMerge,
		FromReleaseID: from.ID,
		ToReleaseID:   to.ID,
		Releases:      []*db.ReleaseDuplicateData{from, to},
	})
}

func findPair(t *testing.T, preview duplicates.Preview, fromID, toID int32) duplicates.PairPreview {
	t.Helper()
	for _, pair := range preview.Pairs {
		if pair.FromReleaseID == fromID && pair.ToReleaseID == toID {
			return pair
		}
	}
	for _, pair := range preview.Pairs {
		if pair.FromReleaseID == toID && pair.ToReleaseID == fromID {
			return pair
		}
	}
	t.Fatalf("pair %d<->%d not found in %+v", fromID, toID, preview.Pairs)
	return duplicates.PairPreview{}
}

func releaseByID(preview duplicates.Preview, id int32) (duplicates.ReleasePreview, bool) {
	for _, release := range preview.Releases {
		if release.ID == id {
			return release, true
		}
	}
	return duplicates.ReleasePreview{}, false
}

func hasWarningCode(warnings []duplicates.Warning, code duplicates.WarningCode) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
