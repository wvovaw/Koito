package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine"
	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
)

const (
	integrationUsername = "test"
	integrationPassword = "password123"
	integrationAPIKey   = "integration-api-key"
)

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

// integrationEnv is an isolated API instance backed by an in-memory SQLite
// database, a temporary image cache and the exported router assembly.
type integrationEnv struct {
	t          *testing.T
	router     http.Handler
	store      *sqlite.Sqlite
	imageCache *imagecache.Cache
	user       *models.User
	sessionID  string
	apiKey     string
}

func newIntegrationEnv(t *testing.T) *integrationEnv {
	return newIntegrationEnvWithClock(t, nil)
}

func newIntegrationEnvWithClock(t *testing.T, clock ports.Clock) *integrationEnv {
	t.Helper()

	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	cache := memkv.NewStore(10 * time.Minute)
	t.Cleanup(cache.Close)

	imageCache := imagecache.New(t.TempDir())
	router := engine.NewRouter(engine.RouterDeps{
		Store:         store,
		MusicBrainz:   &mbz.MbzErrorCaller{},
		ImageProvider: &images.MockFinder{},
		ImageCache:    imageCache,
		Cache:         cache,
		Clock:         clock,
	})

	ctx := context.Background()
	user, err := store.SaveUser(ctx, db.SaveUserOpts{
		Username: integrationUsername,
		Password: integrationPassword,
		Role:     models.UserRoleAdmin,
	})
	require.NoError(t, err)

	session, err := store.SaveSession(ctx, user.ID, time.Now().Add(24*time.Hour), false)
	require.NoError(t, err)

	_, err = store.SaveApiKey(ctx, db.SaveApiKeyOpts{
		UserID: user.ID,
		Key:    application.HashAPIKey(integrationAPIKey),
		Label:  "integration",
	})
	require.NoError(t, err)

	return &integrationEnv{
		t:          t,
		router:     router,
		store:      store,
		imageCache: imageCache,
		user:       user,
		sessionID:  session.ID.String(),
		apiKey:     integrationAPIKey,
	}
}

func (e *integrationEnv) serve(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func newJSONRequest(method, target, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func (e *integrationEnv) do(method, target, body string) *httptest.ResponseRecorder {
	return e.doWithSession(e.sessionID, method, target, body)
}

func (e *integrationEnv) doAnonymous(method, target, body string) *httptest.ResponseRecorder {
	return e.doWithSession("", method, target, body)
}

func (e *integrationEnv) doWithSession(sessionID, method, target, body string) *httptest.ResponseRecorder {
	req := newJSONRequest(method, target, body)
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sessionID})
	}
	return e.serve(req)
}

func (e *integrationEnv) doWithAPIKey(token, method, target, body string) *httptest.ResponseRecorder {
	req := newJSONRequest(method, target, body)
	if token != "" {
		req.Header.Set("Authorization", "Token "+token)
	}
	return e.serve(req)
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &value), "body: %s", rec.Body.String())
	return value
}

func itoa32(v int32) string {
	return strconv.Itoa(int(v))
}

func newTestDB(t *testing.T) *sqlite.Sqlite {
	t.Helper()
	s, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	require.NoError(t, s.Exec(`INSERT INTO users (username, password) VALUES ('test', 0x123)`))
	return s
}

var integrationBaseTime = time.Date(2024, time.January, 10, 12, 0, 0, 0, time.UTC)

type fixtureListen struct {
	listenedAt       int64
	artistName       string
	artistNames      []string
	artistMBID       string
	releaseName      string
	releaseGroupMBID string
	releaseMBID      string
	trackName        string
	recordingMBID    string
	durationMs       int32
}

func (f fixtureListen) payload() lbz.SubmitListenPayload {
	names := f.artistNames
	if len(names) == 0 {
		names = []string{f.artistName}
	}
	info := lbz.AdditionalInfo{
		SubmissionClient:        "navidrome",
		SubmissionClientVersion: "0.56.1 (fa2cf362)",
		ReleaseMBID:             f.releaseMBID,
		ReleaseGroupMBID:        f.releaseGroupMBID,
		ArtistNames:             names,
		RecordingMBID:           f.recordingMBID,
		DurationMs:              f.durationMs,
	}
	if f.artistMBID != "" {
		info.ArtistMBIDs = []string{f.artistMBID}
	}
	return lbz.SubmitListenPayload{
		ListenedAt: f.listenedAt,
		TrackMeta: lbz.TrackMeta{
			ArtistName:     f.artistName,
			TrackName:      f.trackName,
			ReleaseName:    f.releaseName,
			AdditionalInfo: info,
		},
	}
}

func lbzBody(t *testing.T, listenType lbz.ListenType, listens ...fixtureListen) string {
	t.Helper()
	payloads := make([]lbz.SubmitListenPayload, len(listens))
	for i, listen := range listens {
		payloads[i] = listen.payload()
	}
	data, err := json.Marshal(lbz.SubmitListenRequest{
		ListenType: listenType,
		Payload:    payloads,
	})
	require.NoError(t, err)
	return string(data)
}

var (
	fixtureListenA = fixtureListen{
		listenedAt:       integrationBaseTime.Add(-2 * time.Hour).Unix(),
		artistName:       "さユり",
		artistMBID:       "efc787f0-046f-4a60-beff-77b398c8cdf4",
		releaseName:      "酸欠少女",
		releaseGroupMBID: "3281e0d9-fa44-4337-a8ce-6f264beeae16",
		releaseMBID:      "eb790e90-0065-4852-b47d-bbeede4aa9fc",
		trackName:        "花の塔",
		recordingMBID:    "21524d55-b1f8-45d1-b172-976cba447199",
		durationMs:       275960,
	}
	fixtureListenB = fixtureListen{
		listenedAt:       integrationBaseTime.Unix(),
		artistName:       "キタニタツヤ",
		artistMBID:       "80b3cb83-b7a3-4f79-ad42-8325cefb3626",
		releaseName:      "Where Our Blue Is",
		releaseGroupMBID: "89069d92-e495-462c-b189-3431551868ed",
		releaseMBID:      "e16a49d6-77f3-4d73-b93c-cac855ce6ad5",
		trackName:        "Where Our Blue Is",
		recordingMBID:    "4e909c21-e7a8-404d-b75a-0c8c2926efb0",
		durationMs:       197270,
	}
	fixtureListenC = fixtureListen{
		listenedAt:       integrationBaseTime.Add(-1 * time.Hour).Unix(),
		artistName:       "ネクライトーキー",
		artistMBID:       "1262ab85-308b-46e7-b0b5-91fef8e46b62",
		releaseName:      "ONE!",
		releaseGroupMBID: "14f1aff0-dd19-4b42-82dd-720386b6d4c1",
		releaseMBID:      "7762d7af-7b6c-454f-977e-1b261743e265",
		trackName:        "こんがらがった！",
		recordingMBID:    "8eec4f3f-a059-4217-aad1-fbf82e33e756",
		durationMs:       241560,
	}
	fixtureConflictA = fixtureListen{
		listenedAt:       integrationBaseTime.Unix(),
		artistName:       "さユり",
		artistMBID:       "efc787f0-046f-4a60-beff-77b398c8cdf4",
		releaseName:      "酸欠少女",
		releaseGroupMBID: "3281e0d9-fa44-4337-a8ce-6f264beeae16",
		releaseMBID:      "eb790e90-0065-4852-b47d-bbeede4aa9fc",
		trackName:        "花の塔",
		recordingMBID:    "21524d55-b1f8-45d1-b172-976cba447199",
		durationMs:       275960,
	}
	fixtureConflictB = fixtureListen{
		listenedAt:       integrationBaseTime.Unix(),
		artistName:       "Sayuri",
		artistMBID:       "efc787f0-046f-4a60-beff-77b398c8cdf4",
		releaseName:      "Sanketsu Girl",
		releaseGroupMBID: "3281e0d9-fa44-4337-a8ce-6f264beeae16",
		releaseMBID:      "eb790e90-0065-4852-b47d-bbeede4aa9fc",
		trackName:        "Tower of Flower",
		recordingMBID:    "21524d55-b1f8-45d1-b172-976cba447199",
		durationMs:       241560,
	}
	fixtureMultiArtist = fixtureListen{
		listenedAt:  integrationBaseTime.Add(1 * time.Hour).Unix(),
		artistName:  "Rat Tally feat. Madeline Kenney",
		artistNames: []string{"Rat Tally", "Madeline Kenney"},
		releaseName: "In My Car",
		trackName:   "In My Car",
		durationMs:  197270,
	}
)

func (e *integrationEnv) submitListenBodies(bodies ...string) {
	e.t.Helper()
	for _, body := range bodies {
		rec := e.doWithAPIKey(e.apiKey, http.MethodPost, "/apis/listenbrainz/1/submit-listens", body)
		require.Equal(e.t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(e.t, `{"status": "ok"}`, rec.Body.String())
	}
}

func (e *integrationEnv) submitListenFixtures() {
	e.t.Helper()
	e.submitListenBodies(
		lbzBody(e.t, lbz.ListenTypeSingle, fixtureListenA),
		lbzBody(e.t, lbz.ListenTypeSingle, fixtureListenB),
		lbzBody(e.t, lbz.ListenTypeSingle, fixtureListenC),
	)
}

func (e *integrationEnv) submitConflictingListens() {
	e.t.Helper()
	e.submitListenBodies(
		lbzBody(e.t, lbz.ListenTypeSingle, fixtureConflictA),
		lbzBody(e.t, lbz.ListenTypeSingle, fixtureConflictB),
	)
}

func (e *integrationEnv) login(t *testing.T, username, password string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)
	return e.doAnonymous(http.MethodPost, "/apis/web/v1/login", body)
}
