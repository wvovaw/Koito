package dto_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestMapPaginated(t *testing.T) {
	t.Run("preserves metadata and maps items", func(t *testing.T) {
		src := &db.PaginatedResponse[db.RankedItem[*models.Artist]]{
			Items: []db.RankedItem[*models.Artist]{
				{Rank: 1, Item: &models.Artist{ID: 1, Name: "A"}},
			},
			TotalCount:   10,
			ItemsPerPage: 5,
			HasNextPage:  true,
			CurrentPage:  2,
		}

		got := dto.MapPaginatedArtists(src)

		require.Len(t, got.Items, 1)
		assert.Equal(t, int64(1), got.Items[0].Rank)
		assert.Equal(t, int32(1), got.Items[0].Item.ID)
		assert.NotNil(t, got.Items[0].Item.Aliases)
		assert.Equal(t, int64(10), got.TotalCount)
		assert.Equal(t, int32(5), got.ItemsPerPage)
		assert.True(t, got.HasNextPage)
		assert.Equal(t, int32(2), got.CurrentPage)
	})

	t.Run("nil items become empty array", func(t *testing.T) {
		got := dto.MapPaginatedArtists(&db.PaginatedResponse[db.RankedItem[*models.Artist]]{
			Items:      nil,
			TotalCount: 0,
		})
		assert.NotNil(t, got.Items)
		assert.Empty(t, got.Items)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		assert.Equal(t, []any{}, raw["items"])
	})

	t.Run("nil response", func(t *testing.T) {
		got := dto.MapPaginatedArtists(nil)
		assert.NotNil(t, got.Items)
		assert.Empty(t, got.Items)
	})

	t.Run("generic ranked and paginated", func(t *testing.T) {
		ranked := dto.MapRanked(db.RankedItem[int]{Rank: 3, Item: 7}, func(v int) string {
			return "value"
		})
		assert.Equal(t, int64(3), ranked.Rank)
		assert.Equal(t, "value", ranked.Item)

		page := dto.MapPaginated(&db.PaginatedResponse[int]{Items: []int{1, 2}}, func(v int) int {
			return v * 2
		})
		assert.Equal(t, []int{2, 4}, page.Items)
	})

	t.Run("album and track pages", func(t *testing.T) {
		albums := dto.MapPaginatedAlbums(&db.PaginatedResponse[db.RankedItem[*models.Album]]{
			Items: []db.RankedItem[*models.Album]{{Rank: 1, Item: &models.Album{ID: 2}}},
		})
		require.Len(t, albums.Items, 1)
		assert.NotNil(t, albums.Items[0].Item.Artists)
		assert.Equal(t, int32(2), albums.Items[0].Item.ID)

		tracks := dto.MapPaginatedTracks(&db.PaginatedResponse[db.RankedItem[*models.Track]]{
			Items: []db.RankedItem[*models.Track]{{Rank: 1, Item: &models.Track{ID: 3}}},
		})
		require.Len(t, tracks.Items, 1)
		assert.NotNil(t, tracks.Items[0].Item.Artists)
		assert.Equal(t, int32(3), tracks.Items[0].Item.ID)

		rankedAlbums := dto.MapRankedAlbums(nil)
		assert.NotNil(t, rankedAlbums)
		assert.Empty(t, rankedAlbums)
		rankedTracks := dto.MapRankedTracks(nil)
		assert.NotNil(t, rankedTracks)
		assert.Empty(t, rankedTracks)
	})
}
