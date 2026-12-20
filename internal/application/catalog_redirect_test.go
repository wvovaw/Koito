package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/mbz"
)

func TestSubmitListen_AppliesTrackRedirectBeforeCatalogCreation(t *testing.T) {
	store := newTestDB()
	ctx := context.Background()
	mbzc := &mbz.MbzMockCaller{}

	baseTime := time.Unix(1700000000, 0)
	err := newTestCatalogService(store, mbzc, nil).SubmitListen(ctx, application.SubmitListenOpts{
		ArtistNames:  []string{"Tool"},
		Artist:       "Tool",
		TrackTitle:   "No Quarter",
		ReleaseTitle: "Target Album",
		Time:         baseTime,
		UserID:       1,
	})
	require.NoError(t, err)

	targets, err := store.SearchTracks(ctx, "No Quarter")
	require.NoError(t, err)
	require.NotEmpty(t, targets)
	targetID := targets[0].ID

	err = newTestCatalogService(store, mbzc, nil).SubmitListen(ctx, application.SubmitListenOpts{
		ArtistNames:  []string{"tool"},
		Artist:       "tool",
		TrackTitle:   "No Quarter (salival)",
		ReleaseTitle: "Salival",
		Time:         baseTime.Add(time.Minute),
		UserID:       1,
	})
	require.NoError(t, err)

	sources, err := store.SearchTracks(ctx, "No Quarter (salival)")
	require.NoError(t, err)
	require.NotEmpty(t, sources)
	sourceID := sources[0].ID

	// The only supported way to create a redirect is through a merge with the
	// redirect option enabled.
	_, err = store.MergeTracks(ctx, sourceID, targetID, true)
	require.NoError(t, err)

	count, err := store.Count(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, targetID)
	require.NoError(t, err)
	require.Equal(t, 2, count)

	sourceTracks, err := store.Count(`SELECT COUNT(*) FROM tracks_with_title WHERE title = ?`, "No Quarter (salival)")
	require.NoError(t, err)
	require.Zero(t, sourceTracks, "merged source track must be removed")

	// A scrobble matching the removed source title must be redirected to the
	// target without recreating the old catalog entries.
	err = newTestCatalogService(store, mbzc, nil).SubmitListen(ctx, application.SubmitListenOpts{
		ArtistNames:  []string{"tool"},
		Artist:       "tool",
		TrackTitle:   "No Quarter (salival)",
		ReleaseTitle: "Salival",
		Time:         baseTime.Add(2 * time.Minute),
		UserID:       1,
	})
	require.NoError(t, err)

	count, err = store.Count(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, targetID)
	require.NoError(t, err)
	require.Equal(t, 3, count)

	sourceTracks, err = store.Count(`SELECT COUNT(*) FROM tracks_with_title WHERE title = ?`, "No Quarter (salival)")
	require.NoError(t, err)
	require.Zero(t, sourceTracks, "redirected source track must not be recreated")
}
