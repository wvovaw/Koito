package albummerge

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func analyzedAlbumSet(ids ...int32) map[int32]*analyzedAlbum {
	byID := make(map[int32]*analyzedAlbum, len(ids))
	for _, id := range ids {
		album := newAnalyzedAlbum(&db.AlbumMergeData{ID: id, Title: fmt.Sprintf("Album %d", id)})
		byID[id] = album
	}
	return byID
}

func TestBuildComponentsSkipsTransitiveNonMergeableMembers(t *testing.T) {
	byID := analyzedAlbumSet(1, 2, 3)
	opts := analyzedOptions{mode: ModeArtistMerge, sourceArtistID: 1, targetArtistID: 2}

	t.Run("drops member without direct mergeable edge to target", func(t *testing.T) {
		pairs := []PairPreview{
			{SourceAlbumID: 1, TargetAlbumID: 2, Confidence: 100, Tier: TierA, Preselected: true},
			{SourceAlbumID: 3, TargetAlbumID: 2, Confidence: 90, Tier: TierB, Preselected: true},
			{SourceAlbumID: 1, TargetAlbumID: 3, Confidence: 30, Tier: TierD},
		}
		components := buildComponents(byID, pairs, opts)
		require.Len(t, components, 1)
		component := components[0]
		assert.Equal(t, []int32{1, 2}, component.AlbumIDs)
		assert.Equal(t, int32(1), component.SuggestedTargetID)
		require.Len(t, component.Merges, 1)
		assert.Equal(t, int32(2), component.Merges[0].SourceAlbumID)
		assert.Equal(t, int32(1), component.Merges[0].TargetAlbumID)
	})

	t.Run("keeps all members directly connected to target", func(t *testing.T) {
		pairs := []PairPreview{
			{SourceAlbumID: 1, TargetAlbumID: 2, Confidence: 100, Tier: TierA, Preselected: true},
			{SourceAlbumID: 3, TargetAlbumID: 2, Confidence: 90, Tier: TierB, Preselected: true},
			{SourceAlbumID: 1, TargetAlbumID: 3, Confidence: 90, Tier: TierB, Preselected: true},
		}
		components := buildComponents(byID, pairs, opts)
		require.Len(t, components, 1)
		component := components[0]
		assert.Equal(t, []int32{1, 2, 3}, component.AlbumIDs)
		assert.Equal(t, int32(1), component.SuggestedTargetID)
		require.Len(t, component.Merges, 2)
	})
}
