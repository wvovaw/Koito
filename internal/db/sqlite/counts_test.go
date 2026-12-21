package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type countsFixture struct {
	store                  *Sqlite
	artistA, artistB       *models.Artist
	albumA, albumB         *models.Album
	track1, track2, track3 *models.Track
	allTime                db.Timeframe
	range100To400          db.Timeframe
	range400Only           db.Timeframe
}

func newCountsFixture(t *testing.T) *countsFixture {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00'), (2, 'two', x'00')`))
	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	albumA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album A", ArtistIDs: []int32{artistA.ID}})
	require.NoError(t, err)
	albumB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album B", ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 1", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}, Duration: 100})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 2", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}, Duration: 200})
	require.NoError(t, err)
	track3, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 3", AlbumID: albumB.ID, ArtistIDs: []int32{artistB.ID}, Duration: 300})
	require.NoError(t, err)

	for _, listen := range []struct {
		track  int32
		unix   int64
		userID int32
	}{
		{track1.ID, 100, 1},
		{track1.ID, 200, 2},
		{track2.ID, 300, 1},
		{track3.ID, 400, 1},
		{track3.ID, 500, 2},
	} {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: listen.track, Time: time.Unix(listen.unix, 0), UserID: listen.userID,
		}))
	}
	return &countsFixture{
		store:         s,
		artistA:       artistA,
		artistB:       artistB,
		albumA:        albumA,
		albumB:        albumB,
		track1:        track1,
		track2:        track2,
		track3:        track3,
		allTime:       db.Timeframe{Period: db.PeriodAllTime},
		range100To400: db.Timeframe{FromUnix: 100, ToUnix: 400},
		range400Only:  db.Timeframe{FromUnix: 400, ToUnix: 400},
	}
}

func TestCountsAndStats(t *testing.T) {
	f := newCountsFixture(t)
	s := f.store
	ctx := context.Background()

	t.Run("total counts", func(t *testing.T) {
		count, err := s.CountListens(ctx, f.allTime)
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
		count, err = s.CountListens(ctx, f.range100To400)
		require.NoError(t, err)
		assert.Equal(t, int64(4), count)
		count, err = s.CountListens(ctx, f.range400Only)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)

		seconds, err := s.CountTimeListened(ctx, f.allTime)
		require.NoError(t, err)
		assert.Equal(t, int64(1000), seconds)
		seconds, err = s.CountTimeListened(ctx, f.range100To400)
		require.NoError(t, err)
		assert.Equal(t, int64(700), seconds)

		artists, err := s.CountArtists(ctx, f.allTime)
		require.NoError(t, err)
		assert.Equal(t, int64(2), artists)
		albums, err := s.CountAlbums(ctx, f.allTime)
		require.NoError(t, err)
		assert.Equal(t, int64(2), albums)
		tracks, err := s.CountTracks(ctx, f.allTime)
		require.NoError(t, err)
		assert.Equal(t, int64(3), tracks)

		artists, err = s.CountArtists(ctx, f.range400Only)
		require.NoError(t, err)
		assert.Equal(t, int64(1), artists)
		albums, err = s.CountAlbums(ctx, f.range400Only)
		require.NoError(t, err)
		assert.Equal(t, int64(1), albums)
		tracks, err = s.CountTracks(ctx, f.range400Only)
		require.NoError(t, err)
		assert.Equal(t, int64(1), tracks)
	})

	t.Run("new counts", func(t *testing.T) {
		tests := []struct {
			name                    string
			timeframe               db.Timeframe
			artists, albums, tracks int64
		}{
			{name: "all", timeframe: f.allTime, artists: 2, albums: 2, tracks: 3},
			{name: "first day only", timeframe: db.Timeframe{FromUnix: 100, ToUnix: 100}, artists: 1, albums: 1, tracks: 1},
			{name: "middle listen", timeframe: db.Timeframe{FromUnix: 300, ToUnix: 300}, artists: 0, albums: 0, tracks: 1},
			{name: "late range", timeframe: db.Timeframe{FromUnix: 300, ToUnix: 500}, artists: 1, albums: 1, tracks: 2},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				artists, err := s.CountNewArtists(ctx, tt.timeframe)
				require.NoError(t, err)
				assert.Equal(t, tt.artists, artists)
				albums, err := s.CountNewAlbums(ctx, tt.timeframe)
				require.NoError(t, err)
				assert.Equal(t, tt.albums, albums)
				tracks, err := s.CountNewTracks(ctx, tt.timeframe)
				require.NoError(t, err)
				assert.Equal(t, tt.tracks, tracks)
			})
		}
	})

	t.Run("counts to item", func(t *testing.T) {
		tests := []struct {
			name        string
			opts        db.TimeListenedOpts
			wantCount   int64
			wantSeconds int64
		}{
			{
				name:        "artist A",
				opts:        db.TimeListenedOpts{Timeframe: f.allTime, ArtistID: f.artistA.ID},
				wantCount:   3,
				wantSeconds: 400,
			},
			{
				name:        "artist B in range",
				opts:        db.TimeListenedOpts{Timeframe: f.range100To400, ArtistID: f.artistB.ID},
				wantCount:   1,
				wantSeconds: 300,
			},
			{
				name:        "album A",
				opts:        db.TimeListenedOpts{Timeframe: f.allTime, AlbumID: f.albumA.ID},
				wantCount:   3,
				wantSeconds: 400,
			},
			{
				name:        "album B",
				opts:        db.TimeListenedOpts{Timeframe: f.allTime, AlbumID: f.albumB.ID},
				wantCount:   2,
				wantSeconds: 600,
			},
			{
				name:        "track 1",
				opts:        db.TimeListenedOpts{Timeframe: f.allTime, TrackID: f.track1.ID},
				wantCount:   2,
				wantSeconds: 200,
			},
			{
				name:        "track 2",
				opts:        db.TimeListenedOpts{Timeframe: f.allTime, TrackID: f.track2.ID},
				wantCount:   1,
				wantSeconds: 200,
			},
			{
				name:        "track 3 range",
				opts:        db.TimeListenedOpts{Timeframe: f.range100To400, TrackID: f.track3.ID},
				wantCount:   1,
				wantSeconds: 300,
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				count, err := s.CountListensToItem(ctx, tt.opts)
				require.NoError(t, err)
				assert.Equal(t, tt.wantCount, count)
				seconds, err := s.CountTimeListenedToItem(ctx, tt.opts)
				require.NoError(t, err)
				assert.Equal(t, tt.wantSeconds, seconds)
			})
		}

		_, err := s.CountListensToItem(ctx, db.TimeListenedOpts{Timeframe: f.allTime})
		require.ErrorContains(t, err, "an id must be provided")
		_, err = s.CountTimeListenedToItem(ctx, db.TimeListenedOpts{Timeframe: f.allTime})
		require.ErrorContains(t, err, "an id must be provided")
	})

	t.Run("item stats", func(t *testing.T) {
		artistStats, err := s.GetArtistStats(ctx, f.allTime, []int32{f.artistA.ID, f.artistB.ID, 999})
		require.NoError(t, err)
		assert.Equal(t, map[int32]db.ItemStats{
			f.artistA.ID: {ListenCount: 3, TimeListened: 400},
			f.artistB.ID: {ListenCount: 2, TimeListened: 600},
		}, artistStats)

		albumStats, err := s.GetAlbumStats(ctx, f.range100To400, []int32{f.albumA.ID, f.albumB.ID, 999})
		require.NoError(t, err)
		assert.Equal(t, map[int32]db.ItemStats{
			f.albumA.ID: {ListenCount: 3, TimeListened: 400},
			f.albumB.ID: {ListenCount: 1, TimeListened: 300},
		}, albumStats)

		trackStats, err := s.GetTrackStats(ctx, f.allTime, []int32{f.track1.ID, f.track2.ID, f.track3.ID, 999})
		require.NoError(t, err)
		assert.Equal(t, map[int32]db.ItemStats{
			f.track1.ID: {ListenCount: 2, TimeListened: 200},
			f.track2.ID: {ListenCount: 1, TimeListened: 200},
			f.track3.ID: {ListenCount: 2, TimeListened: 600},
		}, trackStats)

		emptyArtists, err := s.GetArtistStats(ctx, f.allTime, nil)
		require.NoError(t, err)
		assert.NotNil(t, emptyArtists)
		assert.Empty(t, emptyArtists)
		emptyAlbums, err := s.GetAlbumStats(ctx, f.allTime, nil)
		require.NoError(t, err)
		assert.NotNil(t, emptyAlbums)
		assert.Empty(t, emptyAlbums)
		emptyTracks, err := s.GetTrackStats(ctx, f.allTime, nil)
		require.NoError(t, err)
		assert.NotNil(t, emptyTracks)
		assert.Empty(t, emptyTracks)
	})
}
