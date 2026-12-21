package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func bucketTotal(buckets []db.InterestBucket) int64 {
	var total int64
	for _, bucket := range buckets {
		total += bucket.ListenCount
	}
	return total
}

func TestGetInterest(t *testing.T) {
	ctx := context.Background()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'one', x'00')`))
	artistA, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist A"})
	require.NoError(t, err)
	artistB, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Artist B"})
	require.NoError(t, err)
	albumA, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album A", ArtistIDs: []int32{artistA.ID}})
	require.NoError(t, err)
	albumB, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album B", ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)
	track1, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 1", AlbumID: albumA.ID, ArtistIDs: []int32{artistA.ID}})
	require.NoError(t, err)
	track2, err := s.SaveTrack(ctx, db.SaveTrackOpts{Title: "Track 2", AlbumID: albumB.ID, ArtistIDs: []int32{artistB.ID}})
	require.NoError(t, err)

	t.Run("validation", func(t *testing.T) {
		_, err := s.GetInterest(ctx, db.GetInterestOpts{ArtistID: artistA.ID})
		require.ErrorContains(t, err, "bucket count")
		_, err = s.GetInterest(ctx, db.GetInterestOpts{Buckets: 4})
		require.ErrorContains(t, err, "artist id, album id, or track id")
	})

	t.Run("empty history returns zero buckets", func(t *testing.T) {
		buckets, err := s.GetInterest(ctx, db.GetInterestOpts{Buckets: 4, ArtistID: artistA.ID})
		require.NoError(t, err)
		require.Len(t, buckets, 4)
		for _, bucket := range buckets {
			assert.Zero(t, bucket.ListenCount)
			assert.True(t, bucket.BucketStart.Equal(bucket.BucketEnd))
		}
	})

	now := time.Now().Unix()
	listens := []struct {
		track int32
		at    int64
	}{
		{track1.ID, now - 1000},
		{track1.ID, now - 700},
		{track1.ID, now - 300},
		{track2.ID, now - 10},
		{track2.ID, now - 5},
	}
	for _, listen := range listens {
		require.NoError(t, s.SaveListen(ctx, db.SaveListenOpts{
			TrackID: listen.track, Time: time.Unix(listen.at, 0), UserID: 1,
		}))
	}

	t.Run("buckets across history", func(t *testing.T) {
		buckets, err := s.GetInterest(ctx, db.GetInterestOpts{Buckets: 4, TrackID: track1.ID})
		require.NoError(t, err)
		require.Len(t, buckets, 4)

		gotCounts := make([]int64, 0, len(buckets))
		for _, bucket := range buckets {
			gotCounts = append(gotCounts, bucket.ListenCount)
			assert.False(t, bucket.BucketStart.After(bucket.BucketEnd))
		}
		assert.Equal(t, []int64{1, 1, 1, 0}, gotCounts)
		assert.Equal(t, time.Unix(now-1000, 0).UTC(), buckets[0].BucketStart)
		for i := 1; i < len(buckets); i++ {
			assert.Equal(t, buckets[i-1].BucketEnd, buckets[i].BucketStart)
		}
	})

	t.Run("filters restrict history", func(t *testing.T) {
		tests := []struct {
			name string
			opts db.GetInterestOpts
			want int64
		}{
			{name: "all tracks", opts: db.GetInterestOpts{Buckets: 4, ArtistID: artistA.ID}, want: 3},
			{name: "artist B", opts: db.GetInterestOpts{Buckets: 4, ArtistID: artistB.ID}, want: 2},
			{name: "album A", opts: db.GetInterestOpts{Buckets: 4, AlbumID: albumA.ID}, want: 3},
			{name: "album B", opts: db.GetInterestOpts{Buckets: 4, AlbumID: albumB.ID}, want: 2},
			{name: "track 1", opts: db.GetInterestOpts{Buckets: 4, TrackID: track1.ID}, want: 3},
			{name: "track 2", opts: db.GetInterestOpts{Buckets: 4, TrackID: track2.ID}, want: 2},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				buckets, err := s.GetInterest(ctx, tt.opts)
				require.NoError(t, err)
				require.Len(t, buckets, tt.opts.Buckets)
				assert.Equal(t, tt.want, bucketTotal(buckets))
			})
		}
	})
}
