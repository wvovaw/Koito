// package imagesrc defines interfaces for album and artist image providers
package images

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/queue"
)

// MaxImageBytes is the maximum size of an image accepted from providers or users.
const MaxImageBytes int64 = 20 << 20

const maxImageRedirects = 5

// Provider resolves artist and album image URLs from upstream image sources.
type Provider interface {
	GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error)
	GetAlbumImage(ctx context.Context, opts AlbumImageOpts) (string, error)
	ValidateImageURL(ctx context.Context, url string) error
	Shutdown()
}

type ImageSource struct {
	httpClient      *httpclient.Client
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

var httpClient = newHTTPClient("")

func newHTTPClient(userAgent string) *httpclient.Client {
	return httpclient.New(httpclient.Options{
		Timeout:       providerHTTPTimeout,
		UserAgent:     userAgent,
		MaxBodyBytes:  maxProviderResponseBytes,
		CheckRedirect: SafeRedirect,
	})
}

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
	return queue.NewRequestQueueWithClient(5, 5, newHTTPClient(userAgent).HTTPClient())
}

// ValidateURL checks that rawURL is an absolute http(s) URL with a host and no
// embedded credentials.
func ValidateURL(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fmt.Errorf("invalid url: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return fmt.Errorf("unsupported url scheme %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("url is missing host")
	}
	if u.User != nil {
		return fmt.Errorf("url must not include credentials")
	}
	return nil
}

// SafeRedirect is an http.Client CheckRedirect policy that limits redirect
// count, validates each target URL and forbids HTTPS downgrades to HTTP.
func SafeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxImageRedirects {
		return fmt.Errorf("too many redirects")
	}
	if err := ValidateURL(req.URL.String()); err != nil {
		return fmt.Errorf("unsafe redirect: %w", err)
	}
	if len(via) > 0 {
		prev := via[len(via)-1].URL
		if strings.EqualFold(prev.Scheme, "https") && strings.EqualFold(req.URL.Scheme, "http") {
			return fmt.Errorf("unsafe redirect: https to http downgrade")
		}
	}
	return nil
}

// IsImageContentType reports whether contentType has an image/* media type.
func IsImageContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return strings.HasPrefix(strings.ToLower(mediaType), "image/")
}

// New builds an image source with its own provider clients. All functions are no-op if no providers are enabled.
func New(opts ImageSourceOpts) *ImageSource {
	s := &ImageSource{
		caaBaseURL: defaultCAABaseURL,
		httpClient: newHTTPClient(opts.UserAgent),
	}
	if opts.EnableCAA {
		s.caaEnabled = true
	}
	if opts.EnableDeezer {
		s.deezerEnabled = true
		s.deezerC = NewDeezerClient(opts.UserAgent)
	}
	if opts.EnableSubsonic && ValidateURL(opts.SubsonicURL) == nil {
		s.subsonicEnabled = true
		s.subsonicC = NewSubsonicClient(opts.SubsonicURL, opts.SubsonicParams, opts.UserAgent)
	}
	if opts.EnableLastFM && strings.TrimSpace(opts.LastFMApiKey) != "" {
		s.lastfmEnabled = true
		s.lastfmC = NewLastFMClient(strings.TrimSpace(opts.LastFMApiKey), opts.UserAgent)
	}
	return s
}

func (s *ImageSource) client() *httpclient.Client {
	if s != nil && s.httpClient != nil {
		return s.httpClient
	}
	return httpClient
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

func normalizeNames(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (s *ImageSource) GetArtistImage(ctx context.Context, opts ArtistImageOpts) (string, error) {
	l := logger.FromContext(ctx)
	if s == nil {
		return "", nil
	}
	if !s.deezerEnabled && !s.subsonicEnabled && !s.lastfmEnabled {
		l.Warn().Msg("GetArtistImage: No image providers are enabled")
		return "", nil
	}
	aliases := normalizeNames(opts.Aliases)
	if len(aliases) == 0 {
		l.Debug().Msg("GetArtistImage: no aliases provided")
		return "", nil
	}
	if s.subsonicEnabled {
		img, err := s.subsonicC.GetArtistImage(ctx, opts.MBID, aliases[0])
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Subsonic")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Subsonic image fetching is disabled")
	}
	if s.deezerEnabled {
		img, err := s.deezerC.GetArtistImages(ctx, aliases)
		if err != nil {
			l.Debug().Err(err).Msg("GetArtistImage: Could not find artist image from Deezer")
		} else if img != "" {
			return img, nil
		}
	} else {
		l.Debug().Msg("GetArtistImage: Deezer image fetching is disabled")
	}
	if s.lastfmEnabled {
		img, err := s.lastfmC.GetArtistImage(ctx, opts.MBID, aliases[0])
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
	if s == nil {
		return "", nil
	}
	if !s.subsonicEnabled && !s.caaEnabled && !s.lastfmEnabled && !s.deezerEnabled {
		l.Warn().Msg("GetAlbumImage: No image providers are enabled")
		return "", nil
	}
	artists := normalizeNames(opts.Artists)
	album := strings.TrimSpace(opts.Album)
	var artist string
	if len(artists) > 0 {
		artist = artists[0]
	}
	if s.subsonicEnabled {
		if artist == "" || album == "" {
			l.Debug().Msg("GetAlbumImage: skipping Subsonic, no artist or album provided")
		} else {
			img, err := s.subsonicC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find album image from Subsonic")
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
			status, err := s.caaHead(ctx, url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find album image from CoverArtArchive with Release MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
		if opts.ReleaseGroupMbzID != nil && *opts.ReleaseGroupMbzID != uuid.Nil {
			url := fmt.Sprintf(baseURL+"/release-group/%s/front", opts.ReleaseGroupMbzID.String())
			status, err := s.caaHead(ctx, url)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find album image from CoverArtArchive with Release Group MBID")
			} else if status == http.StatusOK {
				return url, nil
			} else {
				l.Debug().Int("status", status).Msg("GetAlbumImage: Got non-OK response from CoverArtArchive")
			}
		}
	}
	if s.lastfmEnabled {
		if artist == "" || album == "" {
			l.Debug().Msg("GetAlbumImage: skipping LastFM, no artist or album provided")
		} else {
			img, err := s.lastfmC.GetAlbumImage(ctx, opts.ReleaseMbzID, artist, album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find album image from LastFM")
			}
			if img != "" {
				return img, nil
			}
			l.Debug().Msg("Could not find album cover from LastFM")
		}
	}
	if s.deezerEnabled {
		if album == "" {
			l.Debug().Msg("GetAlbumImage: skipping Deezer, no album provided")
		} else {
			l.Debug().Msg("Attempting to find album image from Deezer")
			img, err := s.deezerC.GetAlbumImages(ctx, artists, album)
			if err != nil {
				l.Debug().Err(err).Msg("GetAlbumImage: Could not find album image from Deezer")
			} else if img != "" {
				return img, nil
			}
		}
	}
	return "", nil
}

func headStatus(ctx context.Context, client *httpclient.Client, url string) (int, error) {
	resp, err := client.Head(ctx, url)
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

// caaHead performs a HEAD request for CoverArtArchive and returns the status code.
func caaHead(ctx context.Context, url string) (int, error) {
	return headStatus(ctx, httpClient, url)
}

func (s *ImageSource) caaHead(ctx context.Context, url string) (int, error) {
	return headStatus(ctx, s.client(), url)
}

// ValidateImageURL checks if the URL points to a valid image by performing a HEAD request.
func ValidateImageURL(ctx context.Context, url string) error {
	return validateImageURL(ctx, url)
}

func (s *ImageSource) ValidateImageURL(ctx context.Context, url string) error {
	return validateImageURLWithClient(ctx, s.client(), url)
}

func validateImageURL(ctx context.Context, url string) error {
	return validateImageURLWithClient(ctx, httpClient, url)
}

func validateImageURLWithClient(ctx context.Context, client *httpclient.Client, rawURL string) error {
	if err := ValidateURL(rawURL); err != nil {
		return fmt.Errorf("ValidateImageURL: %w", err)
	}
	resp, err := client.Head(ctx, rawURL)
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
	if resp.ContentLength > MaxImageBytes {
		return fmt.Errorf("ValidateImageURL: image exceeds %d bytes", MaxImageBytes)
	}

	contentType := resp.Header.Get("Content-Type")
	if !IsImageContentType(contentType) {
		return fmt.Errorf("ValidateImageURL: URL does not point to an image, content type: %s", contentType)
	}

	return nil
}
