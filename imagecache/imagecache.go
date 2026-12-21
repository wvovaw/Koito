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
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/h2non/bimg"
	"golang.org/x/sync/singleflight"

	"github.com/gabehf/koito/internal/httpclient"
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

	maxImageBytes       int64 = 20 << 20
	downloadHTTPTimeout       = 30 * time.Second
)

type Cache struct {
	configDir string
	client    *httpclient.Client
}

func New(configDir string) *Cache {
	return NewWithUserAgent(configDir, "")
}

func NewWithUserAgent(configDir, userAgent string) *Cache {
	return &Cache{
		configDir: configDir,
		client: httpclient.New(httpclient.Options{
			Timeout:      downloadHTTPTimeout,
			UserAgent:    userAgent,
			MaxBodyBytes: maxImageBytes,
		}),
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
func (c *Cache) DownloadImage(imgid uuid.UUID, url string) error {
	err := images.ValidateImageURL(url)
	if err != nil {
		return fmt.Errorf("DownloadImage: %w", err)
	}
	resp, err := c.client.Get(context.Background(), url)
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

	err = c.compressAndSaveImage(imgid, ImageSizeSource, resp.Body)
	if err != nil {
		return fmt.Errorf("DownloadImage: %w", err)
	}
	return nil
}

// SaveImage saves the image at source quality to the cache.
func (c *Cache) SaveImage(imgid uuid.UUID, image io.Reader) error {
	return c.compressAndSaveImage(imgid, ImageSizeSource, image)
}

type ImageInfo struct {
	Path string
	Mime string
}

// GetImage takes the UUID image id and image filename e.g. "128x128.webp" and returns the path and mime type of the
// image in the cache. If the image does not exist in the cache in either the desired or source sizes,
// returns a fs.ErrNotExist error.
func (c *Cache) GetImage(imgid uuid.UUID, image string) (*ImageInfo, error) {
	var resizeGroup singleflight.Group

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
		_, err, _ = resizeGroup.Do(resizeKey, func() (any, error) {
			return nil, c.compressAndSaveImage(imgid, imageSize, bytes.NewReader(imageBuf))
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

func (c *Cache) compressAndSaveImage(imgid uuid.UUID, size ImageSize, image io.Reader) error {
	compressed, err := compressImage(size, image)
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
	err := os.MkdirAll(path.Dir(imagePath), 0744)
	if err != nil {
		return fmt.Errorf("saveImage: failed to create full image cache directory: %w", err)
	}

	// Create a file in the cache directory
	file, err := os.Create(imagePath)
	if err != nil {
		return fmt.Errorf("saveImage: failed to create image file: %w", err)
	}
	defer func() { _ = file.Close() }()

	// Save the image to the file
	_, err = io.Copy(file, data)
	if err != nil {
		return fmt.Errorf("saveImage: failed to save image: %w", err)
	}

	return nil
}

// readAllLimited reads at most limit bytes and reports an error if the stream is larger.
func readAllLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("image exceeds %d bytes", limit)
	}
	return data, nil
}

func compressImage(size ImageSize, data io.Reader) (io.Reader, error) {
	imgBytes, err := readAllLimited(data, maxImageBytes)
	if err != nil {
		return nil, fmt.Errorf("compressImage: %w", err)
	}
	px := size.Width()

	if size == ImageSizeSource {
		ogsize, err := bimg.Size(imgBytes)
		if err != nil {
			return nil, fmt.Errorf("compressImage: bimg.Size: %w", err)
		}
		tmpx := min(ogsize.Width, ogsize.Height)
		px = min(tmpx, ImageSizeSource.Width())
	}

	quality := 85
	if size == ImageSizeSource {
		quality = 100
	}

	// Resize with bimg
	imgBytes, err = bimg.NewImage(imgBytes).Process(bimg.Options{
		Width:         px,
		Height:        px,
		Crop:          true,
		Quality:       quality,
		StripMetadata: true,
		Type:          bimg.WEBP,
	})
	if err != nil {
		return nil, fmt.Errorf("compressImage: bimg.NewImage: %w", err)
	}
	if len(imgBytes) == 0 {
		return nil, fmt.Errorf("compressImage: failed to compress image: %w", err)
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
