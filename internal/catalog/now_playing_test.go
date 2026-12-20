package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

func TestSubmitListen_NowPlayingUsesInjectedCache(t *testing.T) {
	store := newTestDB()
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)

	err := catalog.SubmitListen(context.Background(), store, catalog.SubmitListenOpts{
		MbzCaller:       &mbz.MbzErrorCaller{},
		Artist:          "Now Artist",
		TrackTitle:      "Now Track",
		Time:            time.Now(),
		UserID:          1,
		IsNowPlaying:    true,
		SkipSaveListen:  true,
		NowPlayingCache: cache,
	})
	require.NoError(t, err)

	val, ok := cache.Get("1")
	require.True(t, ok)
	_, ok = val.(int32)
	require.True(t, ok, "cached now-playing value must be the track id")

	other := memkv.NewStore(time.Minute)
	t.Cleanup(other.Close)
	_, ok = other.Get("1")
	require.False(t, ok, "now-playing cache must not be shared")
}

func TestSubmitListen_NowPlayingNilCacheSafe(t *testing.T) {
	store := newTestDB()

	require.NotPanics(t, func() {
		err := catalog.SubmitListen(context.Background(), store, catalog.SubmitListenOpts{
			MbzCaller:      &mbz.MbzErrorCaller{},
			Artist:         "Now Artist",
			TrackTitle:     "Now Track",
			Time:           time.Now(),
			UserID:         1,
			IsNowPlaying:   true,
			SkipSaveListen: true,
		})
		require.NoError(t, err)
	})
}
