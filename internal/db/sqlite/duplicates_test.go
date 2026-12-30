package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestListReleaseDuplicatesScopeAndMetadata(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))

	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)

	releaseMBID := uuid.New()
	imageID := uuid.New()
	releaseA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:         "Album One",
		MusicBrainzID: releaseMBID,
		ArtistIDs:     []int32{artistA.ID},
		Image:         imageID,
		ImageSrc:      "https://example.test/cover.jpg",
		Aliases:       []string{"Alias One"},
	})
	require.NoError(t, err)
	releaseB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Album Two",
		ArtistIDs: []int32{artistB.ID},
	})
	require.NoError(t, err)
	releaseC, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Album Three",
		ArtistIDs: []int32{artistA.ID},
	})
	require.NoError(t, err)

	trackMBID := uuid.New()
	trackA, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:          "Track One",
		AlbumID:        releaseA.ID,
		ArtistIDs:      []int32{artistA.ID},
		RecordingMbzID: trackMBID,
		Duration:       123,
		Aliases:        []string{"Track Alias"},
	})
	require.NoError(t, err)
	trackB, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Track Two",
		AlbumID:   releaseB.ID,
		ArtistIDs: []int32{artistB.ID},
	})
	require.NoError(t, err)
	_, err = s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Track Three",
		AlbumID:   releaseC.ID,
		ArtistIDs: []int32{artistA.ID},
	})
	require.NoError(t, err)

	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: trackA.ID, Time: time.Unix(200, 0), UserID: 1}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: trackA.ID, Time: time.Unix(100, 0), UserID: 1}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{TrackID: trackB.ID, Time: time.Unix(300, 0), UserID: 1}))

	t.Run("release ids scope", func(t *testing.T) {
		releases, err := s.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{
			ReleaseIDs: []int32{releaseB.ID, releaseA.ID},
		})
		require.NoError(t, err)
		require.Len(t, releases, 2)
		assert.Equal(t, releaseA.ID, releases[0].ID)
		assert.Equal(t, "Album One", releases[0].Title)
		require.NotNil(t, releases[0].MusicBrainzID)
		assert.Equal(t, releaseMBID, *releases[0].MusicBrainzID)
		assert.Contains(t, releases[0].Image.Small, imageID.String())
		assert.Equal(t, []string{"Alias One"}, releases[0].Aliases)
		require.Len(t, releases[0].Artists, 1)
		assert.Equal(t, artistA.ID, releases[0].Artists[0].ID)
		require.Len(t, releases[0].Tracks, 1)
		track := releases[0].Tracks[0]
		assert.Equal(t, trackA.ID, track.ID)
		assert.Equal(t, "Track One", track.Title)
		require.NotNil(t, track.MusicBrainzID)
		assert.Equal(t, trackMBID, *track.MusicBrainzID)
		assert.Equal(t, int32(123), track.Duration)
		assert.Equal(t, []string{"Track Alias"}, track.Aliases)
		require.Len(t, track.Artists, 1)
		assert.Equal(t, artistA.ID, track.Artists[0].ID)
		assert.Equal(t, []int64{100, 200}, track.ListenTimes)

		assert.Equal(t, releaseB.ID, releases[1].ID)
		require.Len(t, releases[1].Tracks, 1)
		assert.Equal(t, []int64{300}, releases[1].Tracks[0].ListenTimes)
	})

	t.Run("artist ids scope", func(t *testing.T) {
		releases, err := s.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{
			ArtistIDs: []int32{artistA.ID},
		})
		require.NoError(t, err)
		require.Len(t, releases, 2)
		assert.Equal(t, releaseA.ID, releases[0].ID)
		assert.Equal(t, releaseC.ID, releases[1].ID)
	})

	t.Run("multiple artists deduplicate releases", func(t *testing.T) {
		releases, err := s.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{
			ArtistIDs: []int32{artistA.ID, artistB.ID},
		})
		require.NoError(t, err)
		require.Len(t, releases, 3)
	})

	t.Run("missing scope errors", func(t *testing.T) {
		_, err := s.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{})
		require.Error(t, err)
	})

	t.Run("unknown release ids return empty", func(t *testing.T) {
		releases, err := s.ListReleaseDuplicates(ctx, db.ReleaseDuplicateOpts{ReleaseIDs: []int32{9999}})
		require.NoError(t, err)
		assert.Empty(t, releases)
	})
}
