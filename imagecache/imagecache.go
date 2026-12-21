// Package imagecache handles the downloading and cacheing of images.
package imagecache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/imageproc"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/models"
)

type ImageSize string

const (
	ImageSizeXS     ImageSize = models.ImageSizeXS
	ImageSizeSmall  ImageSize = models.ImageSizeSmall
	ImageSizeMedium ImageSize = models.ImageSizeMedium
	ImageSizeLarge  ImageSize = models.ImageSizeLarge
	ImageSizeXL     ImageSize = models.ImageSizeXL
	ImageSizeSource ImageSize = "source"

	ImageCacheDir = "image_cache"

	maxImageBytes       int64 = images.MaxImageBytes
	downloadHTTPTimeout       = 30 * time.Second
)

type Cache struct {
	configDir   string
	client      *httpclient.Client
	processor   imageproc.ImageProcessor
	resizeGroup singleflight.Group
}

func New(configDir string) *Cache {
	return NewWithUserAgent(configDir, "")
}

func NewWithUserAgent(configDir, userAgent string) *Cache {
	return &Cache{
		configDir: configDir,
		client: httpclient.New(httpclient.Options{
			Timeout:       downloadHTTPTimeout,
			UserAgent:     userAgent,
			MaxBodyBytes:  maxImageBytes,
			CheckRedirect: images.SafeRedirect,
		}),
		processor: imageproc.PureGo{},
	}
}

func (c *Cache) Dir() string {
	return filepath.Join(c.configDir, ImageCacheDir)
}

func (s ImageSize) Width() int {
	switch s {
	case ImageSizeXS:
		return 64
	case ImageSizeSmall:
		return 128
	case ImageSizeMedium:
		return 300
	case ImageSizeLarge:
		return 640
	case ImageSizeXL:
		return 1000
	case ImageSizeSource:
		return 1200
	default:
		return 0
	}
}

func (s ImageSize) String() string {
	return string(s)
}

// DownloadImage downloads an image from the given URL, then saves it to the cache at source quality.
func (c *Cache) DownloadImage(ctx context.Context, imgid uuid.UUID, url string) error {
	err := images.ValidateImageURL(ctx, url)
	if err != nil {
		return fmt.Errorf("DownloadImage: %w", err)
	}
	resp, err := c.client.Get(ctx, url)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return fmt.Errorf("DownloadImage: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("DownloadImage: nil response")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("DownloadImage: failed to download image, status: %s", resp.Status)
	}
	if resp.ContentLength > maxImageBytes {
		return fmt.Errorf("DownloadImage: image exceeds %d bytes", maxImageBytes)
	}
	if contentType := resp.Header.Get("Content-Type"); !images.IsImageContentType(contentType) {
		return fmt.Errorf("DownloadImage: URL does not point to an image, content type: %s", contentType)
	}

	err = c.compressAndSaveImage(ctx, imgid, ImageSizeSource, resp.Body)
	if err != nil {
		return fmt.Errorf("DownloadImage: %w", err)
	}
	return nil
}

// SaveImage saves the image at source quality to the cache.
func (c *Cache) SaveImage(imgid uuid.UUID, image io.Reader) error {
	return c.compressAndSaveImage(context.Background(), imgid, ImageSizeSource, image)
}

type ImageInfo struct {
	Path string
	Mime string
}

// GetImage takes the UUID image id and image filename e.g. "128x128.webp" and returns the path and mime type of the
// image in the cache. If the image does not exist in the cache in either the desired or source sizes,
// returns a fs.ErrNotExist error.
func (c *Cache) GetImage(imgid uuid.UUID, image string) (*ImageInfo, error) {
	imageSize, err := ParseImageSize(strings.Split(image, ".")[0])
	if err != nil {
		return nil, errors.New("GetImage: failed to parse image size")
	}

	desiredImgPath := c.BuildImagePath(imgid, imageSize)
	if _, err := os.Stat(desiredImgPath); errors.Is(err, fs.ErrNotExist) {
		sourcePath := c.BuildImagePath(imgid, ImageSizeSource)

		if _, err = os.Stat(sourcePath); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("GetImage: image does not exist in cache: %w", err)
		}

		imageBuf, err := os.ReadFile(sourcePath)
		if err != nil {
			return nil, fmt.Errorf("GetImage: failed to read source file: %w", err)
		}

		resizeKey := imgid.String() + "/" + imageSize.String()
		_, err, _ = c.resizeGroup.Do(resizeKey, func() (any, error) {
			return nil, c.compressAndSaveImage(context.Background(), imgid, imageSize, bytes.NewReader(imageBuf))
		})
		if err != nil {
			return nil, fmt.Errorf("GetImage: failed to cache source file in desired size: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("GetImage: failed to access desired image in cache: %w", err)
	}

	return &ImageInfo{
		Path: desiredImgPath,
		Mime: "image/webp",
	}, nil
}

// Returns the ImageSize from a filename such as "1000x1000.webp", or an error if the size cannot be parsed.
func ParseImageSize(s string) (ImageSize, error) {
	s = strings.Split(s, ".")[0]
	switch ImageSize(s) {
	case ImageSizeXS, ImageSizeSmall, ImageSizeMedium, ImageSizeLarge, ImageSizeXL:
		return ImageSize(s), nil
	default:
		return "", fmt.Errorf("ParseImageSize: invalid image size %q", s)
	}
}

func (c *Cache) compressAndSaveImage(ctx context.Context, imgid uuid.UUID, size ImageSize, image io.Reader) error {
	compressed, err := compressImageWith(ctx, c.processor, size, image)
	if err != nil {
		return fmt.Errorf("CompressAndSaveImage: %w", err)
	}

	err = c.saveImage(imgid, size, compressed)
	if err != nil {
		return fmt.Errorf("CompressAndSaveImage: %w", err)
	}
	return nil
}

// saveImage saves an image to the imgid[:2]/imgid/{size}.ext path
func (c *Cache) saveImage(imgid uuid.UUID, size ImageSize, data io.Reader) error {
	imagePath := c.BuildImagePath(imgid, size)

	// Ensure the cache directory exists
	err := os.MkdirAll(filepath.Dir(imagePath), 0744)
	if err != nil {
		return fmt.Errorf("saveImage: failed to create full image cache directory: %w", err)
	}

	// Write to a temp file and rename so readers never observe a partial image.
	file, err := os.CreateTemp(filepath.Dir(imagePath), "."+string(size)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("saveImage: failed to create image file: %w", err)
	}
	tmpPath := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tmpPath)
	}

	if _, err := io.Copy(file, data); err != nil {
		cleanup()
		return fmt.Errorf("saveImage: failed to save image: %w", err)
	}
	if err := file.Chmod(0644); err != nil {
		cleanup()
		return fmt.Errorf("saveImage: failed to save image: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("saveImage: failed to save image: %w", err)
	}
	if err := os.Rename(tmpPath, imagePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("saveImage: failed to create image file: %w", err)
	}

	return nil
}

// readAllLimited reads at most limit bytes and reports an error if the stream is larger.
func readAllLimited(r io.Reader, limit int64) ([]byte, error) {
	return httpclient.ReadLimited(r, limit)
}

func compressImage(size ImageSize, data io.Reader) (io.Reader, error) {
	return compressImageWith(context.Background(), imageproc.PureGo{}, size, data)
}

func compressImageWith(ctx context.Context, processor imageproc.ImageProcessor, size ImageSize, data io.Reader) (io.Reader, error) {
	imgBytes, err := processor.Process(ctx, data, imageproc.Size(size))
	if err != nil {
		return nil, fmt.Errorf("compressImage: %w", err)
	}
	if len(imgBytes) == 0 {
		return nil, errors.New("compressImage: failed to compress image")
	}
	return bytes.NewReader(imgBytes), nil
}

func (c *Cache) DeleteImage(filename uuid.UUID) error {
	err := os.RemoveAll(filepath.Dir(c.BuildImagePath(filename, ImageSizeSource)))
	if err != nil {
		return fmt.Errorf("DeleteImage: %w", err)
	}

	return nil
}

func (c *Cache) BuildImagePath(imageid uuid.UUID, size ImageSize) string {
	return filepath.Join(c.Dir(), imageid.String()[:2], imageid.String(), string(size)+".webp")
}

func (c *Cache) ForEachCachedImageID(foreach func(imageID uuid.UUID)) error {
	cacheDir := c.Dir()
	prefixDirs, err := os.ReadDir(cacheDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("ForEachCachedImage: reading cache dir: %w", err)
	}

	for _, prefixEntry := range prefixDirs {
		if !prefixEntry.IsDir() {
			continue
		}
		prefixPath := filepath.Join(cacheDir, prefixEntry.Name())

		uuidDirs, err := os.ReadDir(prefixPath)
		if err != nil {
			return fmt.Errorf("ForEachCachedImage: reading prefix dir %s: %w", prefixEntry.Name(), err)
		}

		for _, uuidEntry := range uuidDirs {
			if !uuidEntry.IsDir() {
				continue
			}
			uuidStr := uuidEntry.Name()
			imgid, err := uuid.Parse(uuidStr)
			if err != nil {
				// non-uuid filaname -> ignore
				continue
			}
			foreach(imgid)
		}
	}
	return nil
}
