package catalog_test

import (
	"context"
	"testing"
	"time"

	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/stretchr/testify/require"
)

func TestSubmitListen_AppliesTrackRedirectBeforeCatalogCreation(t *testing.T) {
	store := newTestDB()
	ctx := context.Background()
	mbzc := &mbz.MbzMockCaller{}

	baseTime := time.Unix(1700000000, 0)
	err := catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller:    mbzc,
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

	_, err = store.SaveTrackRedirect(ctx, db.SaveTrackRedirectOpts{
		SourceArtist:  "Tool",
		SourceTitle:   "No Quarter (salival)",
		TargetTrackID: targetID,
		Origin:        "manual",
	})
	require.NoError(t, err)

	err = catalog.SubmitListen(ctx, store, catalog.SubmitListenOpts{
		MbzCaller:    mbzc,
		ArtistNames:  []string{"tool"},
		Artist:       "tool",
		TrackTitle:   "No Quarter (salival)",
		ReleaseTitle: "Salival",
		Time:         baseTime.Add(time.Minute),
		UserID:       1,
	})
	require.NoError(t, err)

	count, err := store.Count(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, targetID)
	require.NoError(t, err)
	require.Equal(t, 2, count)

	sourceTracks, err := store.Count(`SELECT COUNT(*) FROM tracks_with_title WHERE title = ?`, "No Quarter (salival)")
	require.NoError(t, err)
	require.Zero(t, sourceTracks, "redirected source track must not be created")

	sourceAlbums, err := store.Count(`SELECT COUNT(*) FROM releases_with_title WHERE title = ?`, "Salival")
	require.NoError(t, err)
	require.Zero(t, sourceAlbums, "redirected source album must not be created")
}
