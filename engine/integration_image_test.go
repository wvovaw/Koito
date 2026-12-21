package engine_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/db"
)

func newImageUploadRequest(t *testing.T, target, sessionID string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", "yuu.jpg")
	require.NoError(t, err)
	_, err = part.Write(content)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPatch, target, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "koito_session", Value: sessionID})
	return req
}

func TestIntegrationArtistReplaceImage(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	imageBytes, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
	require.NoError(t, err)

	req := newImageUploadRequest(t, "/apis/web/v1/artist/1/image", env.sessionID, imageBytes)
	rec := env.serve(req)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	response := decodeResponse[handlers.ReplaceImageResponse](t, rec)
	require.True(t, response.Success)
	require.NotEmpty(t, response.Image)

	artist, err := env.store.GetArtist(context.Background(), db.GetArtistOpts{ID: 1})
	require.NoError(t, err)
	require.NotEmpty(t, artist.Image.Small)
	assert.Contains(t, artist.Image.Small, response.Image)
}

func TestIntegrationAlbumReplaceImage(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	imageBytes, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
	require.NoError(t, err)

	req := newImageUploadRequest(t, "/apis/web/v1/album/1/image", env.sessionID, imageBytes)
	rec := env.serve(req)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	response := decodeResponse[handlers.ReplaceImageResponse](t, rec)
	require.True(t, response.Success)
	require.NotEmpty(t, response.Image)

	album, err := env.store.GetAlbum(context.Background(), db.GetAlbumOpts{ID: 1})
	require.NoError(t, err)
	require.NotEmpty(t, album.Image.Small)
	assert.Contains(t, album.Image.Small, response.Image)
}
