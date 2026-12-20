package imagecache

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHTTPClientHasTimeout(t *testing.T) {
	require.Equal(t, downloadHTTPTimeout, httpClient.Timeout)
}

func TestReadAllLimited(t *testing.T) {
	data, err := readAllLimited(strings.NewReader("abcd"), 4)
	require.NoError(t, err)
	require.Equal(t, []byte("abcd"), data)

	_, err = readAllLimited(strings.NewReader("abcde"), 4)
	require.ErrorContains(t, err, "exceeds")
}

func testJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for y := range 160 {
		for x := range 160 {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 100, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}))
	return buf.Bytes()
}

func TestDownloadImageSuccess(t *testing.T) {
	imgBytes := testJPEG(t)
	var gets int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		gets++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(imgBytes)
	}))
	defer server.Close()

	cache := New(t.TempDir())
	id := uuid.New()
	require.NoError(t, cache.DownloadImage(id, server.URL+"/img"))
	t.Cleanup(func() { _ = cache.DeleteImage(id) })

	_, err := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
	require.NoError(t, err)
	require.Equal(t, 1, gets)
}

func TestDownloadImageErrors(t *testing.T) {
	cache := New(t.TempDir())
	id := uuid.New()
	t.Cleanup(func() { _ = cache.DeleteImage(id) })

	t.Run("head non-ok", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()
		require.Error(t, cache.DownloadImage(id, server.URL+"/img"))
	})

	t.Run("get non-ok", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		err := cache.DownloadImage(id, server.URL+"/img")
		require.ErrorContains(t, err, "failed to download image")
	})

	t.Run("get connection closed", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/jpeg")
				w.WriteHeader(http.StatusOK)
				return
			}
			hj, ok := w.(http.Hijacker)
			if !ok {
				return
			}
			conn, _, err := hj.Hijack()
			if err == nil {
				_ = conn.Close()
			}
		}))
		defer server.Close()
		require.Error(t, cache.DownloadImage(id, server.URL+"/img"))
	})

	t.Run("response exceeds limit", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusOK)
			chunk := bytes.Repeat([]byte{'a'}, 1<<20)
			remaining := maxImageBytes + 1
			for remaining > 0 {
				n := int64(len(chunk))
				if n > remaining {
					n = remaining
				}
				written, err := w.Write(chunk[:n])
				if err != nil {
					return
				}
				remaining -= int64(written)
			}
		}))
		defer server.Close()
		err := cache.DownloadImage(id, server.URL+"/img")
		require.ErrorContains(t, err, "exceeds")
	})
}

func TestCacheUsesInjectedDir(t *testing.T) {
	dir := t.TempDir()
	cache := New(dir)
	id := uuid.New()
	require.NoError(t, cache.SaveImage(id, bytes.NewReader(testJPEG(t))))

	sourcePath := cache.BuildImagePath(id, ImageSizeSource)
	require.Equal(t, filepath.Join(dir, ImageCacheDir, id.String()[:2], id.String(), "source.webp"), sourcePath)
	_, err := os.Stat(sourcePath)
	require.NoError(t, err)

	info, err := cache.GetImage(id, "128x128.webp")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, ImageCacheDir, id.String()[:2], id.String(), "128x128.webp"), info.Path)
	_, err = os.Stat(info.Path)
	require.NoError(t, err)

	var seen []uuid.UUID
	require.NoError(t, cache.ForEachCachedImageID(func(imageID uuid.UUID) {
		seen = append(seen, imageID)
	}))
	require.Equal(t, []uuid.UUID{id}, seen)

	other := New(t.TempDir())
	_, err = os.Stat(other.BuildImagePath(id, ImageSizeSource))
	require.ErrorIs(t, err, os.ErrNotExist)

	require.NoError(t, cache.DeleteImage(id))
	_, err = os.Stat(sourcePath)
	require.ErrorIs(t, err, os.ErrNotExist)
}
