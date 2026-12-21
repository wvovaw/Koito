package engine_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestIntegrationCatalogReads(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/artist/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artist := decodeResponse[dto.Artist](t, rec)
	assert.Equal(t, "さユり", artist.Name)

	rec = env.do(http.MethodGet, "/apis/web/v1/album/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	album := decodeResponse[dto.Album](t, rec)
	assert.Equal(t, "酸欠少女", album.Title)

	rec = env.do(http.MethodGet, "/apis/web/v1/track/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	track := decodeResponse[dto.Track](t, rec)
	assert.Equal(t, "花の塔", track.Title)

	rec = env.do(http.MethodGet, "/apis/web/v1/listens?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	listens := decodeResponse[dto.Paginated[dto.Listen]](t, rec)
	require.Len(t, listens.Items, 3)
	assert.EqualValues(t, 2, listens.Items[0].Track.ID)
	assert.Equal(t, "Where Our Blue Is", listens.Items[0].Track.Title)

	rec = env.do(http.MethodGet, "/apis/web/v1/top/artists?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artists := decodeResponse[dto.Paginated[dto.Ranked[dto.Artist]]](t, rec)
	require.Len(t, artists.Items, 3)

	rec = env.do(http.MethodGet, "/apis/web/v1/top/albums?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	albums := decodeResponse[dto.Paginated[dto.Ranked[dto.Album]]](t, rec)
	require.Len(t, albums.Items, 3)

	rec = env.do(http.MethodGet, "/apis/web/v1/top/tracks?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	tracks := decodeResponse[dto.Paginated[dto.Ranked[dto.Track]]](t, rec)
	require.Len(t, tracks.Items, 3)
}

func TestIntegrationMerge(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		readPath    string
		listenCount func(t *testing.T, body []byte) int64
	}{
		{
			name:     "track",
			path:     "/apis/web/v1/track/2/merge",
			readPath: "/apis/web/v1/track/2",
			listenCount: func(t *testing.T, body []byte) int64 {
				var value dto.Track
				require.NoError(t, json.Unmarshal(body, &value))
				return value.ListenCount
			},
		},
		{
			name:     "artist",
			path:     "/apis/web/v1/artist/2/merge",
			readPath: "/apis/web/v1/artist/2",
			listenCount: func(t *testing.T, body []byte) int64 {
				var value dto.Artist
				require.NoError(t, json.Unmarshal(body, &value))
				return value.ListenCount
			},
		},
		{
			name:     "album",
			path:     "/apis/web/v1/album/2/merge",
			readPath: "/apis/web/v1/album/2",
			listenCount: func(t *testing.T, body []byte) int64 {
				var value dto.Album
				require.NoError(t, json.Unmarshal(body, &value))
				return value.ListenCount
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := newIntegrationEnv(t)
			env.submitListenFixtures()

			rec := env.do(http.MethodPost, tc.path, `{"merge_from_id":1}`)
			require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

			rec = env.do(http.MethodGet, tc.readPath, "")
			require.Equal(t, http.StatusOK, rec.Code)
			assert.EqualValues(t, 2, tc.listenCount(t, rec.Body.Bytes()))
		})
	}
}

func TestIntegrationMergeConflictingListens(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitConflictingListens()

	rec := env.do(http.MethodPost, "/apis/web/v1/artist/1/merge", `{"merge_from_id":2}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodGet, "/apis/web/v1/artist/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artist := decodeResponse[dto.Artist](t, rec)
	assert.EqualValues(t, 1, artist.ListenCount)

	rec = env.do(http.MethodGet, "/apis/web/v1/artist/2", "")
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestIntegrationDeleteCatalogEntities(t *testing.T) {
	t.Run("artist cascades to release and tracks", func(t *testing.T) {
		env := newIntegrationEnv(t)
		env.submitListenFixtures()

		rec := env.do(http.MethodDelete, "/apis/web/v1/artist/1", "")
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

		for _, target := range []string{
			"/apis/web/v1/artist/1",
			"/apis/web/v1/album/1",
			"/apis/web/v1/track/1",
		} {
			rec = env.do(http.MethodGet, target, "")
			require.Equal(t, http.StatusNotFound, rec.Code, target)
		}
	})

	t.Run("album", func(t *testing.T) {
		env := newIntegrationEnv(t)
		env.submitListenFixtures()

		rec := env.do(http.MethodDelete, "/apis/web/v1/album/1", "")
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

		rec = env.do(http.MethodGet, "/apis/web/v1/album/1", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("track", func(t *testing.T) {
		env := newIntegrationEnv(t)
		env.submitListenFixtures()

		rec := env.do(http.MethodDelete, "/apis/web/v1/track/1", "")
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

		rec = env.do(http.MethodGet, "/apis/web/v1/track/1", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
	})
}

func TestIntegrationAliasesAndSearch(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodPost, "/apis/web/v1/artist/1/aliases", `{"alias":"Sayuri"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodGet, "/apis/web/v1/artist/1/aliases", "")
	require.Equal(t, http.StatusOK, rec.Code)
	artistAliases := decodeResponse[[]dto.Alias](t, rec)
	require.Len(t, artistAliases, 2)
	assert.ElementsMatch(t, []dto.Alias{
		{Alias: "さユり", Source: "Canonical", Primary: true},
		{Alias: "Sayuri", Source: "Manual", Primary: false},
	}, withoutAliasIDs(artistAliases))

	rec = env.do(http.MethodPost, "/apis/web/v1/album/1/aliases", `{"alias":"Sanketsu Girl"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodGet, "/apis/web/v1/album/1/aliases", "")
	require.Equal(t, http.StatusOK, rec.Code)
	albumAliases := decodeResponse[[]dto.Alias](t, rec)
	require.Len(t, albumAliases, 2)
	assert.ElementsMatch(t, []dto.Alias{
		{Alias: "酸欠少女", Source: "Canonical", Primary: true},
		{Alias: "Sanketsu Girl", Source: "Manual", Primary: false},
	}, withoutAliasIDs(albumAliases))

	rec = env.do(http.MethodPost, "/apis/web/v1/track/1/aliases", `{"alias":"Tower of Flower"}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodPatch, "/apis/web/v1/track/1/aliases/primary", `{"alias":"Tower of Flower"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodPatch, "/apis/web/v1/artist/1/aliases/primary", `{"alias":"Sayuri"}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodGet, "/apis/web/v1/track/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	track := decodeResponse[dto.Track](t, rec)
	assert.Equal(t, "Tower of Flower", track.Title)

	rec = env.do(http.MethodGet, "/apis/web/v1/search?q=Sanketsu", "")
	require.Equal(t, http.StatusOK, rec.Code)
	results := decodeResponse[dto.SearchResponse](t, rec)
	require.Len(t, results.Albums, 1)
	assert.Equal(t, "酸欠少女", results.Albums[0].Title)

	rec = env.do(http.MethodGet, "/apis/web/v1/search?q=Sayuri", "")
	require.Equal(t, http.StatusOK, rec.Code)
	results = decodeResponse[dto.SearchResponse](t, rec)
	require.Len(t, results.Artists, 1)
	assert.Equal(t, "Sayuri", results.Artists[0].Name)
}

func TestIntegrationSetPrimaryArtist(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodPatch, "/apis/web/v1/track/1/artists/1", `{"is_primary":false}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	exists, err := env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_tracks
			WHERE track_id = $1 AND artist_id = $2 AND is_primary = $3
		)`, 1, 1, false)
	require.NoError(t, err)
	assert.True(t, exists)

	rec = env.do(http.MethodPatch, "/apis/web/v1/track/1/artists/1", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	exists, err = env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_tracks
			WHERE track_id = $1 AND artist_id = $2 AND is_primary = $3
		)`, 1, 1, true)
	require.NoError(t, err)
	assert.True(t, exists)

	rec = env.do(http.MethodPatch, "/apis/web/v1/album/1/artists/1", `{"is_primary":false}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	exists, err = env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_releases
			WHERE release_id = $1 AND artist_id = $2 AND is_primary = $3
		)`, 1, 1, false)
	require.NoError(t, err)
	assert.True(t, exists)

	rec = env.do(http.MethodPatch, "/apis/web/v1/album/1/artists/1", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	exists, err = env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_releases
			WHERE release_id = $1 AND artist_id = $2 AND is_primary = $3
		)`, 1, 1, true)
	require.NoError(t, err)
	assert.True(t, exists)

	env.submitListenBodies(lbzBody(t, lbz.ListenTypeSingle, fixtureMultiArtist))

	rec = env.do(http.MethodPatch, "/apis/web/v1/album/4/artists/4", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	rec = env.do(http.MethodPatch, "/apis/web/v1/album/4/artists/5", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	rec = env.do(http.MethodPatch, "/apis/web/v1/track/4/artists/4", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)
	rec = env.do(http.MethodPatch, "/apis/web/v1/track/4/artists/5", `{"is_primary":true}`)
	require.Equal(t, http.StatusNoContent, rec.Code)

	count, err := env.store.Count(`SELECT COUNT(*) FROM artist_releases WHERE release_id = $1 AND is_primary = $2`, 4, true)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)
	count, err = env.store.Count(`SELECT COUNT(*) FROM artist_tracks WHERE track_id = $1 AND is_primary = $2`, 4, true)
	require.NoError(t, err)
	assert.EqualValues(t, 1, count)
}

func TestIntegrationUpdateTrackArtists(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodPost, "/apis/web/v1/track/1/artists", `{"artist_ids":[2]}`)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	exists, err := env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_tracks
			WHERE track_id = $1 AND artist_id = $2
		)`, 1, 2)
	require.NoError(t, err)
	assert.True(t, exists)

	rec = env.do(http.MethodDelete, "/apis/web/v1/track/1/artists/2", "")
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	exists, err = env.store.RowExists(`
		SELECT EXISTS (
			SELECT 1 FROM artist_tracks
			WHERE track_id = $1 AND artist_id = $2
		)`, 1, 2)
	require.NoError(t, err)
	assert.False(t, exists)

	rec = env.doAnonymous(http.MethodPost, "/apis/web/v1/track/1/artists", `{"artist_ids":[2]}`)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	rec = env.do(http.MethodPost, "/apis/web/v1/track/notanumber/artists", `{"artist_ids":[2]}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	rec = env.do(http.MethodPost, "/apis/web/v1/track/1/artists", `{"artist_ids":["abc123"]}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func withoutAliasIDs(aliases []dto.Alias) []dto.Alias {
	out := make([]dto.Alias, len(aliases))
	for i, alias := range aliases {
		alias.ID = 0
		out[i] = alias
	}
	return out
}
