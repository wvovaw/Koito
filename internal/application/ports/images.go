package ports

import (
	"context"
	"io"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/models"
)

type ArtistImageOpts struct {
	Aliases []string
	MBID    *uuid.UUID
}

type AlbumImageOpts struct {
	Artists           []string
	Album             string
	ReleaseMbzID      *uuid.UUID
	ReleaseGroupMbzID *uuid.UUID
}

// ImageProvider resolves artist and album image URLs from upstream sources.
type ImageProvider interface {
	GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error)
	GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error)
	ValidateImageURL(ctx context.Context, url string) error
	Shutdown()
}

type ImageSize string

const (
	ImageSizeXS     ImageSize = models.ImageSizeXS
	ImageSizeSmall  ImageSize = models.ImageSizeSmall
	ImageSizeMedium ImageSize = models.ImageSizeMedium
	ImageSizeLarge  ImageSize = models.ImageSizeLarge
	ImageSizeXL     ImageSize = models.ImageSizeXL
	ImageSizeSource ImageSize = "source"
)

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

type ImageInfo struct {
	Path string
	Mime string
}

// ImageCache stores and serves resized cover images.
type ImageCache interface {
	DownloadImage(ctx context.Context, imgid uuid.UUID, url string) error
	SaveImage(imgid uuid.UUID, image io.Reader) error
	GetImage(imgid uuid.UUID, image string) (*ImageInfo, error)
	DeleteImage(imgid uuid.UUID) error
	Dir() string
	BuildImagePath(imageid uuid.UUID, size ImageSize) string
	ForEachCachedImageID(foreach func(imageID uuid.UUID)) error
	ParseImageSize(s string) (ImageSize, error)
}
