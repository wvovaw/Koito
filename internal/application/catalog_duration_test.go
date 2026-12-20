package application_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/mbz"
)

func TestBackfillDuration(t *testing.T) {
	store := newTestDB()

	setupTestDataWithMbzIDs(store, t)

	ctx := context.Background()
	mbzc := &mbz.MbzMockCaller{
		Artists:  mbzArtistData,
		Releases: mbzReleaseData,
		Tracks:   mbzTrackData,
	}

	var err error

	err = newTestCatalogService(store, &mbz.MbzErrorCaller{}, nil).BackfillTrackDurationsFromMusicBrainz(context.Background())
	assert.NoError(t, err)

	err = newTestCatalogService(store, mbzc, nil).BackfillTrackDurationsFromMusicBrainz(ctx)
	assert.NoError(t, err)

	count, err := store.Count(`
		SELECT COUNT(*) FROM tracks_with_title WHERE title = $1 AND duration > 0
		`, "Tokyo Calling")
	require.NoError(t, err)
	assert.Equal(t, 1, count, "track was not updated with duration")
}
