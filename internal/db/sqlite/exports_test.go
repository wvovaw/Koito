package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestGetExportPageFiltersByOwner(t *testing.T) {
	ctx := context.Background()
	s := newUserTestDB(t)
	alice := saveTestUser(t, s, "alice", "password123", "")
	bob := saveTestUser(t, s, "bob", "password123", "")

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)

	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(1000, 0), UserID: alice.ID, Client: "alice-client",
	}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(2000, 0), UserID: bob.ID, Client: "bob-client",
	}))

	opts := db.GetExportPageOpts{ListenedAt: time.Unix(0, 0), TrackID: 0, Limit: 100}

	aliceItems, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID: alice.ID, ListenedAt: opts.ListenedAt, TrackID: opts.TrackID, Limit: opts.Limit,
	})
	require.NoError(t, err)
	require.Len(t, aliceItems, 1)
	assert.Equal(t, alice.ID, aliceItems[0].UserID)
	assert.Equal(t, track.ID, aliceItems[0].TrackID)
	assert.Equal(t, time.Unix(1000, 0).UTC(), aliceItems[0].ListenedAt)
	require.NotNil(t, aliceItems[0].Client)
	assert.Equal(t, "alice-client", *aliceItems[0].Client)

	bobItems, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID: bob.ID, ListenedAt: opts.ListenedAt, TrackID: opts.TrackID, Limit: opts.Limit,
	})
	require.NoError(t, err)
	require.Len(t, bobItems, 1)
	assert.Equal(t, bob.ID, bobItems[0].UserID)
	assert.Equal(t, time.Unix(2000, 0).UTC(), bobItems[0].ListenedAt)

	missingItems, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID: alice.ID + bob.ID + 1000, ListenedAt: opts.ListenedAt, TrackID: opts.TrackID, Limit: opts.Limit,
	})
	require.NoError(t, err)
	assert.Empty(t, missingItems)
}
