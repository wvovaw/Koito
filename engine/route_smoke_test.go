package engine_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSmoke_AllRoutes(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		body        string
		anonWant    int
		authWant    int
		destructive bool
	}{
		{name: "image", method: http.MethodGet, target: "/image/11111111-1111-1111-1111-111111111111/128x128.webp", anonWant: http.StatusNotFound, authWant: http.StatusNotFound},
		{name: "config", method: http.MethodGet, target: "/apis/web/v1/config", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "health", method: http.MethodGet, target: "/apis/web/v1/health", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "login", method: http.MethodPost, target: "/apis/web/v1/login", body: `{"username":""}`, anonWant: http.StatusBadRequest, authWant: http.StatusBadRequest},
		{name: "logout", method: http.MethodPost, target: "/apis/web/v1/logout", anonWant: http.StatusNoContent, authWant: http.StatusNoContent},

		{name: "get artist", method: http.MethodGet, target: "/apis/web/v1/artist/1", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get artist aliases", method: http.MethodGet, target: "/apis/web/v1/artist/1/aliases", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get artist interest", method: http.MethodGet, target: "/apis/web/v1/artist/1/interest?buckets=2", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "artist resolution candidates", method: http.MethodGet, target: "/apis/web/v1/artist/1/resolution-candidates", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "preview artist merge", method: http.MethodGet, target: "/apis/web/v1/artist/999999/merge-preview?merge_from_id=999998", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "preview album merge", method: http.MethodGet, target: "/apis/web/v1/album/999999/merge-preview?merge_from_id=999998", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "get album", method: http.MethodGet, target: "/apis/web/v1/album/1", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get album artists", method: http.MethodGet, target: "/apis/web/v1/album/1/artists", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get album aliases", method: http.MethodGet, target: "/apis/web/v1/album/1/aliases", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get album interest", method: http.MethodGet, target: "/apis/web/v1/album/1/interest?buckets=2", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get track", method: http.MethodGet, target: "/apis/web/v1/track/1", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get track artists", method: http.MethodGet, target: "/apis/web/v1/track/1/artists", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get track aliases", method: http.MethodGet, target: "/apis/web/v1/track/1/aliases", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "get track interest", method: http.MethodGet, target: "/apis/web/v1/track/1/interest?buckets=2", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "top tracks", method: http.MethodGet, target: "/apis/web/v1/top/tracks?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "top albums", method: http.MethodGet, target: "/apis/web/v1/top/albums?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "top artists", method: http.MethodGet, target: "/apis/web/v1/top/artists?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "artist countries", method: http.MethodGet, target: "/apis/web/v1/artist-countries?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "artists by country", method: http.MethodGet, target: "/apis/web/v1/artist-countries/US/artists?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "unresolved artists", method: http.MethodGet, target: "/apis/web/v1/artists/unresolved", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "listens", method: http.MethodGet, target: "/apis/web/v1/listens?period=all_time", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "redirects", method: http.MethodGet, target: "/apis/web/v1/redirects", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "listen activity", method: http.MethodGet, target: "/apis/web/v1/listen-activity?year=2024&month=1&step=day&tz=UTC", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "first activity", method: http.MethodGet, target: "/apis/web/v1/first-activity", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "now playing", method: http.MethodGet, target: "/apis/web/v1/now-playing", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "stats", method: http.MethodGet, target: "/apis/web/v1/stats?period=all_time&tz=UTC", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "search", method: http.MethodGet, target: "/apis/web/v1/search?q=Sayuri", anonWant: http.StatusOK, authWant: http.StatusOK},
		{name: "summary", method: http.MethodGet, target: "/apis/web/v1/summary?period=all_time&tz=UTC", anonWant: http.StatusOK, authWant: http.StatusOK},

		{name: "delete artist", method: http.MethodDelete, target: "/apis/web/v1/artist/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete artist alias", method: http.MethodDelete, target: "/apis/web/v1/artist/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "merge artist", method: http.MethodPost, target: "/apis/web/v1/artist/999999/merge", body: `{"merge_from_id":999998}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "create artist alias", method: http.MethodPost, target: "/apis/web/v1/artist/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "update artist", method: http.MethodPatch, target: "/apis/web/v1/artist/999999", body: `{"mbid":"11111111-1111-1111-1111-111111111111"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "replace artist image", method: http.MethodPatch, target: "/apis/web/v1/artist/999999/image", anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "set primary artist alias", method: http.MethodPatch, target: "/apis/web/v1/artist/999999/aliases/primary", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete album", method: http.MethodDelete, target: "/apis/web/v1/album/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete album alias", method: http.MethodDelete, target: "/apis/web/v1/album/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "merge album", method: http.MethodPost, target: "/apis/web/v1/album/999999/merge", body: `{"merge_from_id":999998}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "create album alias", method: http.MethodPost, target: "/apis/web/v1/album/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "update album", method: http.MethodPatch, target: "/apis/web/v1/album/999999", body: `{"mbid":"11111111-1111-1111-1111-111111111111"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "replace album image", method: http.MethodPatch, target: "/apis/web/v1/album/999999/image", anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "set primary album alias", method: http.MethodPatch, target: "/apis/web/v1/album/999999/aliases/primary", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "set primary album artist", method: http.MethodPatch, target: "/apis/web/v1/album/999999/artists/1", body: `{"is_primary":true}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete track", method: http.MethodDelete, target: "/apis/web/v1/track/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete track alias", method: http.MethodDelete, target: "/apis/web/v1/track/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete track artist", method: http.MethodDelete, target: "/apis/web/v1/track/999999/artists/1", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "merge track", method: http.MethodPost, target: "/apis/web/v1/track/999999/merge", body: `{"merge_from_id":999998}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "create track alias", method: http.MethodPost, target: "/apis/web/v1/track/999999/aliases", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "add track artists", method: http.MethodPost, target: "/apis/web/v1/track/999999/artists", body: `{"artist_ids":[1]}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "update track", method: http.MethodPatch, target: "/apis/web/v1/track/999999", body: `{"mbid":"11111111-1111-1111-1111-111111111111"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "set primary track alias", method: http.MethodPatch, target: "/apis/web/v1/track/999999/aliases/primary", body: `{"alias":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "set primary track artist", method: http.MethodPatch, target: "/apis/web/v1/track/999999/artists/1", body: `{"is_primary":true}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "submit listen", method: http.MethodPost, target: "/apis/web/v1/listens", body: `{}`, anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "update redirect", method: http.MethodPatch, target: "/apis/web/v1/redirects/999999", body: `{"enabled":false}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete redirect", method: http.MethodDelete, target: "/apis/web/v1/redirects/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete listen by id", method: http.MethodDelete, target: "/apis/web/v1/listens/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete listen legacy", method: http.MethodDelete, target: "/apis/web/v1/listens?track_id=999999&unix=1700000000", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "list api keys", method: http.MethodGet, target: "/apis/web/v1/user/apikeys", anonWant: http.StatusUnauthorized, authWant: http.StatusOK},
		{name: "create api key", method: http.MethodPost, target: "/apis/web/v1/user/apikeys", body: `{}`, anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "update api key", method: http.MethodPatch, target: "/apis/web/v1/user/apikeys/999999", body: `{"label":"Smoke"}`, anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "delete api key", method: http.MethodDelete, target: "/apis/web/v1/user/apikeys/999999", anonWant: http.StatusUnauthorized, authWant: http.StatusNotFound},
		{name: "get user", method: http.MethodGet, target: "/apis/web/v1/user", anonWant: http.StatusUnauthorized, authWant: http.StatusOK},
		{name: "update user", method: http.MethodPatch, target: "/apis/web/v1/user", body: `{}`, anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "export", method: http.MethodGet, target: "/apis/web/v1/export", anonWant: http.StatusUnauthorized, authWant: http.StatusOK},
		{name: "purge data", method: http.MethodDelete, target: "/apis/web/v1/data", anonWant: http.StatusUnauthorized, authWant: http.StatusNoContent, destructive: true},

		{name: "lbz submit listens", method: http.MethodPost, target: "/apis/listenbrainz/1/submit-listens", body: `{}`, anonWant: http.StatusUnauthorized, authWant: http.StatusBadRequest},
		{name: "lbz validate token", method: http.MethodGet, target: "/apis/listenbrainz/1/validate-token", anonWant: http.StatusUnauthorized, authWant: http.StatusOK},
	}
	require.Len(t, tests, 72)

	sharedEnv := newIntegrationEnv(t)
	sharedEnv.submitListenFixtures()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := sharedEnv
			if tc.destructive {
				env = newIntegrationEnv(t)
			}

			rec := env.doAnonymous(tc.method, tc.target, tc.body)
			assert.Equal(t, tc.anonWant, rec.Code, "anonymous %s %s body: %s", tc.method, tc.target, rec.Body.String())

			rec = env.doWithAPIKey(env.apiKey, tc.method, tc.target, tc.body)
			assert.Equal(t, tc.authWant, rec.Code, "authenticated %s %s body: %s", tc.method, tc.target, rec.Body.String())
		})
	}
}
