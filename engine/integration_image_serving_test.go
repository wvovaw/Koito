package engine_test

import (
	"bytes"
	"context"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "golang.org/x/image/webp"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/db"
)

func TestIntegrationImageServingHeadersAndSizes(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	imageBytes, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
	require.NoError(t, err)
	upload := env.serve(newImageUploadRequest(t, "/apis/web/v1/artist/1/image", env.sessionID, imageBytes))
	require.Equal(t, http.StatusOK, upload.Code, "body: %s", upload.Body.String())
	resp := decodeResponse[handlers.ReplaceImageResponse](t, upload)
	require.True(t, resp.Success)
	id, err := uuid.Parse(resp.Image)
	require.NoError(t, err)

	sizes := []struct {
		name string
		side int
	}{
		{name: "64x64", side: 64},
		{name: "128x128", side: 128},
		{name: "300x300", side: 280},
		{name: "640x640", side: 280},
		{name: "1000x1000", side: 280},
	}
	var smallBody []byte
	var smallHeaders http.Header
	for _, tc := range sizes {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doAnonymous(http.MethodGet, "/image/"+id.String()+"/"+tc.name+".webp", "")
			require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
			assert.Equal(t, "image/webp", rec.Header().Get("Content-Type"))
			assert.Equal(t, "public, max-age=2592000", rec.Header().Get("Cache-Control"))
			assert.Equal(t, "bytes", rec.Header().Get("Accept-Ranges"))
			assert.NotEmpty(t, rec.Header().Get("Last-Modified"))
			assert.Equal(t, strconv.Itoa(rec.Body.Len()), rec.Header().Get("Content-Length"))

			cfg, format, err := image.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
			require.NoError(t, err)
			assert.Equal(t, "webp", format)
			assert.Equal(t, image.Pt(tc.side, tc.side), image.Pt(cfg.Width, cfg.Height))
			assert.FileExists(t, env.imageCache.BuildImagePath(id, imagecache.ImageSize(tc.name)))

			if tc.name == "128x128" {
				smallBody = bytes.Clone(rec.Body.Bytes())
				smallHeaders = rec.Header().Clone()
			}
		})
	}
	require.NotEmpty(t, smallBody)

	url := "/image/" + id.String() + "/128x128.webp"

	t.Run("head", func(t *testing.T) {
		rec := env.doAnonymous(http.MethodHead, url, "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.Bytes())
		assert.Equal(t, "image/webp", rec.Header().Get("Content-Type"))
		assert.Equal(t, "public, max-age=2592000", rec.Header().Get("Cache-Control"))
		assert.Equal(t, strconv.Itoa(len(smallBody)), rec.Header().Get("Content-Length"))
	})

	t.Run("conditional if-modified-since", func(t *testing.T) {
		req := newJSONRequest(http.MethodGet, url, "")
		lastModified := smallHeaders.Get("Last-Modified")
		require.NotEmpty(t, lastModified)
		req.Header.Set("If-Modified-Since", lastModified)
		rec := env.serve(req)
		assert.Equal(t, http.StatusNotModified, rec.Code)
		assert.Empty(t, rec.Body.Bytes())
	})

	t.Run("range", func(t *testing.T) {
		req := newJSONRequest(http.MethodGet, url, "")
		req.Header.Set("Range", "bytes=0-3")
		rec := env.serve(req)
		require.Equal(t, http.StatusPartialContent, rec.Code)
		assert.Equal(t, "RIFF", rec.Body.String())
		assert.Equal(t, "bytes 0-3/"+strconv.Itoa(len(smallBody)), rec.Header().Get("Content-Range"))
	})
}

func TestIntegrationImageServingErrors(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	t.Run("invalid uuid", func(t *testing.T) {
		rec := env.doAnonymous(http.MethodGet, "/image/not-a-uuid/128x128.webp", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		body := decodeResponse[struct {
			Error string `json:"error"`
		}](t, rec)
		assert.Equal(t, "invalid image id", body.Error)
	})

	t.Run("missing image", func(t *testing.T) {
		rec := env.doAnonymous(http.MethodGet, "/image/"+uuid.NewString()+"/128x128.webp", "")
		require.Equal(t, http.StatusNotFound, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		body := decodeResponse[struct {
			Error string `json:"error"`
		}](t, rec)
		assert.Equal(t, "image not found", body.Error)
	})

	t.Run("invalid filename sizes", func(t *testing.T) {
		id := uuid.New()
		imageBytes, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
		require.NoError(t, err)
		require.NoError(t, env.imageCache.SaveImage(id, bytes.NewReader(imageBytes)))

		for _, filename := range []string{"bogus.webp", "source.webp"} {
			t.Run(filename, func(t *testing.T) {
				rec := env.doAnonymous(http.MethodGet, "/image/"+id.String()+"/"+filename, "")
				require.Equal(t, http.StatusNotFound, rec.Code, "body: %s", rec.Body.String())
				assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
				body := decodeResponse[struct {
					Error string `json:"error"`
				}](t, rec)
				assert.Equal(t, "image not found", body.Error)
			})
		}
	})

	t.Run("corrupt legacy source", func(t *testing.T) {
		id := uuid.New()
		sourcePath := env.imageCache.BuildImagePath(id, imagecache.ImageSizeSource)
		require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0755))
		require.NoError(t, os.WriteFile(sourcePath, []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), 0644))

		rec := env.doAnonymous(http.MethodGet, "/image/"+id.String()+"/128x128.webp", "")
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		body := decodeResponse[struct {
			Error string `json:"error"`
		}](t, rec)
		assert.Equal(t, "internal server error", body.Error)
		assert.NoFileExists(t, env.imageCache.BuildImagePath(id, imagecache.ImageSizeSmall))
	})

	t.Run("download failure serves default svg", func(t *testing.T) {
		imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer imageServer.Close()

		id := uuid.New()
		require.NoError(t, env.store.UpdateArtist(context.Background(), db.UpdateArtistOpts{
			ID:       1,
			Image:    id,
			ImageSrc: imageServer.URL + "/cover.jpg",
		}))
		rec := env.doAnonymous(http.MethodGet, "/image/"+id.String()+"/128x128.webp", "")
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "image/svg+xml", rec.Header().Get("Content-Type"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Body.String(), `<svg`)
		assert.Contains(t, rec.Body.String(), `width="128"`)
		assert.NoFileExists(t, env.imageCache.BuildImagePath(id, imagecache.ImageSizeSource))
		assert.NoFileExists(t, env.imageCache.BuildImagePath(id, imagecache.ImageSizeSmall))
	})
}
