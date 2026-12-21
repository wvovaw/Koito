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

func TestGetExportPageCursorAndLimit(t *testing.T) {
	s := newCatalogTestDB(t)
	ctx := context.Background()
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'alice', x'00'), (2, 'bob', x'00')`))

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist", Aliases: []string{"Artist Alias"}})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}, Aliases: []string{"Album Alias"}})
	require.NoError(t, err)
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track 1", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Duration: 100, Aliases: []string{"Track Alias"},
	})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track 2", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}, Duration: 200,
	})
	require.NoError(t, err)

	for _, l := range []struct {
		track  int32
		at     int64
		userID int32
		client string
	}{
		{track1.ID, 100, 1, "c1"},
		{track1.ID, 200, 1, ""},
		{track2.ID, 200, 1, "c2"},
		{track2.ID, 150, 2, "other"},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: l.track, Time: time.Unix(l.at, 0), UserID: l.userID, Client: l.client,
		}))
	}

	page1, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID: 1, ListenedAt: time.Unix(0, 0), TrackID: 0, Limit: 2,
	})
	require.NoError(t, err)
	require.Len(t, page1, 2)
	assert.Equal(t, track1.ID, page1[0].TrackID)
	assert.Equal(t, time.Unix(100, 0).UTC(), page1[0].ListenedAt)
	require.NotNil(t, page1[0].Client)
	assert.Equal(t, "c1", *page1[0].Client)
	assert.Len(t, page1[0].TrackAliases, 2)
	assert.Len(t, page1[0].ReleaseAliases, 2)
	require.Len(t, page1[0].Artists, 1)
	assert.Len(t, page1[0].Artists[0].Aliases, 2)

	assert.Equal(t, track1.ID, page1[1].TrackID)
	assert.Equal(t, time.Unix(200, 0).UTC(), page1[1].ListenedAt)
	assert.Nil(t, page1[1].Client, "empty client is exported as nil")

	page2, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID:     1,
		ListenedAt: page1[1].ListenedAt,
		TrackID:    page1[1].TrackID,
		Limit:      2,
	})
	require.NoError(t, err)
	require.Len(t, page2, 1)
	assert.Equal(t, track2.ID, page2[0].TrackID)
	assert.Equal(t, time.Unix(200, 0).UTC(), page2[0].ListenedAt)
	require.NotNil(t, page2[0].Client)
	assert.Equal(t, "c2", *page2[0].Client)

	page3, err := s.GetExportPage(ctx, db.GetExportPageOpts{
		UserID:     1,
		ListenedAt: page2[0].ListenedAt,
		TrackID:    page2[0].TrackID,
		Limit:      2,
	})
	require.NoError(t, err)
	assert.NotNil(t, page3)
	assert.Empty(t, page3)
}
