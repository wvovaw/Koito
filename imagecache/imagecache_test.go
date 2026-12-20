package imagecache

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/cfg"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "koito-imagecache-test-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create temp config dir: %v\n", err)
		os.Exit(1)
	}
	err = cfg.Load(func(key string) string {
		if key == cfg.CONFIG_DIR_ENV {
			return dir
		}
		return ""
	}, "test")
	if err != nil {
		fmt.Fprintf(os.Stderr, "cfg.Load: %v\n", err)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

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
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 100, A: 255})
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

	id := uuid.New()
	require.NoError(t, DownloadImage(id, server.URL+"/img"))
	t.Cleanup(func() { _ = DeleteImage(id) })

	_, err := os.Stat(BuildImagePath(id, ImageSizeSource))
	require.NoError(t, err)
	require.Equal(t, 1, gets)
}

func TestDownloadImageErrors(t *testing.T) {
	id := uuid.New()
	t.Cleanup(func() { _ = DeleteImage(id) })

	t.Run("head non-ok", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()
		require.Error(t, DownloadImage(id, server.URL+"/img"))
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
		err := DownloadImage(id, server.URL+"/img")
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
		require.Error(t, DownloadImage(id, server.URL+"/img"))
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
		err := DownloadImage(id, server.URL+"/img")
		require.ErrorContains(t, err, "exceeds")
	})
}
