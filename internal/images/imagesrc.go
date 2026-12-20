// package imagesrc defines interfaces for album and artist image providers
package images

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/logger"
)

type ImageSource struct {
	deezerEnabled   bool
	deezerC         *DeezerClient
	subsonicEnabled bool
	subsonicC       *SubsonicClient
	lastfmEnabled   bool
	lastfmC         *LastFMClient
	caaEnabled      bool
}
type ImageSourceOpts struct {
	UserAgent      string
	EnableCAA      bool
	EnableDeezer   bool
	EnableSubsonic bool
	EnableLastFM   bool
	SubsonicURL    string
	SubsonicParams string
	LastFMApiKey   string
}

var (
	once   sync.Once
	imgsrc ImageSource

	httpClient = &http.Client{Timeout: 10 * time.Second}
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

var caaBaseUrl = "https://coverartarchive.org"

const maxProviderResponseBytes = 1 << 20

// readLimited reads at most limit bytes and reports an error if the response is larger.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds %d bytes", limit)
	}
	return data, nil
}

// all functions are no-op if no providers are enabled
func Initialize(opts ImageSourceOpts) {
	once.Do(func() {
		if opts.EnableCAA {
			imgsrc.caaEnabled = true
		}
		if opts.EnableDeezer {
			imgsrc.deezerEnabled = true
			imgsrc.deezerC = NewDeezerClient(opts.UserAgent)
		}
		if opts.EnableSubsonic {
			imgsrc.subsonicEnabled = true
			imgsrc.subsonicC = NewSubsonicClient(opts.SubsonicURL, opts.SubsonicParams, opts.UserAgent)
		}
		if opts.EnableLastFM {
			imgsrc.lastfmEnabled = true
			imgsrc.lastfmC = NewLastFMClient(opts.LastFMApiKey, opts.UserAgent)
		}
	})
}

func Shutdown() {
	if imgsrc.deezerC != nil {
		imgsrc.deezerC.Shutdown()
	}
}

func GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	if !imgsrc.deezerEnabled && !imgsrc.subsonicEnabled && !imgsrc.lastfmEnabled {
		l.Warn().Msg("GetArtistImage: No image providers are enabled")
		return "", nil
	}
	if len(opts.Aliases) == 0 {
		l.Debug().Msg("GetArtistImage: no aliases provided")
		return "", nil
	}
	if imgsrc.subsonicEnabled {
		img, err := imgsrc.subsonicC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Subsonic")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Subsonic image fetching is disabled")
	}
	if imgsrc.deezerEnabled {
		img, err := imgsrc.deezerC.GetArtistImages(ctx, opts.Aliases)
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Deezer")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Deezer image fetching is disabled")
	}
	if imgsrc.lastfmEnabled {
		img, err := imgsrc.lastfmC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from LastFM")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: LastFM image fetching is disabled")
	}
	return "", nil
}

func GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	var artist string
	if len(opts.Artists) > 0 {
		artist = opts.Artists[0]
	}
	if imgsrc.subsonicEnabled {
		if artist == "" {
			l.Debug().Msg("GetAlbumImage: skipping Subsonic, no artist provided")
		} else {
			img, err := imgsrc.subsonicC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, opts.Album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Subsonic")
			}
			if img != "" {
				return img, nil
			}
			l.Debug().Msg("Could not find album cover from Subsonic")
		}
	}
	if imgsrc.caaEnabled {
		l.Debug().Msg("Attempting to find album image from CoverArtArchive")
		if opts.ReleaseMbzID != nil && *opts.ReleaseMbzID != uuid.Nil {
			url := fmt.Sprintf(caaBaseUrl+"/release/%s/front", opts.ReleaseMbzID.String())
			status, err := caaHead(url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from CoverArtArchive with Release MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
		if opts.ReleaseGroupMbzID != nil && *opts.ReleaseGroupMbzID != uuid.Nil {
			url := fmt.Sprintf(caaBaseUrl+"/release-group/%s/front", opts.ReleaseGroupMbzID.String())
			status, err := caaHead(url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from CoverArtArchive with Release Group MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
	}
	if imgsrc.lastfmEnabled {
		if artist == "" {
			l.Debug().Msg("GetAlbumImage: skipping LastFM, no artist provided")
		} else {
			img, err := imgsrc.lastfmC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, opts.Album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from LastFM")
			}
			if img != "" {
				return img, nil
			}
			l.Debug().Msg("Could not find album cover from LastFM")
		}
	}
	if imgsrc.deezerEnabled {
		l.Debug().Msg("Attempting to find album image from Deezer")
		img, err := imgsrc.deezerC.GetAlbumImages(ctx, opts.Artists, opts.Album)
		if err != nil {
			l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Deezer")
			return "", err
		}
		return img, nil
	}
	l.Warn().Msg("GetAlbumImage: No image providers are enabled")
	return "", nil
}

// caaHead performs a HEAD request for CoverArtArchive and returns the status code.
func caaHead(url string) (int, error) {
	resp, err := httpClient.Head(url)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return 0, err
	}
	if resp == nil {
		return 0, fmt.Errorf("caaHead: nil response")
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode, nil
}

// ValidateImageURL checks if the URL points to a valid image by performing a HEAD request.
func ValidateImageURL(url string) error {
	resp, err := httpClient.Head(url)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return fmt.Errorf("ValidateImageURL: http.Head: %w", err)
	}
	if resp == nil {
		return fmt.Errorf("ValidateImageURL: nil response")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ValidateImageURL: HEAD request failed, status code: %d", resp.StatusCode)
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "image/") {
		return fmt.Errorf("ValidateImageURL: URL does not point to an image, content type: %s", contentType)
	}

	return nil
}
