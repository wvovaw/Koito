package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/imagecache"
	koitoopenapi "github.com/gabehf/koito/internal/api/openapi"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
)

type openAPIContractEnv struct {
	t             *testing.T
	httpRouter    http.Handler
	openAPIRouter routers.Router
	ready         *atomic.Bool
	store         *sqlite.Sqlite
	user          *models.User
	apiKey        *models.ApiKey
	apiKeyToken   string
	artist        *models.Artist
	album         *models.Album
	track         *models.Track
}

type failingContractStore struct {
	*sqlite.Sqlite
}

func (f failingContractStore) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return nil, errors.New("store unavailable")
}

func (f failingContractStore) GetArtistResolutionCandidates(context.Context, int32) ([]models.ArtistResolutionCandidate, *time.Time, error) {
	return nil, nil, errors.New("store unavailable")
}

func newOpenAPIContractRouter(t *testing.T) routers.Router {
	t.Helper()
	//nolint:staticcheck
	spec, err := koitoopenapi.GetSwagger()
	require.NoError(t, err)
	specRouter, err := legacy.NewRouter(spec)
	require.NoError(t, err)
	return specRouter
}

func newOpenAPIContractEnv(
	t *testing.T,
	specRouter routers.Router,
	wrap func(*sqlite.Sqlite) ApplicationStore,
) *openAPIContractEnv {
	t.Helper()

	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	cache := memkv.NewStore(10 * time.Minute)
	t.Cleanup(cache.Close)

	var appStore ApplicationStore = store
	if wrap != nil {
		appStore = wrap(store)
	}
	app := buildApplication(applicationOptions{
		store:         appStore,
		mbzc:          &mbz.MbzErrorCaller{},
		imageProvider: &images.MockFinder{},
		imageCache:    imagecache.New(t.TempDir()),
		cache:         cache,
	})
	ready := &atomic.Bool{}
	mux := chi.NewRouter()
	bindRoutes(mux, ready, app)

	ctx := context.Background()
	user, err := store.SaveUser(ctx, db.SaveUserOpts{
		Username: "contract",
		Password: "contract-pass-123",
		Role:     models.UserRoleAdmin,
	})
	require.NoError(t, err)
	apiKeyToken := "contract-api-key"
	apiKey, err := store.SaveApiKey(ctx, db.SaveApiKeyOpts{
		UserID: user.ID,
		Key:    application.HashAPIKey(apiKeyToken),
		Label:  "contract",
	})
	require.NoError(t, err)

	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{
		Name:    "Contract Artist",
		Country: models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
	})
	require.NoError(t, err)
	album, err := store.SaveAlbum(ctx, db.SaveAlbumOpts{
		Title:     "Contract Album",
		ArtistIDs: []int32{artist.ID},
	})
	require.NoError(t, err)
	track, err := store.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Contract Track",
		AlbumID:   album.ID,
		ArtistIDs: []int32{artist.ID},
		Duration:  180,
	})
	require.NoError(t, err)

	now := time.Now().UTC().Truncate(time.Second)
	for _, listenedAt := range []time.Time{now.Add(-2 * time.Hour), now.Add(-26 * time.Hour)} {
		require.NoError(t, store.SaveListen(ctx, db.SaveListenOpts{
			TrackID: track.ID,
			Time:    listenedAt,
			UserID:  user.ID,
			Client:  "contract",
		}))
	}

	return &openAPIContractEnv{
		t:             t,
		httpRouter:    mux,
		openAPIRouter: specRouter,
		ready:         ready,
		store:         store,
		user:          user,
		apiKey:        apiKey,
		apiKeyToken:   apiKeyToken,
		artist:        artist,
		album:         album,
		track:         track,
	}
}

func (e *openAPIContractEnv) do(method, target, body string) *httptest.ResponseRecorder {
	return e.doWithToken(method, target, body, e.apiKeyToken)
}

func (e *openAPIContractEnv) doAnonymous(method, target, body string) *httptest.ResponseRecorder {
	return e.doWithToken(method, target, body, "")
}

func (e *openAPIContractEnv) doWithToken(method, target, body, token string) *httptest.ResponseRecorder {
	e.t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Token "+token)
	}
	return e.doRequest(req)
}

func (e *openAPIContractEnv) doRequest(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.httpRouter.ServeHTTP(rec, req)
	e.validateResponse(req, rec)
	return rec
}

func (e *openAPIContractEnv) validateResponse(req *http.Request, rec *httptest.ResponseRecorder) {
	e.t.Helper()

	route, pathParams, err := e.openAPIRouter.FindRoute(req)
	require.NoError(e.t, err)
	options := &openapi3filter.Options{IncludeResponseStatus: true, MultiError: true}
	input := &openapi3filter.RequestValidationInput{
		Request:     req,
		PathParams:  pathParams,
		QueryParams: req.URL.Query(),
		Route:       route,
		Options:     options,
	}
	err = openapi3filter.ValidateResponse(req.Context(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input,
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                options,
	})
	require.NoError(
		e.t,
		err,
		"%s %s returned status %d with body %s",
		req.Method,
		req.URL.RequestURI(),
		rec.Code,
		rec.Body.String(),
	)
}

func TestOpenAPIContractReads(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)
	env := newOpenAPIContractEnv(t, specRouter, nil)

	tests := []struct {
		name   string
		target string
	}{
		{name: "config", target: "/apis/web/v1/config"},
		{name: "current user", target: "/apis/web/v1/user"},
		{name: "api keys", target: "/apis/web/v1/user/apikeys"},
		{name: "artist nullable", target: fmt.Sprintf("/apis/web/v1/artist/%d", env.artist.ID)},
		{name: "artist aliases", target: fmt.Sprintf("/apis/web/v1/artist/%d/aliases", env.artist.ID)},
		{name: "artist interest", target: fmt.Sprintf("/apis/web/v1/artist/%d/interest?buckets=2", env.artist.ID)},
		{name: "artist resolution candidates", target: fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", env.artist.ID)},
		{name: "album", target: fmt.Sprintf("/apis/web/v1/album/%d", env.album.ID)},
		{name: "album artists", target: fmt.Sprintf("/apis/web/v1/album/%d/artists", env.album.ID)},
		{name: "album aliases", target: fmt.Sprintf("/apis/web/v1/album/%d/aliases", env.album.ID)},
		{name: "track nullable", target: fmt.Sprintf("/apis/web/v1/track/%d", env.track.ID)},
		{name: "track artists", target: fmt.Sprintf("/apis/web/v1/track/%d/artists", env.track.ID)},
		{name: "track aliases", target: fmt.Sprintf("/apis/web/v1/track/%d/aliases", env.track.ID)},
		{name: "top artists", target: "/apis/web/v1/top/artists?limit=1&page=1&period=all_time"},
		{name: "top albums", target: "/apis/web/v1/top/albums?limit=1&page=1&period=all_time"},
		{name: "top tracks", target: "/apis/web/v1/top/tracks?limit=1&page=1&period=all_time"},
		{name: "top tracks page two", target: "/apis/web/v1/top/tracks?limit=1&page=2&period=all_time"},
		{name: "listens first page", target: "/apis/web/v1/listens?limit=1&page=1&period=all_time"},
		{name: "listens second page", target: "/apis/web/v1/listens?limit=1&page=2&period=all_time"},
		{name: "artist countries", target: "/apis/web/v1/artist-countries?period=all_time"},
		{name: "artists by country", target: "/apis/web/v1/artist-countries/US/artists?limit=1&page=1&period=all_time"},
		{name: "unresolved artists", target: "/apis/web/v1/artists/unresolved?limit=10&page=1&reason=no_country"},
		{name: "search", target: "/apis/web/v1/search?q=Contract"},
		{name: "search empty arrays", target: "/apis/web/v1/search?q=does-not-exist"},
		{name: "redirects empty array", target: "/apis/web/v1/redirects"},
		{name: "listen activity", target: "/apis/web/v1/listen-activity?step=day&range=2&tz=UTC"},
		{name: "first activity", target: "/apis/web/v1/first-activity"},
		{name: "now playing idle", target: "/apis/web/v1/now-playing"},
		{name: "stats", target: "/apis/web/v1/stats?period=all_time&tz=UTC"},
		{name: "summary", target: "/apis/web/v1/summary?period=all_time&tz=UTC"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.do(http.MethodGet, tc.target, "")
			require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		})
	}
}

func TestOpenAPIContractPaginationAndNullable(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)
	env := newOpenAPIContractEnv(t, specRouter, nil)

	t.Run("listens pagination metadata", func(t *testing.T) {
		first := env.do(http.MethodGet, "/apis/web/v1/listens?limit=1&page=1&period=all_time", "")
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())
		var page1 koitoopenapi.PaginatedListensResponse
		require.NoError(t, json.Unmarshal(first.Body.Bytes(), &page1))
		assert.Equal(t, int64(2), page1.TotalRecordCount)
		assert.Equal(t, int32(1), page1.ItemsPerPage)
		assert.Equal(t, int32(1), page1.CurrentPage)
		assert.True(t, page1.HasNextPage)
		require.Len(t, page1.Items, 1)

		second := env.do(http.MethodGet, "/apis/web/v1/listens?limit=1&page=2&period=all_time", "")
		require.Equal(t, http.StatusOK, second.Code, "body: %s", second.Body.String())
		var page2 koitoopenapi.PaginatedListensResponse
		require.NoError(t, json.Unmarshal(second.Body.Bytes(), &page2))
		assert.Equal(t, int64(2), page2.TotalRecordCount)
		assert.Equal(t, int32(1), page2.ItemsPerPage)
		assert.Equal(t, int32(2), page2.CurrentPage)
		assert.False(t, page2.HasNextPage)
		require.Len(t, page2.Items, 1)
	})

	t.Run("nullable fields and empty collections", func(t *testing.T) {
		artistRec := env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d", env.artist.ID), "")
		require.Equal(t, http.StatusOK, artistRec.Code, "body: %s", artistRec.Body.String())
		var artist koitoopenapi.Artist
		require.NoError(t, json.Unmarshal(artistRec.Body.Bytes(), &artist))
		assert.Nil(t, artist.MusicbrainzId)
		assert.NotNil(t, artist.Aliases)

		trackRec := env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/track/%d", env.track.ID), "")
		require.Equal(t, http.StatusOK, trackRec.Code, "body: %s", trackRec.Body.String())
		var track koitoopenapi.Track
		require.NoError(t, json.Unmarshal(trackRec.Body.Bytes(), &track))
		assert.Nil(t, track.MusicbrainzId)
		assert.NotNil(t, track.Artists)

		searchRec := env.do(http.MethodGet, "/apis/web/v1/search?q=does-not-exist", "")
		require.Equal(t, http.StatusOK, searchRec.Code, "body: %s", searchRec.Body.String())
		var search koitoopenapi.SearchResponse
		require.NoError(t, json.Unmarshal(searchRec.Body.Bytes(), &search))
		assert.NotNil(t, search.Artists)
		assert.NotNil(t, search.Albums)
		assert.NotNil(t, search.Tracks)
		assert.Empty(t, search.Artists)
		assert.Empty(t, search.Albums)
		assert.Empty(t, search.Tracks)

		redirectsRec := env.do(http.MethodGet, "/apis/web/v1/redirects", "")
		require.Equal(t, http.StatusOK, redirectsRec.Code, "body: %s", redirectsRec.Body.String())
		var redirects []koitoopenapi.TrackRedirect
		require.NoError(t, json.Unmarshal(redirectsRec.Body.Bytes(), &redirects))
		assert.NotNil(t, redirects)
		assert.Empty(t, redirects)
	})

	t.Run("artist resolution candidates snapshot", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, newOpenAPIContractRouter(t), nil)
		mbid := uuid.MustParse("c7bee23e-f9bb-4dee-b1e3-5d49f81cde11")
		fetchedAt := time.Unix(1760000000, 0).UTC()
		require.NoError(t, env.store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
			ID: env.artist.ID,
			ResolutionCandidates: &db.ResolutionCandidatesUpdate{
				Candidates: []models.ArtistResolutionCandidate{{
					MbzID:          mbid,
					Name:           "Motorama",
					Disambiguation: "Russian band",
					Country:        "RU",
					Area:           "Russia",
					Type:           "Group",
					BeginDate:      "2006",
					Score:          100,
				}},
				FetchedAt: fetchedAt,
			},
		}))

		rec := env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", env.artist.ID), "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		var resp koitoopenapi.ArtistResolutionCandidatesResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.NotNil(t, resp.FetchedAt)
		assert.Equal(t, int64(1760000000), *resp.FetchedAt)
		require.Len(t, resp.Candidates, 1)
		candidate := resp.Candidates[0]
		assert.Equal(t, mbid.String(), candidate.MusicbrainzId.String())
		assert.Equal(t, "Motorama", candidate.Name)
		require.NotNil(t, candidate.Disambiguation)
		assert.Equal(t, "Russian band", *candidate.Disambiguation)
		require.NotNil(t, candidate.Country)
		assert.Equal(t, "RU", *candidate.Country)
		require.NotNil(t, candidate.Area)
		assert.Equal(t, "Russia", *candidate.Area)
		require.NotNil(t, candidate.Type)
		assert.Equal(t, "Group", *candidate.Type)
		assert.Nil(t, candidate.Gender)
		require.NotNil(t, candidate.BeginDate)
		assert.Equal(t, "2006", *candidate.BeginDate)
		assert.Nil(t, candidate.EndDate)
		assert.False(t, candidate.Ended)
		assert.Equal(t, int32(100), candidate.Score)
		assert.NotNil(t, candidate.Aliases)
		assert.Empty(t, candidate.Aliases)
	})
}

func TestOpenAPIContractMutations(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	t.Run("create api key returns 201 json", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(http.MethodPost, "/apis/web/v1/user/apikeys", `{"label":"created-key"}`)
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.NotEmpty(t, body["key"])
		assert.Equal(t, "created-key", body["label"])
	})

	t.Run("create artist alias returns 201 without body", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(
			http.MethodPost,
			fmt.Sprintf("/apis/web/v1/artist/%d/aliases", env.artist.ID),
			`{"alias":"Contract Alias"}`,
		)
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})

	t.Run("submit listen returns 201 without body", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		body := fmt.Sprintf(
			`{"track_id":%d,"unix":%d}`,
			env.track.ID,
			time.Now().Add(-3*time.Hour).Unix(),
		)
		rec := env.do(http.MethodPost, "/apis/web/v1/listens", body)
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})

	t.Run("update api key label returns 204", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(
			http.MethodPatch,
			fmt.Sprintf("/apis/web/v1/user/apikeys/%d", env.apiKey.ID),
			`{"label":"renamed"}`,
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})

	t.Run("delete api key returns 204", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(
			http.MethodDelete,
			fmt.Sprintf("/apis/web/v1/user/apikeys/%d", env.apiKey.ID),
			"",
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})

	t.Run("update artist mbid conflict returns existing artist", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		mbid := uuid.New()
		require.NoError(t, env.store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
			ID:            env.artist.ID,
			MusicBrainzID: mbid,
		}))
		other, err := env.store.SaveArtist(context.Background(), db.SaveArtistOpts{Name: "Duplicate Artist"})
		require.NoError(t, err)

		rec := env.do(
			http.MethodPatch,
			fmt.Sprintf("/apis/web/v1/artist/%d", other.ID),
			`{"mbid":"`+mbid.String()+`"}`,
		)
		require.Equal(t, http.StatusConflict, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var conflict koitoopenapi.ArtistMbidConflict
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &conflict))
		assert.Equal(t, "musicbrainz id already in use", conflict.Error)
		assert.Equal(t, env.artist.ID, conflict.ExistingArtist.Id)
		assert.Equal(t, env.artist.Name, conflict.ExistingArtist.Name)
	})

	t.Run("merge artist transfers musicbrainz id", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		mbid := uuid.New()
		require.NoError(t, env.store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
			ID:            env.artist.ID,
			MusicBrainzID: mbid,
		}))
		target, err := env.store.SaveArtist(context.Background(), db.SaveArtistOpts{Name: "Main Artist"})
		require.NoError(t, err)

		rec := env.do(
			http.MethodPost,
			fmt.Sprintf("/apis/web/v1/artist/%d/merge", target.ID),
			fmt.Sprintf(`{"merge_from_id":%d,"transfer_mbid":true}`, env.artist.ID),
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())

		got, err := env.store.GetArtist(context.Background(), db.GetArtistOpts{ID: target.ID})
		require.NoError(t, err)
		require.NotNil(t, got.MbzID)
		assert.Equal(t, mbid, *got.MbzID)
		_, err = env.store.GetArtist(context.Background(), db.GetArtistOpts{ID: env.artist.ID})
		require.ErrorIs(t, err, db.ErrNotFound)
	})

	t.Run("delete artist returns 204", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(
			http.MethodDelete,
			fmt.Sprintf("/apis/web/v1/artist/%d", env.artist.ID),
			"",
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})

	t.Run("delete listen returns 204", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		var listenID int32
		require.NoError(t, env.store.QueryRow(`SELECT id FROM listens ORDER BY id LIMIT 1`).Scan(&listenID))
		rec := env.do(
			http.MethodDelete,
			fmt.Sprintf("/apis/web/v1/listens/%d", listenID),
			"",
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())
	})
}

func TestOpenAPIContractMergePreview(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	t.Run("artist merge preview schema", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		ctx := context.Background()
		sourceArtist, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Contract Source"})
		require.NoError(t, err)
		sourceAlbum, err := env.store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     env.album.Title,
			ArtistIDs: []int32{sourceArtist.ID},
		})
		require.NoError(t, err)
		_, err = env.store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     env.track.Title,
			AlbumID:   sourceAlbum.ID,
			ArtistIDs: []int32{sourceArtist.ID},
			Duration:  env.track.Duration,
		})
		require.NoError(t, err)

		rec := env.do(
			http.MethodGet,
			fmt.Sprintf(
				"/apis/web/v1/artist/%d/merge-preview?merge_from_id=%d",
				env.artist.ID, sourceArtist.ID,
			),
			"",
		)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var preview koitoopenapi.MergePreview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &preview))
		assert.Equal(t, koitoopenapi.ArtistMerge, preview.Mode)
		require.NotNil(t, preview.Scope.SourceArtistId)
		assert.Equal(t, sourceArtist.ID, *preview.Scope.SourceArtistId)
		require.NotNil(t, preview.Scope.TargetArtistId)
		assert.Equal(t, env.artist.ID, *preview.Scope.TargetArtistId)
		assert.Nil(t, preview.Scope.SourceAlbumId)
		assert.Nil(t, preview.Scope.TargetAlbumId)
		require.NotNil(t, preview.Albums)
		assert.NotEmpty(t, preview.Albums)
		require.NotNil(t, preview.Pairs)
		assert.NotEmpty(t, preview.Pairs)
		require.NotNil(t, preview.Components)
		assert.NotEmpty(t, preview.Components)
	})

	t.Run("album merge preview includes hidden manual pair", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		ctx := context.Background()
		sourceAlbum, err := env.store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     "Preview Source Album",
			ArtistIDs: []int32{env.artist.ID},
		})
		require.NoError(t, err)
		_, err = env.store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     "Preview Source Track",
			AlbumID:   sourceAlbum.ID,
			ArtistIDs: []int32{env.artist.ID},
		})
		require.NoError(t, err)

		rec := env.do(
			http.MethodGet,
			fmt.Sprintf(
				"/apis/web/v1/album/%d/merge-preview?merge_from_id=%d",
				env.album.ID, sourceAlbum.ID,
			),
			"",
		)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var preview koitoopenapi.MergePreview
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &preview))
		assert.Equal(t, koitoopenapi.AlbumMerge, preview.Mode)
		require.NotNil(t, preview.Scope.SourceAlbumId)
		assert.Equal(t, sourceAlbum.ID, *preview.Scope.SourceAlbumId)
		require.NotNil(t, preview.Scope.TargetAlbumId)
		assert.Equal(t, env.album.ID, *preview.Scope.TargetAlbumId)
		assert.Nil(t, preview.Scope.SourceArtistId)
		assert.Nil(t, preview.Scope.TargetArtistId)
		require.Len(t, preview.Pairs, 1)
		assert.Equal(t, koitoopenapi.MergePreviewPairTierHidden, preview.Pairs[0].Tier)
		require.Len(t, preview.Components, 1)
		assert.Equal(t, koitoopenapi.MergePreviewComponentTierHidden, preview.Components[0].Tier)
	})

	t.Run("preview validation and auth responses", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		artistTarget := fmt.Sprintf("/apis/web/v1/artist/%d/merge-preview", env.artist.ID)
		albumTarget := fmt.Sprintf("/apis/web/v1/album/%d/merge-preview", env.album.ID)

		tests := []struct {
			name       string
			anonymous  bool
			method     string
			target     string
			wantStatus int
		}{
			{name: "artist missing merge_from_id", method: http.MethodGet, target: artistTarget, wantStatus: http.StatusBadRequest},
			{name: "artist equal ids", method: http.MethodGet, target: fmt.Sprintf("%s?merge_from_id=%d", artistTarget, env.artist.ID), wantStatus: http.StatusBadRequest},
			{name: "artist missing target", method: http.MethodGet, target: "/apis/web/v1/artist/999999/merge-preview?merge_from_id=1", wantStatus: http.StatusNotFound},
			{name: "artist unauthorized", anonymous: true, method: http.MethodGet, target: fmt.Sprintf("%s?merge_from_id=999999", artistTarget), wantStatus: http.StatusUnauthorized},
			{name: "album missing merge_from_id", method: http.MethodGet, target: albumTarget, wantStatus: http.StatusBadRequest},
			{name: "album equal ids", method: http.MethodGet, target: fmt.Sprintf("%s?merge_from_id=%d", albumTarget, env.album.ID), wantStatus: http.StatusBadRequest},
			{name: "album missing target", method: http.MethodGet, target: "/apis/web/v1/album/999999/merge-preview?merge_from_id=1", wantStatus: http.StatusNotFound},
			{name: "album unauthorized", anonymous: true, method: http.MethodGet, target: fmt.Sprintf("%s?merge_from_id=999999", albumTarget), wantStatus: http.StatusUnauthorized},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				var rec *httptest.ResponseRecorder
				if tc.anonymous {
					rec = env.doAnonymous(tc.method, tc.target, "")
				} else {
					rec = env.do(tc.method, tc.target, "")
				}
				require.Equal(t, tc.wantStatus, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			})
		}
	})

	t.Run("artist merge with album_merges returns 204", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		ctx := context.Background()
		targetArtist, err := env.store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Contract Target"})
		require.NoError(t, err)
		targetAlbum, err := env.store.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:     env.album.Title,
			ArtistIDs: []int32{targetArtist.ID},
		})
		require.NoError(t, err)
		targetTrack, err := env.store.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     env.track.Title,
			AlbumID:   targetAlbum.ID,
			ArtistIDs: []int32{targetArtist.ID},
			Duration:  env.track.Duration,
		})
		require.NoError(t, err)
		now := time.Now().UTC().Truncate(time.Second)
		for _, listenedAt := range []time.Time{now.Add(-3 * time.Hour), now.Add(-27 * time.Hour)} {
			require.NoError(t, env.store.SaveListen(ctx, db.SaveListenOpts{
				TrackID: targetTrack.ID,
				Time:    listenedAt,
				UserID:  env.user.ID,
				Client:  "contract",
			}))
		}

		previewRec := env.do(
			http.MethodGet,
			fmt.Sprintf(
				"/apis/web/v1/artist/%d/merge-preview?merge_from_id=%d",
				targetArtist.ID, env.artist.ID,
			),
			"",
		)
		require.Equal(t, http.StatusOK, previewRec.Code, "body: %s", previewRec.Body.String())
		var preview koitoopenapi.MergePreview
		require.NoError(t, json.Unmarshal(previewRec.Body.Bytes(), &preview))
		require.Len(t, preview.Pairs, 1)
		pair := preview.Pairs[0]
		require.Equal(t, targetAlbum.ID, pair.SuggestedTargetId)

		body := fmt.Sprintf(
			`{"merge_from_id":%d,"album_merges":[{"album_ids":[%d,%d],"target_album_id":%d}]}`,
			env.artist.ID, pair.SourceAlbumId, pair.TargetAlbumId, pair.TargetAlbumId,
		)
		rec := env.do(
			http.MethodPost,
			fmt.Sprintf("/apis/web/v1/artist/%d/merge", targetArtist.ID),
			body,
		)
		require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
		assert.Empty(t, rec.Body.String())

		_, err = env.store.GetArtist(ctx, db.GetArtistOpts{ID: env.artist.ID})
		require.ErrorIs(t, err, db.ErrNotFound)
		_, err = env.store.GetArtist(ctx, db.GetArtistOpts{ID: targetArtist.ID})
		require.NoError(t, err)
	})
}

func TestOpenAPIContractErrors(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	t.Run("400 invalid path query and body", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		tests := []struct {
			name   string
			method string
			target string
			body   string
		}{
			{
				name:   "invalid path id",
				method: http.MethodGet,
				target: "/apis/web/v1/artist/not-a-number",
			},
			{
				name:   "invalid resolution candidates path id",
				method: http.MethodGet,
				target: "/apis/web/v1/artist/not-a-number/resolution-candidates",
			},
			{
				name:   "invalid limit query",
				method: http.MethodGet,
				target: "/apis/web/v1/top/artists?limit=0",
			},
			{
				name:   "invalid buckets query",
				method: http.MethodGet,
				target: fmt.Sprintf("/apis/web/v1/artist/%d/interest?buckets=0", env.artist.ID),
			},
			{
				name:   "invalid json body",
				method: http.MethodPost,
				target: fmt.Sprintf("/apis/web/v1/artist/%d/aliases", env.artist.ID),
				body:   "{broken",
			},
			{
				name:   "missing required body field",
				method: http.MethodPost,
				target: fmt.Sprintf("/apis/web/v1/artist/%d/aliases", env.artist.ID),
				body:   "{}",
			},
			{
				name:   "invalid api key id",
				method: http.MethodPatch,
				target: "/apis/web/v1/user/apikeys/not-a-number",
				body:   `{"label":"renamed"}`,
			},
			{
				name:   "merge artist into itself",
				method: http.MethodPost,
				target: fmt.Sprintf("/apis/web/v1/artist/%d/merge", env.artist.ID),
				body:   fmt.Sprintf(`{"merge_from_id":%d}`, env.artist.ID),
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec := env.do(tc.method, tc.target, tc.body)
				require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			})
		}
	})

	t.Run("401 protected routes", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		tests := []struct {
			name   string
			method string
			target string
			body   string
		}{
			{name: "current user", method: http.MethodGet, target: "/apis/web/v1/user"},
			{name: "api keys", method: http.MethodGet, target: "/apis/web/v1/user/apikeys"},
			{name: "submit listen", method: http.MethodPost, target: "/apis/web/v1/listens", body: `{}`},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec := env.doAnonymous(tc.method, tc.target, tc.body)
				require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			})
		}
	})

	t.Run("404 missing resources", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		tests := []struct {
			name   string
			method string
			target string
			body   string
		}{
			{name: "artist", method: http.MethodGet, target: "/apis/web/v1/artist/999999"},
			{name: "artist resolution candidates", method: http.MethodGet, target: "/apis/web/v1/artist/999999/resolution-candidates"},
			{name: "album", method: http.MethodGet, target: "/apis/web/v1/album/999999"},
			{name: "track", method: http.MethodGet, target: "/apis/web/v1/track/999999"},
			{
				name:   "update api key",
				method: http.MethodPatch,
				target: "/apis/web/v1/user/apikeys/999999",
				body:   `{"label":"missing"}`,
			},
			{name: "delete api key", method: http.MethodDelete, target: "/apis/web/v1/user/apikeys/999999"},
			{
				name:   "update redirect",
				method: http.MethodPatch,
				target: "/apis/web/v1/redirects/999999",
				body:   `{"enabled":false}`,
			},
			{name: "delete redirect", method: http.MethodDelete, target: "/apis/web/v1/redirects/999999"},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				rec := env.do(tc.method, tc.target, tc.body)
				require.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			})
		}
	})

	t.Run("500 store failure", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, func(store *sqlite.Sqlite) ApplicationStore {
			return failingContractStore{Sqlite: store}
		})
		rec := env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d", env.artist.ID), "")
		require.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotContains(t, rec.Body.String(), "store unavailable")

		rec = env.do(http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", env.artist.ID), "")
		require.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.NotContains(t, rec.Body.String(), "store unavailable")
	})
}
