// package imagesrc defines interfaces for album and artist image providers
package images

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/queue"
)

// Provider resolves artist and album image URLs from upstream image sources.
type Provider interface {
	GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error)
	GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error)
	Shutdown()
}

type ImageSource struct {
	deezerEnabled   bool
	deezerC         *DeezerClient
	subsonicEnabled bool
	subsonicC       *SubsonicClient
	lastfmEnabled   bool
	lastfmC         *LastFMClient
	caaEnabled      bool
	caaBaseURL      string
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

const providerHTTPTimeout = 10 * time.Second

var httpClient = httpclient.New(httpclient.Options{
	Timeout:      providerHTTPTimeout,
	MaxBodyBytes: maxProviderResponseBytes,
})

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

const defaultCAABaseURL = "https://coverartarchive.org"

const maxProviderResponseBytes = 1 << 20

// readLimited reads at most limit bytes and reports an error if the response is larger.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	return httpclient.ReadLimited(r, limit)
}

func newProviderQueue(userAgent string) *queue.RequestQueue {
	client := httpclient.New(httpclient.Options{
		Timeout:      providerHTTPTimeout,
		UserAgent:    userAgent,
		MaxBodyBytes: maxProviderResponseBytes,
	})
	return queue.NewRequestQueueWithClient(5, 5, client.HTTPClient())
}

// New builds an image source with its own provider clients. All functions are no-op if no providers are enabled.
func New(opts ImageSourceOpts) *ImageSource {
	s := &ImageSource{caaBaseURL: defaultCAABaseURL}
	if opts.EnableCAA {
		s.caaEnabled = true
	}
	if opts.EnableDeezer {
		s.deezerEnabled = true
		s.deezerC = NewDeezerClient(opts.UserAgent)
	}
	if opts.EnableSubsonic {
		s.subsonicEnabled = true
		s.subsonicC = NewSubsonicClient(opts.SubsonicURL, opts.SubsonicParams, opts.UserAgent)
	}
	if opts.EnableLastFM {
		s.lastfmEnabled = true
		s.lastfmC = NewLastFMClient(opts.LastFMApiKey, opts.UserAgent)
	}
	return s
}

func (s *ImageSource) Shutdown() {
	if s == nil {
		return
	}
	if s.deezerC != nil {
		s.deezerC.Shutdown()
	}
	if s.subsonicC != nil {
		s.subsonicC.Shutdown()
	}
	if s.lastfmC != nil {
		s.lastfmC.Shutdown()
	}
}

func (s *ImageSource) GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	if !s.deezerEnabled && !s.subsonicEnabled && !s.lastfmEnabled {
		l.Warn().Msg("GetArtistImage: No image providers are enabled")
		return "", nil
	}
	if len(opts.Aliases) == 0 {
		l.Debug().Msg("GetArtistImage: no aliases provided")
		return "", nil
	}
	if s.subsonicEnabled {
		img, err := s.subsonicC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Subsonic")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Subsonic image fetching is disabled")
	}
	if s.deezerEnabled {
		img, err := s.deezerC.GetArtistImages(ctx, opts.Aliases)
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Deezer")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Deezer image fetching is disabled")
	}
	if s.lastfmEnabled {
		img, err := s.lastfmC.GetArtistImage(ctx, opts.MBID, opts.Aliases[0])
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

func (s *ImageSource) GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	var artist string
	if len(opts.Artists) > 0 {
		artist = opts.Artists[0]
	}
	if s.subsonicEnabled {
		if artist == "" {
			l.Debug().Msg("GetAlbumImage: skipping Subsonic, no artist provided")
		} else {
			img, err := s.subsonicC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, opts.Album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from Subsonic")
			}
			if img != "" {
				return img, nil
			}
			l.Debug().Msg("Could not find album cover from Subsonic")
		}
	}
	if s.caaEnabled {
		baseURL := s.caaBaseURL
		if baseURL == "" {
			baseURL = defaultCAABaseURL
		}
		l.Debug().Msg("Attempting to find album image from CoverArtArchive")
		if opts.ReleaseMbzID != nil && *opts.ReleaseMbzID != uuid.Nil {
			url := fmt.Sprintf(baseURL+"/release/%s/front", opts.ReleaseMbzID.String())
			status, err := caaHead(ctx, url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from CoverArtArchive with Release MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
		if opts.ReleaseGroupMbzID != nil && *opts.ReleaseGroupMbzID != uuid.Nil {
			url := fmt.Sprintf(baseURL+"/release-group/%s/front", opts.ReleaseGroupMbzID.String())
			status, err := caaHead(ctx, url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from CoverArtArchive with Release Group MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
	}
	if s.lastfmEnabled {
		if artist == "" {
			l.Debug().Msg("GetAlbumImage: skipping LastFM, no artist provided")
		} else {
			img, err := s.lastfmC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, opts.Album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find artist image from LastFM")
			}
			if img != "" {
				return img, nil
			}
			l.Debug().Msg("Could not find album cover from LastFM")
		}
	}
	if s.deezerEnabled {
		l.Debug().Msg("Attempting to find album image from Deezer")
		img, err := s.deezerC.GetAlbumImages(ctx, opts.Artists, opts.Album)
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
func caaHead(ctx context.Context, url string) (int, error) {
	resp, err := httpClient.Head(ctx, url)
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
	return validateImageURL(context.Background(), url)
}

func validateImageURL(ctx context.Context, url string) error {
	resp, err := httpClient.Head(ctx, url)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return fmt.Errorf("ValidateImageURL: %w", err)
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
