package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type handlerImageRepo struct {
	ports.ImageRepository

	artist        *models.Artist
	artistErr     error
	album         *models.Album
	albumErr      error
	updateArtist  []db.UpdateArtistOpts
	updateAlbum   []db.UpdateAlbumOpts
	updateErr     error
	imageSource   string
	imageSourceEr error
}

func (r *handlerImageRepo) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return r.artist, r.artistErr
}

func (r *handlerImageRepo) GetAlbum(context.Context, db.GetAlbumOpts) (*models.Album, error) {
	return r.album, r.albumErr
}

func (r *handlerImageRepo) UpdateArtist(_ context.Context, opts db.UpdateArtistOpts) error {
	r.updateArtist = append(r.updateArtist, opts)
	return r.updateErr
}

func (r *handlerImageRepo) UpdateAlbum(_ context.Context, opts db.UpdateAlbumOpts) error {
	r.updateAlbum = append(r.updateAlbum, opts)
	return r.updateErr
}

func (r *handlerImageRepo) GetImageSource(context.Context, uuid.UUID) (string, error) {
	if r.imageSourceEr != nil {
		return "", r.imageSourceEr
	}
	return r.imageSource, nil
}

type handlerImageProvider struct {
	ports.ImageProvider

	validateErr   error
	validateCalls int
}

func (p *handlerImageProvider) ValidateImageURL(context.Context, string) error {
	p.validateCalls++
	return p.validateErr
}

type handlerImageCache struct {
	ports.ImageCache

	downloadCalls int
	downloadErr   error
	saveCalls     int
	saveErr       error
	saved         []byte
	getImageFn    func(uuid.UUID, string) (*ports.ImageInfo, error)
	deleteCalls   []uuid.UUID
	deleteErr     error
	parsedSize    ports.ImageSize
	parseErr      error
}

func (c *handlerImageCache) DownloadImage(context.Context, uuid.UUID, string) error {
	c.downloadCalls++
	return c.downloadErr
}

func (c *handlerImageCache) SaveImage(_ uuid.UUID, image io.Reader) error {
	data, _ := io.ReadAll(image)
	c.saveCalls++
	c.saved = data
	return c.saveErr
}

func (c *handlerImageCache) GetImage(imgid uuid.UUID, filename string) (*ports.ImageInfo, error) {
	if c.getImageFn != nil {
		return c.getImageFn(imgid, filename)
	}
	return nil, fs.ErrNotExist
}

func (c *handlerImageCache) DeleteImage(id uuid.UUID) error {
	c.deleteCalls = append(c.deleteCalls, id)
	return c.deleteErr
}

func (c *handlerImageCache) ParseImageSize(string) (ports.ImageSize, error) {
	if c.parseErr != nil {
		return "", c.parseErr
	}
	if c.parsedSize == "" {
		return ports.ImageSizeSmall, nil
	}
	return c.parsedSize, nil
}

func newHandlerImageService(repo *handlerImageRepo, provider *handlerImageProvider, cache *handlerImageCache) *application.ImageService {
	return application.NewImageService(application.ImageDeps{
		Repository:    repo,
		ImageProvider: provider,
		ImageCache:    cache,
	})
}

func multipartRequest(t *testing.T, target, fieldName, fileName string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mpw := multipart.NewWriter(&buf)
	if fieldName == "image_url" {
		require.NoError(t, mpw.WriteField(fieldName, string(content)))
	} else {
		w, err := mpw.CreateFormFile(fieldName, fileName)
		require.NoError(t, err)
		_, err = w.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, mpw.Close())
	req := httptest.NewRequest(http.MethodPatch, target, &buf)
	req.Header.Set("Content-Type", mpw.FormDataContentType())
	return req
}

func multipartFormRequest(t *testing.T, target string, content []byte) *http.Request {
	t.Helper()
	return multipartRequest(t, target, "image_url", "", content)
}

func doImageRequest(r http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func responseError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var resp struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	return resp.Error
}

func TestReplaceArtistImageHandlerUploadSuccess(t *testing.T) {
	oldID := uuid.New()
	repo := &handlerImageRepo{
		artist: &models.Artist{ID: 1, Image: models.ImageList{Small: "/image/" + oldID.String() + "/128x128.webp"}},
	}
	provider := &handlerImageProvider{}
	cache := &handlerImageCache{}
	svc := newHandlerImageService(repo, provider, cache)
	r := chi.NewRouter()
	r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))

	payload := []byte("\x89PNG\r\n\x1a\nimage-bytes")
	rec := doImageRequest(r, multipartRequest(t, "/artist/1/image", "image", "cover.png", payload))
	require.Equal(t, http.StatusOK, rec.Code)

	var resp handlers.ReplaceImageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.Success)
	require.NotEmpty(t, resp.Image)
	require.Equal(t, 1, cache.saveCalls)
	assert.Equal(t, payload, cache.saved)
	require.Len(t, repo.updateArtist, 1)
	assert.Equal(t, application.ImageSourceUserUpload, repo.updateArtist[0].ImageSrc)
	assert.Equal(t, resp.Image, repo.updateArtist[0].Image.String())
	assert.Equal(t, []uuid.UUID{oldID}, cache.deleteCalls)
}

func TestReplaceAlbumImageHandlerURLSuccess(t *testing.T) {
	repo := &handlerImageRepo{album: &models.Album{ID: 2}}
	provider := &handlerImageProvider{}
	cache := &handlerImageCache{}
	svc := newHandlerImageService(repo, provider, cache)
	r := chi.NewRouter()
	r.Patch("/album/{id}/image", handlers.ReplaceAlbumImageHandler(svc))

	const url = "https://images.example/cover.jpg"
	rec := doImageRequest(r, multipartFormRequest(t, "/album/2/image", []byte(url)))
	require.Equal(t, http.StatusOK, rec.Code)

	var resp handlers.ReplaceImageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.True(t, resp.Success)
	require.NotEmpty(t, resp.Image)
	require.Equal(t, 1, provider.validateCalls)
	require.Equal(t, 1, cache.downloadCalls)
	require.Len(t, repo.updateAlbum, 1)
	assert.Equal(t, url, repo.updateAlbum[0].ImageSrc)
}

func TestReplaceImageHandlersErrors(t *testing.T) {
	t.Run("invalid artist id", func(t *testing.T) {
		svc := newHandlerImageService(&handlerImageRepo{}, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/abc/image", []byte("https://x")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "invalid artist id", responseError(t, rec))
	})

	t.Run("invalid album id", func(t *testing.T) {
		svc := newHandlerImageService(&handlerImageRepo{}, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/album/{id}/image", handlers.ReplaceAlbumImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/album/abc/image", []byte("https://x")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "invalid album id", responseError(t, rec))
	})

	t.Run("artist not found", func(t *testing.T) {
		repo := &handlerImageRepo{artistErr: db.ErrNotFound}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/1/image", []byte("https://x")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "artist with specified id could not be found", responseError(t, rec))
	})

	t.Run("album not found", func(t *testing.T) {
		repo := &handlerImageRepo{albumErr: db.ErrNotFound}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/album/{id}/image", handlers.ReplaceAlbumImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/album/1/image", []byte("https://x")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "album with specified id could not be found", responseError(t, rec))
	})

	t.Run("invalid url", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}}
		provider := &handlerImageProvider{validateErr: errors.New("bad url")}
		svc := newHandlerImageService(repo, provider, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/1/image", []byte("https://bad")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "url is invalid or not an image file", responseError(t, rec))
	})

	t.Run("cache download error", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}}
		cache := &handlerImageCache{downloadErr: errors.New("download failed")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/1/image", []byte("https://good")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "failed to cache image", responseError(t, rec))
	})

	t.Run("missing file", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		req := httptest.NewRequest(http.MethodPatch, "/artist/1/image", strings.NewReader(""))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
		rec := doImageRequest(r, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "invalid file", responseError(t, rec))
	})

	t.Run("non image upload", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}}
		cache := &handlerImageCache{}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartRequest(t, "/artist/1/image", "image", "notes.txt", []byte("plain text")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "only image uploads are allowed", responseError(t, rec))
		assert.Equal(t, 0, cache.saveCalls)
	})

	t.Run("save upload error", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}}
		cache := &handlerImageCache{saveErr: errors.New("save failed")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartRequest(t, "/artist/1/image", "image", "cover.png", []byte("\x89PNG\r\n\x1a\n")))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "could not save file", responseError(t, rec))
	})

	t.Run("artist update error", func(t *testing.T) {
		repo := &handlerImageRepo{artist: &models.Artist{ID: 1}, updateErr: errors.New("db down")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/1/image", []byte("https://good")))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "artist image could not be updated", responseError(t, rec))
	})

	t.Run("album update error", func(t *testing.T) {
		repo := &handlerImageRepo{album: &models.Album{ID: 1}, updateErr: errors.New("db down")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, &handlerImageCache{})
		r := chi.NewRouter()
		r.Patch("/album/{id}/image", handlers.ReplaceAlbumImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/album/1/image", []byte("https://good")))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "album image could not be updated", responseError(t, rec))
	})

	t.Run("delete old image error", func(t *testing.T) {
		oldID := uuid.New()
		repo := &handlerImageRepo{
			artist: &models.Artist{ID: 1, Image: models.ImageList{Small: "/image/" + oldID.String() + "/128x128.webp"}},
		}
		cache := &handlerImageCache{deleteErr: errors.New("delete failed")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		r := chi.NewRouter()
		r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(svc))
		rec := doImageRequest(r, multipartFormRequest(t, "/artist/1/image", []byte("https://good")))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.Equal(t, "could not delete old image file", responseError(t, rec))
	})
}

func newImageRouter(svc *application.ImageService) *chi.Mux {
	r := chi.NewRouter()
	r.Get("/image/{image_id}/{filename}", handlers.ImageHandler(svc))
	return r
}

func TestImageHandlerServesCachedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "image.webp")
	require.NoError(t, os.WriteFile(path, []byte("webp-bytes"), 0644))
	id := uuid.New()

	cache := &handlerImageCache{
		getImageFn: func(gotID uuid.UUID, filename string) (*ports.ImageInfo, error) {
			require.Equal(t, id, gotID)
			require.Equal(t, "128x128.webp", filename)
			return &ports.ImageInfo{Path: path, Mime: "image/webp"}, nil
		},
	}
	svc := newHandlerImageService(&handlerImageRepo{}, &handlerImageProvider{}, cache)
	rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "image/webp", rec.Header().Get("Content-Type"))
	assert.Equal(t, "public, max-age=2592000", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "webp-bytes", rec.Body.String())
}

func TestImageHandlerErrors(t *testing.T) {
	id := uuid.New()

	t.Run("invalid uuid", func(t *testing.T) {
		svc := newHandlerImageService(&handlerImageRepo{}, &handlerImageProvider{}, &handlerImageCache{})
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/not-a-uuid/128x128.webp", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "invalid image id", responseError(t, rec))
	})

	t.Run("cache error", func(t *testing.T) {
		cache := &handlerImageCache{
			getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
				return nil, errors.New("cache broken")
			},
		}
		svc := newHandlerImageService(&handlerImageRepo{}, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "internal server error", responseError(t, rec))
	})

	t.Run("source not found", func(t *testing.T) {
		cache := &handlerImageCache{}
		repo := &handlerImageRepo{imageSourceEr: db.ErrNotFound}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
		require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
		assert.Equal(t, "image not found", responseError(t, rec))
	})

	t.Run("source store error", func(t *testing.T) {
		cache := &handlerImageCache{}
		repo := &handlerImageRepo{imageSourceEr: errors.New("db down")}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
		require.Equal(t, http.StatusInternalServerError, rec.Code)
	})

	t.Run("download failure serves default svg", func(t *testing.T) {
		cache := &handlerImageCache{
			downloadErr: errors.New("download failed"),
			parsedSize:  ports.ImageSizeSmall,
		}
		repo := &handlerImageRepo{imageSource: "https://images.example/source.jpg"}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "image/svg+xml", rec.Header().Get("Content-Type"))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Contains(t, rec.Body.String(), `<svg`)
		assert.Contains(t, rec.Body.String(), `width="128"`)
	})

	t.Run("download failure with invalid size is not found", func(t *testing.T) {
		cache := &handlerImageCache{
			downloadErr: errors.New("download failed"),
			parseErr:    errors.New("bad size"),
		}
		repo := &handlerImageRepo{imageSource: "https://images.example/source.jpg"}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/bogus.webp", nil))
		require.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("redownload then serve", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "image.webp")
		require.NoError(t, os.WriteFile(path, []byte("fresh"), 0644))
		cache := &handlerImageCache{}
		cache.getImageFn = func(uuid.UUID, string) (*ports.ImageInfo, error) {
			if cache.downloadCalls == 0 {
				return nil, fs.ErrNotExist
			}
			return &ports.ImageInfo{Path: path, Mime: "image/webp"}, nil
		}
		repo := &handlerImageRepo{imageSource: "https://images.example/source.jpg"}
		svc := newHandlerImageService(repo, &handlerImageProvider{}, cache)
		rec := doImageRequest(newImageRouter(svc), httptest.NewRequest(http.MethodGet, "/image/"+id.String()+"/128x128.webp", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "image/webp", rec.Header().Get("Content-Type"))
		assert.Equal(t, "public, max-age=2592000", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "fresh", rec.Body.String())
		assert.Equal(t, 1, cache.downloadCalls)
	})
}
