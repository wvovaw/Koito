package imagecache

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/imageproc"
)

func legacyWebPSource(t *testing.T) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(webpFixture)
	require.NoError(t, err)
	return data
}

func TestLegacyVipsCacheServesExistingSizeWithoutReencode(t *testing.T) {
	legacy, err := os.ReadFile(filepath.Join("testdata", "yuu-vips-128.webp"))
	require.NoError(t, err)

	cache := New(t.TempDir())
	id := uuid.New()
	desired := cache.BuildImagePath(id, ImageSizeSmall)
	require.NoError(t, os.MkdirAll(filepath.Dir(desired), 0755))
	require.NoError(t, os.WriteFile(desired, legacy, 0644))
	oldTime := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(desired, oldTime, oldTime))

	info, err := cache.GetImage(id, "128x128.webp")
	require.NoError(t, err)
	assert.Equal(t, desired, info.Path)
	assert.Equal(t, "image/webp", info.Mime)

	data, err := os.ReadFile(info.Path)
	require.NoError(t, err)
	assert.Equal(t, legacy, data, "legacy cached size must be served byte-for-byte")
	stat, err := os.Stat(info.Path)
	require.NoError(t, err)
	assert.True(t, stat.ModTime().Equal(oldTime), "existing cache hit must not be rewritten")
	_, sourceErr := os.Stat(cache.BuildImagePath(id, ImageSizeSource))
	assert.ErrorIs(t, sourceErr, fs.ErrNotExist)
}

func TestLegacyVipsSourceLazilyGeneratesAllSizes(t *testing.T) {
	sourceData := legacyWebPSource(t)
	tests := []struct {
		size ImageSize
		want [2]int
	}{
		{size: ImageSizeXS, want: [2]int{64, 64}},
		{size: ImageSizeSmall, want: [2]int{128, 128}},
		{size: ImageSizeMedium, want: [2]int{200, 100}},
		{size: ImageSizeLarge, want: [2]int{200, 100}},
		{size: ImageSizeXL, want: [2]int{200, 100}},
	}

	for _, tt := range tests {
		t.Run(string(tt.size), func(t *testing.T) {
			cache := New(t.TempDir())
			id := uuid.New()
			sourcePath := cache.BuildImagePath(id, ImageSizeSource)
			require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0755))
			require.NoError(t, os.WriteFile(sourcePath, sourceData, 0644))
			sourceTime := time.Now().Add(-time.Hour).Truncate(time.Second)
			require.NoError(t, os.Chtimes(sourcePath, sourceTime, sourceTime))

			info, err := cache.GetImage(id, string(tt.size)+".webp")
			require.NoError(t, err)
			assert.Equal(t, cache.BuildImagePath(id, tt.size), info.Path)
			assert.Equal(t, "image/webp", info.Mime)

			gotSource, err := os.ReadFile(sourcePath)
			require.NoError(t, err)
			assert.Equal(t, sourceData, gotSource, "legacy source.webp must stay untouched")
			sourceStat, err := os.Stat(sourcePath)
			require.NoError(t, err)
			assert.True(t, sourceStat.ModTime().Equal(sourceTime))

			data, err := os.ReadFile(info.Path)
			require.NoError(t, err)
			chunks := webpChunkTypes(t, data)
			assert.Contains(t, chunks, "VP8 ", "expected lossy WebP output")
			width, height := webpDimensions(t, data)
			assert.Equal(t, tt.want, [2]int{width, height})
			img := decodeWebP(t, data)
			assert.Equal(t, tt.want[0], img.Bounds().Dx())
			assert.Equal(t, tt.want[1], img.Bounds().Dy())

			cachedTime := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
			require.NoError(t, os.Chtimes(info.Path, cachedTime, cachedTime))
			again, err := cache.GetImage(id, string(tt.size)+".webp")
			require.NoError(t, err)
			assert.Equal(t, info.Path, again.Path)
			stat, err := os.Stat(info.Path)
			require.NoError(t, err)
			assert.True(t, stat.ModTime().Equal(cachedTime), "second request must hit the generated cache file")
		})
	}
}

func TestLegacyVipsCacheCorruptOrPartialSource(t *testing.T) {
	valid := legacyWebPSource(t)
	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "truncated legacy webp", data: valid[:len(valid)/2]},
		{name: "corrupt text", data: []byte("not an image")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cache := New(t.TempDir())
			id := uuid.New()
			sourcePath := cache.BuildImagePath(id, ImageSizeSource)
			require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0755))
			require.NoError(t, os.WriteFile(sourcePath, tt.data, 0644))

			_, err := cache.GetImage(id, string(ImageSizeSmall)+".webp")
			require.ErrorContains(t, err, "failed to cache source file in desired size")
			_, statErr := os.Stat(cache.BuildImagePath(id, ImageSizeSmall))
			assert.ErrorIs(t, statErr, fs.ErrNotExist)

			entries, err := os.ReadDir(filepath.Dir(sourcePath))
			require.NoError(t, err)
			require.Len(t, entries, 1, "failed resize must not leave cached or temp files")
			assert.Equal(t, "source.webp", entries[0].Name())
		})
	}

	t.Run("recovers after source is replaced", func(t *testing.T) {
		cache := New(t.TempDir())
		id := uuid.New()
		sourcePath := cache.BuildImagePath(id, ImageSizeSource)
		require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0755))
		require.NoError(t, os.WriteFile(sourcePath, valid[:len(valid)/2], 0644))
		_, err := cache.GetImage(id, string(ImageSizeSmall)+".webp")
		require.Error(t, err)

		require.NoError(t, os.WriteFile(sourcePath, valid, 0644))
		info, err := cache.GetImage(id, string(ImageSizeSmall)+".webp")
		require.NoError(t, err)
		data, err := os.ReadFile(info.Path)
		require.NoError(t, err)
		width, height := webpDimensions(t, data)
		assert.Equal(t, [2]int{128, 128}, [2]int{width, height})
	})
}

type failingAfterReader struct {
	sent bool
}

func (r *failingAfterReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, errors.New("read failed")
	}
	r.sent = true
	return copy(p, "partial-image-data"), nil
}

func TestSaveImageCleansUpPartialFile(t *testing.T) {
	cache := New(t.TempDir())
	id := uuid.New()

	err := cache.saveImage(id, ImageSizeSmall, &failingAfterReader{})
	require.ErrorContains(t, err, "failed to save image")

	desired := cache.BuildImagePath(id, ImageSizeSmall)
	_, statErr := os.Stat(desired)
	require.ErrorIs(t, statErr, fs.ErrNotExist)
	entries, err := os.ReadDir(filepath.Dir(desired))
	require.NoError(t, err)
	assert.Empty(t, entries, "failed save must not leave partial or temp files")

	require.NoError(t, cache.saveImage(id, ImageSizeSmall, bytes.NewReader([]byte("complete"))))
	data, err := os.ReadFile(desired)
	require.NoError(t, err)
	assert.Equal(t, "complete", string(data))
	entries, err = os.ReadDir(filepath.Dir(desired))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "128x128.webp", entries[0].Name())
}

type gatedProcessor struct {
	inner   imageproc.ImageProcessor
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func (p *gatedProcessor) Process(ctx context.Context, input io.Reader, size imageproc.Size) ([]byte, error) {
	p.calls.Add(1)
	if p.started != nil {
		select {
		case p.started <- struct{}{}:
		default:
		}
	}
	if p.release != nil {
		<-p.release
	}
	return p.inner.Process(ctx, input, size)
}

func TestGetImageCoalescesConcurrentLazyResizes(t *testing.T) {
	sourceData := legacyWebPSource(t)
	cache := New(t.TempDir())
	id := uuid.New()
	sourcePath := cache.BuildImagePath(id, ImageSizeSource)
	require.NoError(t, os.MkdirAll(filepath.Dir(sourcePath), 0755))
	require.NoError(t, os.WriteFile(sourcePath, sourceData, 0644))

	processor := &gatedProcessor{
		inner:   imageproc.PureGo{},
		started: make(chan struct{}, 1),
		release: make(chan struct{}),
	}
	cache.processor = processor

	const workers = 8
	type result struct {
		info *ImageInfo
		err  error
	}
	start := make(chan struct{})
	results := make(chan result, workers)
	for range workers {
		go func() {
			<-start
			info, err := cache.GetImage(id, string(ImageSizeSmall)+".webp")
			results <- result{info: info, err: err}
		}()
	}
	close(start)

	select {
	case <-processor.started:
	case <-time.After(2 * time.Second):
		t.Fatal("lazy resize did not start")
	}
	time.Sleep(50 * time.Millisecond)
	close(processor.release)

	for range workers {
		got := <-results
		require.NoError(t, got.err)
		require.NotNil(t, got.info)
		assert.Equal(t, cache.BuildImagePath(id, ImageSizeSmall), got.info.Path)
		assert.Equal(t, "image/webp", got.info.Mime)
	}
	assert.EqualValues(t, 1, processor.calls.Load(), "concurrent lazy resizes for the same image and size must share one processor call")

	data, err := os.ReadFile(cache.BuildImagePath(id, ImageSizeSmall))
	require.NoError(t, err)
	width, height := webpDimensions(t, data)
	assert.Equal(t, [2]int{128, 128}, [2]int{width, height})
}
