package ports

import (
	"context"
	"io"

	"github.com/google/uuid"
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
	Shutdown()
}

type ImageInfo struct {
	Path string
	Mime string
}

// ImageCache stores and serves resized cover images.
type ImageCache interface {
	DownloadImage(imgid uuid.UUID, url string) error
	SaveImage(imgid uuid.UUID, image io.Reader) error
	GetImage(imgid uuid.UUID, image string) (*ImageInfo, error)
	DeleteImage(imgid uuid.UUID) error
}
