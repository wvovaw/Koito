package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
)

type relayRecorder struct {
	server      *httptest.Server
	count       atomic.Int32
	mu          sync.Mutex
	auth        string
	contentType string
	path        string
	body        []byte
}

func newRelayRecorder(t *testing.T) *relayRecorder {
	t.Helper()
	r := &relayRecorder{}
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.auth = req.Header.Get("Authorization")
		r.contentType = req.Header.Get("Content-Type")
		r.path = req.URL.Path
		r.body = body
		r.mu.Unlock()
		r.count.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(r.server.Close)
	return r
}

func useLbzRelay(t *testing.T, enabled bool, relayURL, token string) {
	t.Helper()
	useTestConfig(t)
	prevEnabled, prevURL, prevToken := cfg.LbzRelayEnabled(), cfg.LbzRelayUrl(), cfg.LbzRelayToken()
	cfg.SetLbzRelay(enabled, relayURL, token)
	t.Cleanup(func() { cfg.SetLbzRelay(prevEnabled, prevURL, prevToken) })
}

type lbzTestImageProviderAdapter struct {
	provider images.Provider
}

func (a lbzTestImageProviderAdapter) GetArtistImage(ctx context.Context, opts ports.ArtistImageOpts) (string, error) {
	return a.provider.GetArtistImage(ctx, images.ArtistImageOpts{Aliases: opts.Aliases, MBID: opts.MBID})
}

func (a lbzTestImageProviderAdapter) GetAlbumImage(ctx context.Context, opts ports.AlbumImageOpts) (string, error) {
	return a.provider.GetAlbumImage(ctx, images.AlbumImageOpts{
		Artists:           opts.Artists,
		Album:             opts.Album,
		ReleaseMbzID:      opts.ReleaseMbzID,
		ReleaseGroupMbzID: opts.ReleaseGroupMbzID,
	})
}

func (a lbzTestImageProviderAdapter) ValidateImageURL(ctx context.Context, url string) error {
	return images.ValidateImageURL(ctx, url)
}

func (a lbzTestImageProviderAdapter) Shutdown() {
	if a.provider != nil {
		a.provider.Shutdown()
	}
}

func newLbzSubmitListenHandler(store ports.CatalogRepository, mbzc ports.MusicBrainzCaller, provider images.Provider, cache ports.Cache) http.HandlerFunc {
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    store,
		MusicBrainz:   mbzc,
		ImageProvider: lbzTestImageProviderAdapter{provider: provider},
		Cache:         cache,
	})
	return LbzSubmitListenHandler(svc)
}

func newLbzTestCache(t *testing.T) *memkv.InMemoryStore {
	t.Helper()
	cache := memkv.NewStore(time.Minute)
	t.Cleanup(cache.Close)
	return cache
}

func newLbzTestStore(t *testing.T) (*sqlite.Sqlite, *models.User) {
	t.Helper()
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })
	user, err := store.SaveUser(context.Background(), db.SaveUserOpts{
		Username: "lbz-test",
		Password: "password123",
	})
	require.NoError(t, err)
	return store, user
}

func lbzResponseError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	return resp.Error
}

func lbzPayload(artist, track string) lbz.SubmitListenPayload {
	return lbz.SubmitListenPayload{
		TrackMeta: lbz.TrackMeta{ArtistName: artist, TrackName: track},
	}
}

func lbzBody(t *testing.T, req lbz.SubmitListenRequest) string {
	t.Helper()
	b, err := json.Marshal(req)
	require.NoError(t, err)
	return string(b)
}

func doLbzSubmitRequest(h func(http.ResponseWriter, *http.Request), body string, user *models.User) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/apis/listenbrainz/1/submit-listens", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserContextKey, user))
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func requireNoLbzData(t *testing.T, store *sqlite.Sqlite) {
	t.Helper()
	for _, table := range []string{"listens", "tracks", "releases", "artists"} {
		count, err := store.Count("SELECT COUNT(*) FROM " + table)
		require.NoError(t, err)
		require.Zero(t, count, "table %s should be empty", table)
	}
}

type failingLbzSubmitStore struct {
	*sqlite.Sqlite
	err error
}

func (s failingLbzSubmitStore) SaveListen(context.Context, db.SaveListenOpts) error {
	return s.err
}

func TestLbzSubmitListenUnauthorized(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	store, _ := newLbzTestStore(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeSingle,
		Payload:    []lbz.SubmitListenPayload{lbzPayload("Artist", "Track")},
	})

	rec := doLbzSubmitRequest(h, body, nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "unauthorized", lbzResponseError(t, rec))
	requireNoLbzData(t, store)
	require.Never(t, func() bool { return relay.count.Load() > 0 }, 50*time.Millisecond, 5*time.Millisecond)
}

func TestLbzSubmitListenValidation(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	valid := lbzPayload("Artist", "Track")
	tooMany := make([]lbz.SubmitListenPayload, maxListensPerRequest+1)
	for i := range tooMany {
		tooMany[i] = lbzPayload("Artist", "Track")
	}

	cases := []struct {
		name string
		body string
	}{
		{name: "invalid json", body: `{"listen_type":`},
		{name: "empty body", body: ""},
		{name: "missing payload", body: "{}"},
		{name: "empty payload", body: `{"listen_type":"single","payload":[]}`},
		{
			name: "too many payloads",
			body: lbzBody(t, lbz.SubmitListenRequest{ListenType: lbz.ListenTypeImport, Payload: tooMany}),
		},
		{
			name: "single with two payloads",
			body: lbzBody(t, lbz.SubmitListenRequest{ListenType: lbz.ListenTypeSingle, Payload: []lbz.SubmitListenPayload{valid, valid}}),
		},
		{
			name: "playing_now with two payloads",
			body: lbzBody(t, lbz.SubmitListenRequest{ListenType: lbz.ListenTypePlayingNow, Payload: []lbz.SubmitListenPayload{valid, valid}}),
		},
		{
			name: "missing listen type with two payloads",
			body: lbzBody(t, lbz.SubmitListenRequest{Payload: []lbz.SubmitListenPayload{valid, valid}}),
		},
		{
			name: "unknown listen type with two payloads",
			body: lbzBody(t, lbz.SubmitListenRequest{ListenType: "bogus", Payload: []lbz.SubmitListenPayload{valid, valid}}),
		},
		{
			name: "missing artist name",
			body: lbzBody(t, lbz.SubmitListenRequest{
				ListenType: lbz.ListenTypeSingle,
				Payload:    []lbz.SubmitListenPayload{{TrackMeta: lbz.TrackMeta{TrackName: "Track"}}},
			}),
		},
		{
			name: "missing track name",
			body: lbzBody(t, lbz.SubmitListenRequest{
				ListenType: lbz.ListenTypeSingle,
				Payload:    []lbz.SubmitListenPayload{{TrackMeta: lbz.TrackMeta{ArtistName: "Artist"}}},
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, user := newLbzTestStore(t)
			h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))

			rec := doLbzSubmitRequest(h, tc.body, user)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
			require.NotEmpty(t, lbzResponseError(t, rec))
			requireNoLbzData(t, store)
		})
	}
	require.Never(t, func() bool { return relay.count.Load() > 0 }, 50*time.Millisecond, 5*time.Millisecond)
}

func TestLbzSubmitListenPartialBatchNotSaved(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	store, user := newLbzTestStore(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeImport,
		Payload: []lbz.SubmitListenPayload{
			lbzPayload("First Artist", "First Track"),
			{TrackMeta: lbz.TrackMeta{ArtistName: "Second Artist"}},
		},
	})

	rec := doLbzSubmitRequest(h, body, user)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	requireNoLbzData(t, store)
	require.Never(t, func() bool { return relay.count.Load() > 0 }, 50*time.Millisecond, 5*time.Millisecond)
}

func TestLbzSubmitListenDefaultsToSingle(t *testing.T) {
	useLbzRelay(t, false, "", "")

	cases := []struct {
		name       string
		listenType lbz.ListenType
	}{
		{name: "missing listen type", listenType: ""},
		{name: "unknown listen type", listenType: "bogus"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, user := newLbzTestStore(t)
			h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
			body := lbzBody(t, lbz.SubmitListenRequest{
				ListenType: tc.listenType,
				Payload:    []lbz.SubmitListenPayload{lbzPayload("Artist", "Track")},
			})

			rec := doLbzSubmitRequest(h, body, user)
			require.Equal(t, http.StatusOK, rec.Code)
			count, err := store.Count("SELECT COUNT(*) FROM listens")
			require.NoError(t, err)
			require.Equal(t, 1, count)
		})
	}
}

func TestLbzSubmitListenIgnoresInvalidUUIDs(t *testing.T) {
	useLbzRelay(t, false, "", "")

	store, user := newLbzTestStore(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeSingle,
		Payload: []lbz.SubmitListenPayload{{
			TrackMeta: lbz.TrackMeta{
				ArtistName: "Artist",
				TrackName:  "Track",
				AdditionalInfo: lbz.AdditionalInfo{
					ArtistMBIDs:      []string{"not-a-uuid"},
					RecordingMBID:    "not-a-uuid",
					ReleaseMBID:      "not-a-uuid",
					ReleaseGroupMBID: "not-a-uuid",
				},
			},
		}},
	})

	rec := doLbzSubmitRequest(h, body, user)
	require.Equal(t, http.StatusOK, rec.Code)
	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)
}

func TestLbzSubmitListenDoesNotRelayErrors(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	validBody := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeSingle,
		Payload:    []lbz.SubmitListenPayload{lbzPayload("Artist", "Track")},
	})

	t.Run("invalid json", func(t *testing.T) {
		store, user := newLbzTestStore(t)
		h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
		rec := doLbzSubmitRequest(h, `{"listen_type":`, user)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		requireNoLbzData(t, store)
	})

	t.Run("validation error", func(t *testing.T) {
		store, user := newLbzTestStore(t)
		h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
		rec := doLbzSubmitRequest(h, `{"listen_type":"single","payload":[]}`, user)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		requireNoLbzData(t, store)
	})

	t.Run("partial batch", func(t *testing.T) {
		store, user := newLbzTestStore(t)
		h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
		body := lbzBody(t, lbz.SubmitListenRequest{
			ListenType: lbz.ListenTypeImport,
			Payload: []lbz.SubmitListenPayload{
				lbzPayload("First Artist", "First Track"),
				{TrackMeta: lbz.TrackMeta{ArtistName: "Second Artist"}},
			},
		})
		rec := doLbzSubmitRequest(h, body, user)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		requireNoLbzData(t, store)
	})

	t.Run("submit error", func(t *testing.T) {
		store, user := newLbzTestStore(t)
		failing := &failingLbzSubmitStore{Sqlite: store, err: errors.New("save failed")}
		h := newLbzSubmitListenHandler(failing, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
		rec := doLbzSubmitRequest(h, validBody, user)
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		require.Equal(t, `{"status": "internal server error"}`, rec.Body.String())
	})

	require.Never(t, func() bool { return relay.count.Load() > 0 }, 50*time.Millisecond, 5*time.Millisecond)
}

func TestLbzSubmitListenRelaysSuccessfulSubmission(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	store, user := newLbzTestStore(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeSingle,
		Payload:    []lbz.SubmitListenPayload{lbzPayload("Relay Artist", "Relay Track")},
	})

	rec := doLbzSubmitRequest(h, body, user)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, `{"status": "ok"}`, rec.Body.String())
	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Equal(t, 1, count)

	require.Eventually(t, func() bool { return relay.count.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
	relay.mu.Lock()
	gotAuth, gotContentType, gotPath, gotBody := relay.auth, relay.contentType, relay.path, string(relay.body)
	relay.mu.Unlock()
	require.Equal(t, "Token relay-token", gotAuth)
	require.Equal(t, "application/json", gotContentType)
	require.Equal(t, "/submit-listens", gotPath)
	require.Equal(t, body, gotBody)
	require.Eventually(t, func() bool { return len(lbzRelaySem) == 0 }, 2*time.Second, time.Millisecond)
}

func TestLbzSubmitListenRelaysPlayingNow(t *testing.T) {
	relay := newRelayRecorder(t)
	useLbzRelay(t, true, relay.server.URL, "relay-token")

	store, user := newLbzTestStore(t)
	cache := newLbzTestCache(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, cache)
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypePlayingNow,
		Payload:    []lbz.SubmitListenPayload{lbzPayload("Now Artist", "Now Track")},
	})

	rec := doLbzSubmitRequest(h, body, user)
	require.Equal(t, http.StatusOK, rec.Code)
	count, err := store.Count("SELECT COUNT(*) FROM listens")
	require.NoError(t, err)
	require.Zero(t, count)
	_, ok := cache.Get(strconv.Itoa(int(user.ID)))
	require.True(t, ok, "playing_now must write to the injected cache")

	require.Eventually(t, func() bool { return relay.count.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
	require.Eventually(t, func() bool { return len(lbzRelaySem) == 0 }, 2*time.Second, time.Millisecond)
}

func TestLbzSubmitListenLimitsConcurrentRelays(t *testing.T) {
	require.Eventually(t, func() bool { return len(lbzRelaySem) == 0 }, 2*time.Second, time.Millisecond)

	entered := make(chan struct{}, maxConcurrentLbzRelays+4)
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }

	var total, active, maxActive atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		total.Add(1)
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		entered <- struct{}{}
		<-release
		active.Add(-1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(func() {
		unblock()
		srv.Close()
	})
	useLbzRelay(t, true, srv.URL, "relay-token")

	store, user := newLbzTestStore(t)
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, &images.MockFinder{}, newLbzTestCache(t))
	send := func(i int) {
		body := lbzBody(t, lbz.SubmitListenRequest{
			ListenType: lbz.ListenTypeSingle,
			Payload:    []lbz.SubmitListenPayload{lbzPayload(fmt.Sprintf("Artist %d", i), fmt.Sprintf("Track %d", i))},
		})
		rec := doLbzSubmitRequest(h, body, user)
		require.Equal(t, http.StatusOK, rec.Code)
	}

	for i := 0; i < maxConcurrentLbzRelays; i++ {
		send(i)
	}
	for i := 0; i < maxConcurrentLbzRelays; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatalf("relay request %d did not reach server", i+1)
		}
	}

	for i := 0; i < 2; i++ {
		send(maxConcurrentLbzRelays + i)
	}
	require.Never(t, func() bool { return total.Load() > maxConcurrentLbzRelays }, 100*time.Millisecond, 5*time.Millisecond)
	require.EqualValues(t, maxConcurrentLbzRelays, total.Load())
	require.LessOrEqual(t, maxActive.Load(), int32(maxConcurrentLbzRelays))

	unblock()
	require.Eventually(t, func() bool { return len(lbzRelaySem) == 0 }, 2*time.Second, time.Millisecond)
	require.EqualValues(t, maxConcurrentLbzRelays, total.Load())
}

type countingImageProvider struct {
	artistCalls int
	albumCalls  int
}

func (p *countingImageProvider) GetArtistImage(ctx context.Context, opts images.ArtistImageOpts) (string, error) {
	p.artistCalls++
	return "", nil
}

func (p *countingImageProvider) GetAlbumImage(ctx context.Context, opts images.AlbumImageOpts) (string, error) {
	p.albumCalls++
	return "", nil
}

func (p *countingImageProvider) ValidateImageURL(context.Context, string) error { return nil }

func (p *countingImageProvider) Shutdown() {}

func TestLbzSubmitListenUsesImageProvider(t *testing.T) {
	useLbzRelay(t, false, "", "")

	store, user := newLbzTestStore(t)
	provider := &countingImageProvider{}
	h := newLbzSubmitListenHandler(store, &mbz.MbzMockCaller{}, provider, newLbzTestCache(t))
	body := lbzBody(t, lbz.SubmitListenRequest{
		ListenType: lbz.ListenTypeSingle,
		Payload:    []lbz.SubmitListenPayload{lbzPayload("Provider Artist", "Provider Track")},
	})

	rec := doLbzSubmitRequest(h, body, user)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, provider.artistCalls)
	require.Equal(t, 1, provider.albumCalls)
}
