package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func TestSaveListenValidationAndIdempotency(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)
	track, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track", AlbumID: album.ID, ArtistIDs: []int32{artist.ID}})
	require.NoError(t, err)

	err = s.SaveListen(ctx, db.SaveListenOpts{Time: time.Unix(100, 0), UserID: 1})
	require.ErrorContains(t, err, "TrackID missing")

	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1, Client: "first",
	}))
	// Duplicate (track, timestamp) is ignored, preserving the first row.
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, Time: time.Unix(100, 0), UserID: 1, Client: "second",
	}))
	count, err := s.Count(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, track.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
	var client string
	require.NoError(t, s.QueryRow(`SELECT client FROM listens WHERE track_id = ? AND listened_at = 100`, track.ID).Scan(&client))
	assert.Equal(t, "first", client)

	err = s.SaveListen(ctx, db.SaveListenOpts{TrackID: 999, Time: time.Unix(200, 0), UserID: 1})
	require.ErrorContains(t, err, "FOREIGN KEY constraint failed")
	err = s.SaveListen(ctx, db.SaveListenOpts{TrackID: track.ID, Time: time.Unix(200, 0), UserID: 999})
	require.ErrorContains(t, err, "FOREIGN KEY constraint failed")

	before := time.Now().Add(-2 * time.Second).Unix()
	after := time.Now().Add(2 * time.Second).Unix()
	require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
		TrackID: track.ID, UserID: 1, Client: "now",
	}))
	var listenedAt int64
	require.NoError(t, s.QueryRow(`SELECT listened_at FROM listens WHERE client = 'now'`).Scan(&listenedAt))
	assert.GreaterOrEqual(t, listenedAt, before)
	assert.LessOrEqual(t, listenedAt, after)
}

func TestGetListensPaginatedFiltersAndPagination(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	albumImage := uuid.New()
	albumA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title: "Album A", ArtistIDs: []int32{artistA.ID}, Image: albumImage, ImageSrc: "https://example.test/a.jpg",
	})
	require.NoError(t, err)
	albumB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album B", ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 1", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title: "Track 2", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID, artistB.ID},
	})
	require.NoError(t, err)
	track3, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 3", AlbumID: albumB.ID, ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)

	for _, listen := range []struct {
		track  int32
		time   int64
		client string
	}{
		{track1.ID, 100, "a"},
		{track1.ID, 300, "b"},
		{track1.ID, 500, "c"},
		{track2.ID, 200, "d"},
		{track2.ID, 400, "e"},
		{track3.ID, 600, "f"},
		{track3.ID, 700, "g"},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: listen.track, Time: time.Unix(listen.time, 0), UserID: 1, Client: listen.client,
		}))
	}

	allTime := db.Timeframe{Period: db.PeriodAllTime}
	itemTimes := func(page *db.PaginatedResponse[*models.Listen]) []int64 {
		t.Helper()
		times := make([]int64, 0, len(page.Items))
		for _, item := range page.Items {
			times = append(times, item.Time.Unix())
		}
		return times
	}

	t.Run("default limit and descending order", func(t *testing.T) {
		page, err := s.GetListensPaginated(ctx, db.GetItemsOpts{Limit: 0, Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		require.Equal(t, int32(20), page.ItemsPerPage)
		require.Equal(t, int32(1), page.CurrentPage)
		require.Equal(t, int64(7), page.TotalCount)
		assert.False(t, page.HasNextPage)
		require.Len(t, page.Items, 7)
		assert.Equal(t, []int64{700, 600, 500, 400, 300, 200, 100}, itemTimes(page))

		byTrack := make(map[int32]*models.Listen)
		for _, item := range page.Items {
			byTrack[item.Track.ID] = item
		}
		require.Len(t, byTrack[track2.ID].Track.Artists, 2)
		assert.Equal(t, "Artist A", byTrack[track2.ID].Track.Artists[0].Name)
		assert.Equal(t, "Artist B", byTrack[track2.ID].Track.Artists[1].Name)
		assert.Contains(t, byTrack[track1.ID].Track.Image.Small, albumImage.String())
		assert.Contains(t, byTrack[track3.ID].Track.Image.Small, uuid.Nil.String())
	})

	t.Run("pagination metadata", func(t *testing.T) {
		page, err := s.GetListensPaginated(ctx, db.GetItemsOpts{Limit: 3, Page: 1, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(7), page.TotalCount)
		assert.Equal(t, int32(3), page.ItemsPerPage)
		assert.Equal(t, int32(1), page.CurrentPage)
		assert.True(t, page.HasNextPage)
		assert.Equal(t, []int64{700, 600, 500}, itemTimes(page))

		page, err = s.GetListensPaginated(ctx, db.GetItemsOpts{Limit: 3, Page: 2, Timeframe: allTime})
		require.NoError(t, err)
		assert.True(t, page.HasNextPage)
		assert.Equal(t, []int64{400, 300, 200}, itemTimes(page))

		page, err = s.GetListensPaginated(ctx, db.GetItemsOpts{Limit: 3, Page: 3, Timeframe: allTime})
		require.NoError(t, err)
		assert.False(t, page.HasNextPage)
		assert.Equal(t, []int64{100}, itemTimes(page))

		page, err = s.GetListensPaginated(ctx, db.GetItemsOpts{Limit: 3, Page: 4, Timeframe: allTime})
		require.NoError(t, err)
		assert.Equal(t, int64(7), page.TotalCount)
		assert.False(t, page.HasNextPage)
		assert.NotNil(t, page.Items)
		assert.Empty(t, page.Items)
	})

	t.Run("filters", func(t *testing.T) {
		tests := []struct {
			name  string
			opts  db.GetItemsOpts
			times []int64
		}{
			{
				name:  "track",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, TrackID: int(track1.ID)},
				times: []int64{500, 300, 100},
			},
			{
				name:  "album a",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, AlbumID: int(albumA.ID)},
				times: []int64{500, 400, 300, 200, 100},
			},
			{
				name:  "album b",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, AlbumID: int(albumB.ID)},
				times: []int64{700, 600},
			},
			{
				name:  "artist a",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, ArtistID: int(artistA.ID)},
				times: []int64{500, 400, 300, 200, 100},
			},
			{
				name:  "artist b",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, ArtistID: int(artistB.ID)},
				times: []int64{700, 600, 400, 200},
			},
			{
				name:  "fixed range inclusive",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: db.Timeframe{FromUnix: 200, ToUnix: 400}},
				times: []int64{400, 300, 200},
			},
			{
				name:  "no matches",
				opts:  db.GetItemsOpts{Limit: 10, Page: 1, Timeframe: allTime, TrackID: 9999},
				times: []int64{},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				page, err := s.GetListensPaginated(ctx, tt.opts)
				require.NoError(t, err)
				assert.Equal(t, int64(len(tt.times)), page.TotalCount)
				assert.Equal(t, tt.times, itemTimes(page))
				if len(tt.times) == 0 {
					assert.NotNil(t, page.Items)
				}
			})
		}
	})
}

func TestListenDeleteValidation(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.ErrorContains(t, s.DeleteListen(ctx, 0, 1, time.Unix(100, 0)), "userID")
	require.ErrorContains(t, s.DeleteListen(ctx, 1, 0, time.Unix(100, 0)), "trackId")
	require.ErrorContains(t, s.DeleteListenByID(ctx, 0, 1), "userID")
	require.ErrorContains(t, s.DeleteListenByID(ctx, 1, 0), "id")
}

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
