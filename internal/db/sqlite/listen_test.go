package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func TestDeleteListenErrorConsistency(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00'), (2, 'two', x'00')`))
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (1)`))
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (1)`))
	require.NoError(t, s.Exec(`INSERT INTO tracks(id, release_id, duration) VALUES (1, 1, 100)`))
	require.NoError(t, s.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (1, 1000, 1, '')`))

	var listenID int32
	require.NoError(t, s.QueryRow(`SELECT id FROM listens WHERE track_id = 1`).Scan(&listenID))

	require.ErrorIs(t, s.DeleteListenByID(ctx, 1, listenID+100), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteListenByID(ctx, 2, listenID), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteListen(ctx, 1, 1, time.Unix(2000, 0)), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteListen(ctx, 2, 1, time.Unix(1000, 0)), db.ErrNotFound)

	require.NoError(t, s.DeleteListenByID(ctx, 1, listenID))
	require.ErrorIs(t, s.DeleteListenByID(ctx, 1, listenID), db.ErrNotFound)
}

func TestListenReadsAreInstallationWide(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00'), (2, 'two', x'00')`))
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(1000, 0), UserID: 1, Client: "one",
	}))
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(2000, 0), UserID: 2, Client: "two",
	}))

	// Single-user model: feed reads are installation-wide, not filtered by user_id.
	page, err := s.GetListensPaginated(ctx, db.GetItemsOpts{
		Limit:     10,
		Page:      1,
		Timeframe: db.Timeframe{Period: db.PeriodAllTime},
	})
	require.NoError(t, err)
	require.Len(t, page.Items, 2)
	assert.Equal(t, int64(2), page.TotalCount)

	first, err := s.GetFirstListenUnix(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1000), first)
}

func TestGetFirstListenUnixNotFound(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	_, err = s.GetFirstListenUnix(context.Background())
	require.ErrorIs(t, err, db.ErrNotFound)
}
