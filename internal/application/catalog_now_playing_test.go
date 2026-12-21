package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

func TestSubmitListen_NowPlayingUsesInjectedCache(t *testing.T) {
	store := newTestDB()
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)

	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: &mbz.MbzErrorCaller{},
		Cache:       cache,
	})
	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:         "Now Artist",
		TrackTitle:     "Now Track",
		Time:           time.Now(),
		UserID:         1,
		IsNowPlaying:   true,
		SkipSaveListen: true,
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

func TestSubmitListen_NowPlayingUsesSingleUserKey(t *testing.T) {
	store := newTestDB()
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)

	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  store,
		MusicBrainz: &mbz.MbzErrorCaller{},
		Cache:       cache,
	})
	// Even a non-default owner ID writes to the single global now-playing slot.
	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:         "Now Artist",
		TrackTitle:     "Now Track",
		Time:           time.Now(),
		UserID:         5,
		IsNowPlaying:   true,
		SkipSaveListen: true,
	})
	require.NoError(t, err)

	val, ok := cache.Get("1")
	require.True(t, ok)
	_, ok = val.(int32)
	require.True(t, ok, "cached now-playing value must be the track id")
	_, ok = cache.Get("5")
	require.False(t, ok, "now-playing must not be keyed by user id")
}

func TestSubmitListen_NowPlayingNilCacheSafe(t *testing.T) {
	store := newTestDB()

	require.NotPanics(t, func() {
		svc := application.NewCatalogService(application.CatalogDeps{
			Repository:  store,
			MusicBrainz: &mbz.MbzErrorCaller{},
		})
		err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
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
