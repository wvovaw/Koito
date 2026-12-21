package imagecache

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPClientHasTimeout(t *testing.T) {
	require.Equal(t, downloadHTTPTimeout, New(t.TempDir()).client.Timeout())
}

func TestReadAllLimited(t *testing.T) {
	data, err := readAllLimited(strings.NewReader("abcd"), 4)
	require.NoError(t, err)
	require.Equal(t, []byte("abcd"), data)

	_, err = readAllLimited(strings.NewReader("abcde"), 4)
	require.ErrorContains(t, err, "exceeds")

	t.Run("reader error", func(t *testing.T) {
		_, err := readAllLimited(errorReader{}, 4)
		require.ErrorContains(t, err, "read failed")
	})
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestImageSizeWidthAndString(t *testing.T) {
	tests := []struct {
		name  string
		size  ImageSize
		width int
	}{
		{name: "xs", size: ImageSizeXS, width: 64},
		{name: "small", size: ImageSizeSmall, width: 128},
		{name: "medium", size: ImageSizeMedium, width: 300},
		{name: "large", size: ImageSizeLarge, width: 640},
		{name: "xl", size: ImageSizeXL, width: 1000},
		{name: "source", size: ImageSizeSource, width: 1200},
		{name: "unknown", size: ImageSize("bogus"), width: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.width, tt.size.Width())
			assert.Equal(t, string(tt.size), tt.size.String())
		})
	}
}

func TestParseImageSize(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    ImageSize
		wantErr string
	}{
		{name: "xs", input: "64x64", want: ImageSizeXS},
		{name: "small with extension", input: "128x128.webp", want: ImageSizeSmall},
		{name: "medium", input: "300x300", want: ImageSizeMedium},
		{name: "large", input: "640x640.webp", want: ImageSizeLarge},
		{name: "xl", input: "1000x1000", want: ImageSizeXL},
		{name: "empty", input: "", wantErr: "invalid image size"},
		{name: "source is not a requested size", input: "source", wantErr: "invalid image size"},
		{name: "unknown", input: "bogus", wantErr: "invalid image size"},
		{name: "case sensitive", input: "128X128", wantErr: "invalid image size"},
		{name: "trailing space", input: "128x128 ", wantErr: "invalid image size"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseImageSize(tt.input)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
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
	require.NoError(t, cache.DownloadImage(context.Background(), id, server.URL+"/img"))
	t.Cleanup(func() { _ = cache.DeleteImage(id) })

	_, err := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
	require.NoError(t, err)
	require.Equal(t, 1, gets)
}

func TestDownloadImageErrors(t *testing.T) {
	cache := New(t.TempDir())
	id := uuid.New()
	t.Cleanup(func() { _ = cache.DeleteImage(id) })

	t.Run("invalid url", func(t *testing.T) {
		err := cache.DownloadImage(context.Background(), id, "://bad-url")
		require.ErrorContains(t, err, "DownloadImage:")
		_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
		require.ErrorIs(t, statErr, fs.ErrNotExist)
	})

	t.Run("head non-ok", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer server.Close()
		require.Error(t, cache.DownloadImage(context.Background(), id, server.URL+"/img"))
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
		err := cache.DownloadImage(context.Background(), id, server.URL+"/img")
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
		require.Error(t, cache.DownloadImage(context.Background(), id, server.URL+"/img"))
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
		err := cache.DownloadImage(context.Background(), id, server.URL+"/img")
		require.ErrorContains(t, err, "exceeds")
	})
}

func TestDownloadImagePropagatesContext(t *testing.T) {
	cache := New(t.TempDir())
	id := uuid.New()
	t.Cleanup(func() { _ = cache.DeleteImage(id) })

	started := make(chan struct{})
	handlerDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(handlerDone)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-started
		cancel()
	}()

	err := cache.DownloadImage(ctx, id, server.URL+"/img")
	require.ErrorIs(t, err, context.Canceled)
	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not observe cancellation")
	}
	_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
	require.ErrorIs(t, statErr, fs.ErrNotExist)
}

func TestDownloadImageValidatesGetResponse(t *testing.T) {
	id := uuid.New()

	t.Run("non image content type", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/jpeg")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html></html>"))
		}))
		defer server.Close()
		cache := New(t.TempDir())
		err := cache.DownloadImage(context.Background(), id, server.URL+"/img")
		require.ErrorContains(t, err, "does not point to an image")
		_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
		require.ErrorIs(t, statErr, fs.ErrNotExist)
	})

	t.Run("oversized content length", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "image/jpeg")
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Length", strconv.FormatInt(maxImageBytes+1, 10))
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		cache := New(t.TempDir())
		err := cache.DownloadImage(context.Background(), id, server.URL+"/img")
		require.ErrorContains(t, err, "exceeds")
	})
}

func pngHeaderWithDimensions(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], 13)
	buf.Write(b[:])
	buf.WriteString("IHDR")
	binary.BigEndian.PutUint32(b[:], width)
	buf.Write(b[:])
	binary.BigEndian.PutUint32(b[:], height)
	buf.Write(b[:])
	buf.Write([]byte{8, 2, 0, 0, 0})
	crc := crc32.ChecksumIEEE(buf.Bytes()[8+4:])
	binary.BigEndian.PutUint32(b[:], crc)
	buf.Write(b[:])
	return buf.Bytes()
}

func TestCheckImageDimensions(t *testing.T) {
	tests := []struct {
		name    string
		width   int
		height  int
		wantErr string
	}{
		{name: "small", width: 1, height: 1},
		{name: "max dimension", width: maxImageDimension, height: 1},
		{name: "square at pixel limit", width: 5000, height: 5000},
		{name: "width over dimension", width: maxImageDimension + 1, height: 1, wantErr: "dimensions"},
		{name: "height over dimension", width: 1, height: maxImageDimension + 1, wantErr: "dimensions"},
		{name: "pixels over limit", width: 5001, height: 5001, wantErr: "pixels"},
		{name: "zero width", width: 0, height: 10, wantErr: "invalid image dimensions"},
		{name: "negative height", width: 10, height: -1, wantErr: "invalid image dimensions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkImageDimensions(tt.width, tt.height)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestCompressImageRejectsOversizedDimensions(t *testing.T) {
	tests := []struct {
		name    string
		width   uint32
		height  uint32
		wantErr string
	}{
		{name: "dimension", width: maxImageDimension + 1, height: 1, wantErr: "exceed limit"},
		{name: "pixels", width: 5001, height: 5001, wantErr: "exceed limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := compressImage(ImageSizeSmall, bytes.NewReader(pngHeaderWithDimensions(tt.width, tt.height)))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}

	t.Run("invalid size", func(t *testing.T) {
		_, err := compressImage(ImageSize("bogus"), bytes.NewReader(testJPEG(t)))
		require.ErrorContains(t, err, "invalid image size")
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

func TestGetImageCachePaths(t *testing.T) {
	id := uuid.New()

	t.Run("hit does not need source file", func(t *testing.T) {
		cache := New(t.TempDir())
		desired := cache.BuildImagePath(id, ImageSizeSmall)
		require.NoError(t, os.MkdirAll(filepath.Dir(desired), 0755))
		require.NoError(t, os.WriteFile(desired, []byte("cached"), 0644))

		info, err := cache.GetImage(id, "128x128.webp")
		require.NoError(t, err)
		assert.Equal(t, desired, info.Path)
		assert.Equal(t, "image/webp", info.Mime)
		data, err := os.ReadFile(info.Path)
		require.NoError(t, err)
		assert.Equal(t, "cached", string(data))
	})

	t.Run("cache miss returns fs not exist", func(t *testing.T) {
		cache := New(t.TempDir())
		_, err := cache.GetImage(id, "128x128.webp")
		require.Error(t, err)
		require.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("invalid size", func(t *testing.T) {
		cache := New(t.TempDir())
		_, err := cache.GetImage(id, "bogus.webp")
		require.ErrorContains(t, err, "failed to parse image size")
	})

	t.Run("corrupt source fails to resize", func(t *testing.T) {
		cache := New(t.TempDir())
		source := cache.BuildImagePath(id, ImageSizeSource)
		require.NoError(t, os.MkdirAll(filepath.Dir(source), 0755))
		require.NoError(t, os.WriteFile(source, []byte("not an image"), 0644))

		_, err := cache.GetImage(id, "128x128.webp")
		require.ErrorContains(t, err, "failed to cache source file in desired size")
		_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSmall))
		require.ErrorIs(t, statErr, fs.ErrNotExist)
	})

	t.Run("source read error", func(t *testing.T) {
		cache := New(t.TempDir())
		source := cache.BuildImagePath(id, ImageSizeSource)
		require.NoError(t, os.MkdirAll(source, 0755))

		_, err := cache.GetImage(id, "128x128.webp")
		require.ErrorContains(t, err, "failed to read source file")
	})
}

func TestSaveImageErrors(t *testing.T) {
	id := uuid.New()

	t.Run("rejects non image data", func(t *testing.T) {
		cache := New(t.TempDir())
		err := cache.SaveImage(id, strings.NewReader("not an image"))
		require.ErrorContains(t, err, "compressImage")
		_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
		require.ErrorIs(t, statErr, fs.ErrNotExist)
	})

	t.Run("cache directory cannot be created", func(t *testing.T) {
		dir := t.TempDir()
		configFile := filepath.Join(dir, "config")
		require.NoError(t, os.WriteFile(configFile, []byte("file"), 0644))
		cache := New(configFile)
		err := cache.SaveImage(id, bytes.NewReader(testJPEG(t)))
		require.ErrorContains(t, err, "failed to create full image cache directory")
	})

	t.Run("image file cannot be created", func(t *testing.T) {
		cache := New(t.TempDir())
		source := cache.BuildImagePath(id, ImageSizeSource)
		require.NoError(t, os.MkdirAll(source, 0755))
		err := cache.SaveImage(id, bytes.NewReader(testJPEG(t)))
		require.ErrorContains(t, err, "failed to create image file")
	})
}

func TestDeleteImageErrorsAndIdempotency(t *testing.T) {
	t.Run("missing image is a no-op", func(t *testing.T) {
		cache := New(t.TempDir())
		require.NoError(t, cache.DeleteImage(uuid.New()))
	})

	t.Run("cache dir is a file", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, ImageCacheDir), []byte("not a dir"), 0644))
		cache := New(dir)
		err := cache.DeleteImage(uuid.New())
		require.ErrorContains(t, err, "DeleteImage:")
	})
}

func TestForEachCachedImageIDEdgeCases(t *testing.T) {
	t.Run("missing cache directory is empty", func(t *testing.T) {
		cache := New(t.TempDir())
		called := false
		require.NoError(t, cache.ForEachCachedImageID(func(uuid.UUID) { called = true }))
		assert.False(t, called)
	})

	t.Run("cache directory path is a file", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, ImageCacheDir), []byte("not a dir"), 0644))
		cache := New(dir)
		err := cache.ForEachCachedImageID(func(uuid.UUID) {})
		require.ErrorContains(t, err, "reading cache dir")
	})

	t.Run("ignores non uuid and non directory entries", func(t *testing.T) {
		cache := New(t.TempDir())
		first := uuid.New()
		second := uuid.New()
		require.NoError(t, cache.SaveImage(first, bytes.NewReader(testJPEG(t))))
		require.NoError(t, cache.SaveImage(second, bytes.NewReader(testJPEG(t))))

		cacheDir := cache.Dir()
		require.NoError(t, os.WriteFile(filepath.Join(cacheDir, "stray-file"), []byte("x"), 0644))
		prefix := first.String()[:2]
		require.NoError(t, os.MkdirAll(filepath.Join(cacheDir, prefix, "not-a-uuid"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(cacheDir, prefix, "stray-prefix-file"), []byte("x"), 0644))

		var seen []uuid.UUID
		require.NoError(t, cache.ForEachCachedImageID(func(imageID uuid.UUID) {
			seen = append(seen, imageID)
		}))
		assert.ElementsMatch(t, []uuid.UUID{first, second}, seen)
	})
}

func FuzzParseImageSize(f *testing.F) {
	for _, seed := range []string{
		"64x64",
		"128x128.webp",
		"300x300.png",
		"640x640",
		"1000x1000.webp",
		"source",
		"",
		".",
		"...",
		"128X128",
		" 128x128",
		"128x128 ",
		"128x128.webp.extra",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		size, err := ParseImageSize(input)
		if err != nil {
			require.ErrorContains(t, err, "invalid image size")
			require.Empty(t, size)
			return
		}
		require.Contains(t, []ImageSize{ImageSizeXS, ImageSizeSmall, ImageSizeMedium, ImageSizeLarge, ImageSizeXL}, size)
		require.Equal(t, strings.Split(input, ".")[0], size.String())
	})
}
