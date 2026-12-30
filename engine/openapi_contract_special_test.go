package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	koitoopenapi "github.com/gabehf/koito/internal/api/openapi"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
)

type failingExportContractStore struct {
	*sqlite.Sqlite
}

func (failingExportContractStore) GetExportPage(context.Context, db.GetExportPageOpts) ([]*db.ExportItem, error) {
	return nil, errors.New("export storage unavailable")
}

type failingListenContractStore struct {
	*sqlite.Sqlite
}

func (failingListenContractStore) SaveListen(context.Context, db.SaveListenOpts) error {
	return errors.New("listen storage unavailable")
}

type failingImageUpdateContractStore struct {
	*sqlite.Sqlite
}

func (failingImageUpdateContractStore) UpdateArtist(context.Context, db.UpdateArtistOpts) error {
	return errors.New("artist update unavailable")
}

type contractRelay struct {
	server      *httptest.Server
	count       atomic.Int32
	mu          sync.Mutex
	method      string
	path        string
	auth        string
	contentType string
	body        []byte
}

func newContractRelay(t *testing.T) *contractRelay {
	t.Helper()
	r := &contractRelay{}
	r.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.method = req.Method
		r.path = req.URL.Path
		r.auth = req.Header.Get("Authorization")
		r.contentType = req.Header.Get("Content-Type")
		r.body = body
		r.mu.Unlock()
		r.count.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(r.server.Close)
	return r
}

func useContractLbzRelay(t *testing.T, enabled bool, relayURL, token string) {
	t.Helper()
	prevEnabled, prevURL, prevToken := cfg.LbzRelayEnabled(), cfg.LbzRelayUrl(), cfg.LbzRelayToken()
	cfg.SetLbzRelay(enabled, relayURL, token)
	t.Cleanup(func() { cfg.SetLbzRelay(prevEnabled, prevURL, prevToken) })
}

func useContractLoginGate(t *testing.T, enabled bool) {
	t.Helper()
	prev := cfg.LoginGate()
	cfg.SetLoginGate(enabled)
	t.Cleanup(func() { cfg.SetLoginGate(prev) })
}

func contractMultipartRequest(
	t *testing.T,
	target string,
	fieldName string,
	fileName string,
	content []byte,
	token string,
) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	switch fieldName {
	case "":
	case "image_url":
		require.NoError(t, writer.WriteField(fieldName, string(content)))
	default:
		part, err := writer.CreateFormFile(fieldName, fileName)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPatch, target, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Token "+token)
	}
	return req
}

func (e *openAPIContractEnv) doWithSession(method, target, body, sessionID string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if sessionID != "" {
		req.AddCookie(&http.Cookie{Name: "koito_session", Value: sessionID})
	}
	return e.doRequest(req)
}

func TestOpenAPIContractSpecialImageUpload(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)
	env := newOpenAPIContractEnv(t, specRouter, nil)
	imageBytes, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
	require.NoError(t, err)
	require.NotEmpty(t, imageBytes)

	t.Run("artist upload file returns image uuid and serves cached webp", func(t *testing.T) {
		req := contractMultipartRequest(
			t,
			"/apis/web/v1/artist/"+itoa32(env.artist.ID)+"/image",
			"image",
			"yuu.jpg",
			imageBytes,
			env.apiKeyToken,
		)
		rec := env.doRequest(req)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var resp koitoopenapi.ImageUploadResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.Success)
		assert.NotEqual(t, uuid.Nil, resp.Image)

		stored, err := env.store.GetArtist(context.Background(), db.GetArtistOpts{ID: env.artist.ID})
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.Equal(t, resp.Image.String(), extractImageUUID(stored.Image.Small))

		imageRec := env.doAnonymous(
			http.MethodGet,
			"/image/"+resp.Image.String()+"/128x128.webp",
			"",
		)
		require.Equal(t, http.StatusOK, imageRec.Code, "body: %s", imageRec.Body.String())
		assert.Equal(t, "image/webp", imageRec.Header().Get("Content-Type"))
		assert.NotEmpty(t, imageRec.Body.Bytes())
	})

	t.Run("album upload image_url returns image uuid", func(t *testing.T) {
		imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(imageBytes)
		}))
		t.Cleanup(imageServer.Close)

		req := contractMultipartRequest(
			t,
			"/apis/web/v1/album/"+itoa32(env.album.ID)+"/image",
			"image_url",
			"",
			[]byte(imageServer.URL+"/cover.jpg"),
			env.apiKeyToken,
		)
		rec := env.doRequest(req)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

		var resp koitoopenapi.ImageUploadResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.Success)
		assert.NotEqual(t, uuid.Nil, resp.Image)
	})

	t.Run("errors return unified json errors", func(t *testing.T) {
		tests := []struct {
			name   string
			target string
			field  string
			file   string
			body   []byte
			token  string
		}{
			{
				name:   "unauthorized",
				target: "/apis/web/v1/artist/" + itoa32(env.artist.ID) + "/image",
				field:  "image",
				file:   "yuu.jpg",
				body:   imageBytes,
			},
			{
				name:   "missing image field",
				target: "/apis/web/v1/artist/" + itoa32(env.artist.ID) + "/image",
				field:  "",
				token:  env.apiKeyToken,
			},
			{
				name:   "non-image upload",
				target: "/apis/web/v1/artist/" + itoa32(env.artist.ID) + "/image",
				field:  "image",
				file:   "notes.txt",
				body:   []byte("plain text"),
				token:  env.apiKeyToken,
			},
			{
				name:   "invalid artist id",
				target: "/apis/web/v1/artist/not-a-number/image",
				field:  "image_url",
				body:   []byte("https://images.example/cover.jpg"),
				token:  env.apiKeyToken,
			},
			{
				name:   "missing artist",
				target: "/apis/web/v1/artist/999999/image",
				field:  "image_url",
				body:   []byte("https://images.example/cover.jpg"),
				token:  env.apiKeyToken,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				req := contractMultipartRequest(t, tc.target, tc.field, tc.file, tc.body, tc.token)
				rec := env.doRequest(req)
				wantStatus := http.StatusBadRequest
				if tc.name == "unauthorized" {
					wantStatus = http.StatusUnauthorized
				}
				require.Equal(t, wantStatus, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				var body koitoopenapi.Error
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.NotEmpty(t, body.Error)
			})
		}
	})

	t.Run("update failure returns 500 error", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, func(store *sqlite.Sqlite) ApplicationStore {
			return failingImageUpdateContractStore{Sqlite: store}
		})
		req := contractMultipartRequest(
			t,
			"/apis/web/v1/artist/"+itoa32(env.artist.ID)+"/image",
			"image",
			"yuu.jpg",
			imageBytes,
			env.apiKeyToken,
		)
		rec := env.doRequest(req)
		require.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var body koitoopenapi.Error
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "artist image could not be updated", body.Error)
	})
}

func TestOpenAPIContractSpecialExport(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	t.Run("streams export with attachment headers", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.do(http.MethodGet, "/apis/web/v1/export", "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, `attachment; filename="koito_export.json"`, rec.Header().Get("Content-Disposition"))

		var export koitoopenapi.KoitoExport
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &export))
		assert.Equal(t, koitoopenapi.KoitoExportVersionN1, export.Version)
		assert.Equal(t, "contract", export.User)
		assert.False(t, export.ExportedAt.IsZero())
		require.Len(t, export.Listens, 2)
		for _, listen := range export.Listens {
			assert.Equal(t, "contract", listen.Client)
			assert.False(t, listen.ListenedAt.IsZero())
			assert.NotNil(t, listen.Track.Aliases)
			assert.NotEmpty(t, listen.Track.Aliases)
			assert.NotNil(t, listen.Album.Aliases)
			assert.NotEmpty(t, listen.Album.Aliases)
			require.NotEmpty(t, listen.Artists)
			assert.NotNil(t, listen.Artists[0].Aliases)
			assert.NotEmpty(t, listen.Artists[0].Aliases)
		}
	})

	t.Run("unauthorized has error without export headers", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)
		rec := env.doAnonymous(http.MethodGet, "/apis/web/v1/export", "")
		require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Empty(t, rec.Header().Get("Content-Disposition"))
		var body koitoopenapi.Error
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.NotEmpty(t, body.Error)
	})

	t.Run("pre-stream store failure returns 500 error without export headers", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, func(store *sqlite.Sqlite) ApplicationStore {
			return failingExportContractStore{Sqlite: store}
		})
		rec := env.do(http.MethodGet, "/apis/web/v1/export", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Empty(t, rec.Header().Get("Content-Disposition"))
		assert.NotContains(t, rec.Body.String(), "export storage unavailable")
		var body koitoopenapi.Error
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.NotEmpty(t, body.Error)
	})
}

func TestOpenAPIContractSpecialLbz(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	validSubmitBody := func(artist, track string) string {
		body, err := json.Marshal(map[string]any{
			"listen_type": "single",
			"payload": []map[string]any{{
				"track_metadata": map[string]string{
					"artist_name": artist,
					"track_name":  track,
				},
			}},
		})
		require.NoError(t, err)
		return string(body)
	}

	t.Run("submit listens success", func(t *testing.T) {
		useContractLbzRelay(t, false, "", "")
		env := newOpenAPIContractEnv(t, specRouter, nil)
		body := validSubmitBody("LBZ Artist", "LBZ Track")
		rec := env.do(http.MethodPost, "/apis/listenbrainz/1/submit-listens", body)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var resp koitoopenapi.LbzStatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "ok", resp.Status)

		count, err := env.store.Count("SELECT COUNT(*) FROM listens")
		require.NoError(t, err)
		require.Equal(t, 3, count)
	})

	t.Run("submit listens errors", func(t *testing.T) {
		useContractLbzRelay(t, false, "", "")
		env := newOpenAPIContractEnv(t, specRouter, nil)
		tests := []struct {
			name  string
			body  string
			token string
			want  int
		}{
			{
				name:  "invalid json",
				body:  `{"listen_type":`,
				token: env.apiKeyToken,
				want:  http.StatusBadRequest,
			},
			{
				name:  "empty payload",
				body:  `{"listen_type":"single","payload":[]}`,
				token: env.apiKeyToken,
				want:  http.StatusBadRequest,
			},
			{
				name:  "missing required metadata",
				body:  `{"listen_type":"single","payload":[{"track_metadata":{"artist_name":"Artist"}}]}`,
				token: env.apiKeyToken,
				want:  http.StatusBadRequest,
			},
			{
				name:  "unauthorized",
				body:  validSubmitBody("Unauthorized Artist", "Unauthorized Track"),
				token: "",
				want:  http.StatusUnauthorized,
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, "/apis/listenbrainz/1/submit-listens", strings.NewReader(tc.body))
				req.Header.Set("Content-Type", "application/json")
				if tc.token != "" {
					req.Header.Set("Authorization", "Token "+tc.token)
				}
				rec := env.doRequest(req)
				require.Equal(t, tc.want, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				var body koitoopenapi.Error
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.NotEmpty(t, body.Error)
			})
		}
	})

	t.Run("submit listens store failure returns legacy 500 body", func(t *testing.T) {
		useContractLbzRelay(t, false, "", "")
		env := newOpenAPIContractEnv(t, specRouter, func(store *sqlite.Sqlite) ApplicationStore {
			return failingListenContractStore{Sqlite: store}
		})
		body := validSubmitBody("Failing Artist", "Failing Track")
		rec := env.do(http.MethodPost, "/apis/listenbrainz/1/submit-listens", body)
		require.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var resp koitoopenapi.LbzStatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "internal server error", resp.Status)
	})

	t.Run("successful submission is relayed with token and original body", func(t *testing.T) {
		relay := newContractRelay(t)
		useContractLbzRelay(t, true, relay.server.URL, "relay-secret")
		env := newOpenAPIContractEnv(t, specRouter, nil)
		body := validSubmitBody("Relay Artist", "Relay Track")
		rec := env.do(http.MethodPost, "/apis/listenbrainz/1/submit-listens", body)
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		require.Eventually(t, func() bool { return relay.count.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
		relay.mu.Lock()
		gotMethod, gotPath, gotAuth, gotContentType, gotBody :=
			relay.method, relay.path, relay.auth, relay.contentType, string(relay.body)
		relay.mu.Unlock()
		assert.Equal(t, http.MethodPost, gotMethod)
		assert.Equal(t, "/submit-listens", gotPath)
		assert.Equal(t, "Token relay-secret", gotAuth)
		assert.Equal(t, "application/json", gotContentType)
		assert.Equal(t, body, gotBody)
	})

	t.Run("validation and auth errors are not relayed", func(t *testing.T) {
		relay := newContractRelay(t)
		useContractLbzRelay(t, true, relay.server.URL, "relay-secret")
		env := newOpenAPIContractEnv(t, specRouter, nil)

		req := httptest.NewRequest(http.MethodPost, "/apis/listenbrainz/1/submit-listens", strings.NewReader(`{"listen_type":"single","payload":[]}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Token "+env.apiKeyToken)
		rec := env.doRequest(req)
		require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
		require.Never(t, func() bool { return relay.count.Load() > 0 }, 50*time.Millisecond, 5*time.Millisecond)
	})

	t.Run("validate-token success and errors", func(t *testing.T) {
		env := newOpenAPIContractEnv(t, specRouter, nil)

		rec := env.do(http.MethodGet, "/apis/listenbrainz/1/validate-token", "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		var resp koitoopenapi.LbzValidateResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, int32(http.StatusOK), resp.Code)
		require.NotNil(t, resp.Message)
		assert.Equal(t, "Token valid.", *resp.Message)
		require.NotNil(t, resp.Valid)
		assert.True(t, *resp.Valid)
		require.NotNil(t, resp.UserName)
		assert.Equal(t, "contract", *resp.UserName)

		tests := []struct {
			name   string
			token  string
			cookie string
		}{
			{name: "missing credentials"},
			{name: "invalid key", token: "wrong-key"},
		}
		session, err := env.store.SaveSession(context.Background(), env.user.ID, time.Now().Add(time.Hour), false)
		require.NoError(t, err)
		tests = append(tests, struct {
			name   string
			token  string
			cookie string
		}{name: "session cookie not accepted", cookie: session.ID.String()})

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/apis/listenbrainz/1/validate-token", nil)
				if tc.token != "" {
					req.Header.Set("Authorization", "Token "+tc.token)
				}
				if tc.cookie != "" {
					req.AddCookie(&http.Cookie{Name: "koito_session", Value: tc.cookie})
				}
				rec := env.doRequest(req)
				require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				var body koitoopenapi.Error
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
				assert.NotEmpty(t, body.Error)
			})
		}
	})
}

func TestOpenAPIContractSpecialLoginGate(t *testing.T) {
	specRouter := newOpenAPIContractRouter(t)

	for _, gateEnabled := range []bool{false, true} {
		gateName := "off"
		if gateEnabled {
			gateName = "on"
		}
		t.Run("login gate "+gateName, func(t *testing.T) {
			useContractLoginGate(t, gateEnabled)
			env := newOpenAPIContractEnv(t, specRouter, nil)
			env.ready.Store(true)

			session, err := env.store.SaveSession(context.Background(), env.user.ID, time.Now().Add(time.Hour), false)
			require.NoError(t, err)
			sessionID := session.ID.String()

			t.Run("public routes work without auth", func(t *testing.T) {
				rec := env.doAnonymous(http.MethodGet, "/apis/web/v1/config", "")
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

				rec = env.doAnonymous(http.MethodGet, "/apis/web/v1/health", "")
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

				rec = env.doAnonymous(
					http.MethodPost,
					"/apis/web/v1/login",
					`{"username":"contract","password":"contract-pass-123"}`,
				)
				require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
				assert.Contains(t, rec.Header().Get("Set-Cookie"), "koito_session=")

				rec = env.doAnonymous(http.MethodPost, "/apis/web/v1/logout", "")
				require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
				assert.Contains(t, rec.Header().Get("Set-Cookie"), "koito_session=")
			})

			t.Run("login gated reads", func(t *testing.T) {
				artistTarget := "/apis/web/v1/artist/" + itoa32(env.artist.ID)
				reads := []string{
					artistTarget,
					artistTarget + "/aliases",
					artistTarget + "/interest?buckets=2",
					"/apis/web/v1/album/" + itoa32(env.album.ID),
					"/apis/web/v1/album/" + itoa32(env.album.ID) + "/artists",
					"/apis/web/v1/album/" + itoa32(env.album.ID) + "/aliases",
					"/apis/web/v1/album/" + itoa32(env.album.ID) + "/interest?buckets=2",
					"/apis/web/v1/track/" + itoa32(env.track.ID),
					"/apis/web/v1/track/" + itoa32(env.track.ID) + "/artists",
					"/apis/web/v1/track/" + itoa32(env.track.ID) + "/aliases",
					"/apis/web/v1/track/" + itoa32(env.track.ID) + "/interest?buckets=2",
					"/apis/web/v1/top/tracks?limit=1&page=1&period=all_time",
					"/apis/web/v1/top/albums?limit=1&page=1&period=all_time",
					"/apis/web/v1/top/artists?limit=1&page=1&period=all_time",
					"/apis/web/v1/artist-countries?period=all_time",
					"/apis/web/v1/artist-countries/US/artists?limit=1&page=1&period=all_time",
					"/apis/web/v1/artists/unresolved",
					"/apis/web/v1/listens?limit=1&page=1&period=all_time",
					"/apis/web/v1/redirects",
					"/apis/web/v1/listen-activity?step=day&range=2&tz=UTC",
					"/apis/web/v1/first-activity",
					"/apis/web/v1/now-playing",
					"/apis/web/v1/stats?period=all_time&tz=UTC",
					"/apis/web/v1/search?q=Contract",
					"/apis/web/v1/summary?period=all_time&tz=UTC",
				}
				if !gateEnabled {
					for _, target := range reads {
						rec := env.doAnonymous(http.MethodGet, target, "")
						require.Equal(t, http.StatusOK, rec.Code, "%s body: %s", target, rec.Body.String())
					}
					return
				}

				for _, target := range reads {
					rec := env.doAnonymous(http.MethodGet, target, "")
					require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
					assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				}

				rec := env.doWithSession(http.MethodGet, artistTarget, "", sessionID)
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

				rec = env.doWithToken(http.MethodGet, artistTarget, "", "wrong-key")
				require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())

				rec = env.do(http.MethodGet, artistTarget, "")
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
			})

			t.Run("protected routes require auth in both modes", func(t *testing.T) {
				tests := []struct {
					name   string
					method string
					target string
					body   string
				}{
					{name: "current user", method: http.MethodGet, target: "/apis/web/v1/user"},
					{name: "export", method: http.MethodGet, target: "/apis/web/v1/export"},
					{name: "api keys", method: http.MethodGet, target: "/apis/web/v1/user/apikeys"},
					{name: "listen mutation", method: http.MethodPost, target: "/apis/web/v1/listens", body: `{}`},
					{name: "purge data", method: http.MethodDelete, target: "/apis/web/v1/data"},
					{name: "lbz validate", method: http.MethodGet, target: "/apis/listenbrainz/1/validate-token"},
				}
				for _, tc := range tests {
					t.Run(tc.name, func(t *testing.T) {
						rec := env.doAnonymous(tc.method, tc.target, tc.body)
						require.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
						assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
					})
				}

				rec := env.do(http.MethodGet, "/apis/web/v1/user", "")
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
				rec = env.doWithSession(http.MethodGet, "/apis/web/v1/user", "", sessionID)
				require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
			})
		})
	}
}

func itoa32(v int32) string {
	return strconv.Itoa(int(v))
}

func extractImageUUID(imageURL string) string {
	parts := strings.Split(imageURL, "/")
	if len(parts) < 4 {
		return ""
	}
	return parts[2]
}
