package images

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/queue"
)

func TestClientConstructorsUseInjectedConfig(t *testing.T) {
	deezer := NewDeezerClient("deezer-agent")
	t.Cleanup(deezer.Shutdown)
	require.Equal(t, deezerBaseUrl, deezer.url)
	require.Equal(t, "deezer-agent", deezer.userAgent)

	subsonic := NewSubsonicClient("https://subsonic.example", "u=x&p=y", "subsonic-agent")
	require.Equal(t, "https://subsonic.example", subsonic.url)
	require.Equal(t, "u=x&p=y", subsonic.authParams)
	require.Equal(t, "subsonic-agent", subsonic.userAgent)

	lastfm := NewLastFMClient("lastfm-key", "lastfm-agent")
	require.Equal(t, "lastfm-key", lastfm.apiKey)
	require.Equal(t, lastFMApiBaseUrl, lastfm.baseUrl)
	require.Equal(t, "lastfm-agent", lastfm.userAgent)
}

type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestHTTPClientHasTimeout(t *testing.T) {
	require.Equal(t, providerHTTPTimeout, httpClient.Timeout())
}

func TestReadLimited(t *testing.T) {
	got, err := readLimited(strings.NewReader("abcd"), 4)
	require.NoError(t, err)
	require.Equal(t, []byte("abcd"), got)

	_, err = readLimited(strings.NewReader("abcde"), 4)
	require.ErrorContains(t, err, "exceeds")

	t.Run("reader error", func(t *testing.T) {
		_, err := readLimited(failingReader{}, 4)
		require.ErrorContains(t, err, "read failed")
	})
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestValidateImageURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD, got %s", r.Method)
		}
		switch r.URL.Path {
		case "/image":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
		case "/text":
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	require.NoError(t, ValidateImageURL(server.URL+"/image"))
	require.ErrorContains(t, ValidateImageURL(server.URL+"/text"), "does not point to an image")
	require.ErrorContains(t, ValidateImageURL(server.URL+"/missing"), "status code")

	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	require.Error(t, ValidateImageURL(closedURL))
}

func TestValidateImageURLClosesBody(t *testing.T) {
	orig := httpClient
	t.Cleanup(func() { httpClient = orig })

	for _, status := range []int{http.StatusOK, http.StatusInternalServerError} {
		body := &closeTracker{Reader: strings.NewReader("")}
		httpClient = httpclient.New(httpclient.Options{
			Timeout: time.Second,
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: status,
					Status:     fmt.Sprintf("%d", status),
					Header:     http.Header{"Content-Type": []string{"image/png"}},
					Body:       body,
					Request:    r,
				}, nil
			}),
		})
		err := ValidateImageURL("http://example.invalid/image")
		if status == http.StatusOK {
			require.NoError(t, err)
		} else {
			require.Error(t, err)
		}
		require.True(t, body.closed, "response body must be closed for status %d", status)
	}
}

func TestCAAHead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD, got %s", r.Method)
		}
		if r.URL.Path == "/ok" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	status, err := caaHead(context.Background(), server.URL+"/ok")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	status, err = caaHead(context.Background(), server.URL+"/fail")
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, status)

	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	_, err = caaHead(context.Background(), closedURL)
	require.Error(t, err)
}

func TestGetAlbumImageCAA(t *testing.T) {
	releaseID := uuid.New()
	groupID := uuid.New()

	var releaseStatus, groupStatus atomic.Int32
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/release/"+releaseID.String()+"/front":
			w.WriteHeader(int(releaseStatus.Load()))
		case r.URL.Path == "/release-group/"+groupID.String()+"/front":
			w.WriteHeader(int(groupStatus.Load()))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	src := &ImageSource{caaEnabled: true, caaBaseURL: serverURL}

	t.Run("release mbz match", func(t *testing.T) {
		releaseStatus.Store(http.StatusOK)
		groupStatus.Store(http.StatusNotFound)
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{ReleaseMbzID: &releaseID})
		require.NoError(t, err)
		require.Equal(t, serverURL+"/release/"+releaseID.String()+"/front", img)
	})

	t.Run("falls back to release group", func(t *testing.T) {
		releaseStatus.Store(http.StatusInternalServerError)
		groupStatus.Store(http.StatusOK)
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{
			ReleaseMbzID:      &releaseID,
			ReleaseGroupMbzID: &groupID,
		})
		require.NoError(t, err)
		require.Equal(t, serverURL+"/release-group/"+groupID.String()+"/front", img)
	})

	t.Run("non-ok responses do not panic", func(t *testing.T) {
		releaseStatus.Store(http.StatusNotFound)
		groupStatus.Store(http.StatusNotFound)
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{
			ReleaseMbzID:      &releaseID,
			ReleaseGroupMbzID: &groupID,
		})
		require.NoError(t, err)
		require.Empty(t, img)
	})

	t.Run("connection error does not panic", func(t *testing.T) {
		closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		closedURL := closed.URL
		closed.Close()
		broken := &ImageSource{caaEnabled: true, caaBaseURL: closedURL}
		img, err := broken.GetAlbumImage(context.Background(), AlbumImageOpts{ReleaseMbzID: &releaseID})
		require.NoError(t, err)
		require.Empty(t, img)
	})
}

func TestEmptyArtistInputsDoNotPanic(t *testing.T) {
	src := New(ImageSourceOpts{
		EnableSubsonic: true,
		EnableLastFM:   true,
		SubsonicURL:    "http://subsonic.invalid",
		LastFMApiKey:   "key",
	})
	t.Cleanup(src.Shutdown)

	img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{})
	require.NoError(t, err)
	require.Empty(t, img)

	img, err = src.GetAlbumImage(context.Background(), AlbumImageOpts{Album: "Album"})
	require.NoError(t, err)
	require.Empty(t, img)

	t.Run("deezer album lookup without artists", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"title":"Album","cover_xl":"https://cdn.example/album.jpg"}]}`))
		}))
		defer server.Close()
		src := &ImageSource{
			deezerEnabled: true,
			deezerC:       &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)},
		}

		img, err = src.GetAlbumImage(context.Background(), AlbumImageOpts{Album: "Album"})
		require.NoError(t, err)
		require.Equal(t, "https://cdn.example/album.jpg", img)
	})
}

func TestImageSourceDisabledProviders(t *testing.T) {
	src := New(ImageSourceOpts{})
	t.Cleanup(src.Shutdown)

	img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
	require.NoError(t, err)
	require.Empty(t, img)

	img, err = src.GetAlbumImage(context.Background(), AlbumImageOpts{Artists: []string{"Artist"}, Album: "Album"})
	require.NoError(t, err)
	require.Empty(t, img)
}

func TestImageSourceInstancesAreIndependent(t *testing.T) {
	newDeezerServer := func(url string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"data":[{"title":"Album","cover_xl":%q}]}`, url)
		}))
	}
	serverA := newDeezerServer("https://cdn.example/a.jpg")
	defer serverA.Close()
	serverB := newDeezerServer("https://cdn.example/b.jpg")
	defer serverB.Close()

	srcA := New(ImageSourceOpts{EnableDeezer: true, UserAgent: "agent-a"})
	t.Cleanup(srcA.Shutdown)
	srcB := New(ImageSourceOpts{EnableDeezer: true, UserAgent: "agent-b"})
	t.Cleanup(srcB.Shutdown)
	srcA.deezerC.url = serverA.URL
	srcB.deezerC.url = serverB.URL

	imgA, err := srcA.GetAlbumImage(context.Background(), AlbumImageOpts{Album: "Album"})
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example/a.jpg", imgA)

	imgB, err := srcB.GetAlbumImage(context.Background(), AlbumImageOpts{Album: "Album"})
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example/b.jpg", imgB)

	// Enabling providers on one instance must not leak into another instance.
	caaOnly := New(ImageSourceOpts{EnableCAA: true})
	t.Cleanup(caaOnly.Shutdown)
	disabled := New(ImageSourceOpts{})
	t.Cleanup(disabled.Shutdown)
	img, err := disabled.GetAlbumImage(context.Background(), AlbumImageOpts{Album: "Album"})
	require.NoError(t, err)
	require.Empty(t, img)
}

func TestImageSourceShutdown(t *testing.T) {
	src := New(ImageSourceOpts{
		EnableCAA:      true,
		EnableDeezer:   true,
		EnableSubsonic: true,
		EnableLastFM:   true,
		UserAgent:      "test",
		SubsonicURL:    "http://subsonic.invalid",
		LastFMApiKey:   "key",
	})
	src.Shutdown()
	src.Shutdown()

	img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
	require.NoError(t, err)
	require.Empty(t, img)

	var nilSrc *ImageSource
	nilSrc.Shutdown()
	(&ImageSource{}).Shutdown()
}

func TestImageSourceFallback(t *testing.T) {
	subsonic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[]}}}`))
	}))
	defer subsonic.Close()
	deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"name":"Artist","picture_xl":"https://cdn.example/artist.jpg"}]}`))
	}))
	defer deezer.Close()

	src := &ImageSource{
		subsonicEnabled: true,
		subsonicC:       &SubsonicClient{url: subsonic.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
		deezerEnabled:   true,
		deezerC:         &DeezerClient{url: deezer.URL, userAgent: "test", requestQueue: newTestQueue(t)},
	}

	img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example/artist.jpg", img)
}

func TestImageSourceDeezerAlbumError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	src := &ImageSource{
		deezerEnabled: true,
		deezerC:       &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)},
	}

	img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{Artists: []string{"Artist"}, Album: "Album"})
	require.Error(t, err)
	require.Empty(t, img)
}

func newTestQueue(t *testing.T) *queue.RequestQueue {
	t.Helper()
	q := queue.NewRequestQueue(10, 10)
	t.Cleanup(q.Shutdown)
	return q
}

func runWithTimeout(t *testing.T, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("request blocked")
		return nil
	}
}

func requireNoGoroutineLeak(t *testing.T, before int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		after := runtime.NumGoroutine()
		if after <= before+1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutine leak: before=%d after=%d", before, after)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDeezerClient(t *testing.T) {
	t.Run("parses successful response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/search/artist" {
				t.Errorf("unexpected path %q", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"name":"Artist","picture_xl":"https://cdn.example/artist.jpg"}]}`))
		}))
		defer server.Close()
		c := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}

		img, err := c.GetArtistImages(context.Background(), []string{"Artist"})
		require.NoError(t, err)
		require.Equal(t, "https://cdn.example/artist.jpg", img)
	})

	t.Run("non-2xx returns error and does not leak goroutine", func(t *testing.T) {
		var fail atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if fail.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"name":"Artist","picture_xl":"https://cdn.example/artist.jpg"}]}`))
		}))
		defer server.Close()
		c := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}

		// warm up the connection so transport goroutines are included in the baseline
		_, err := c.GetArtistImages(context.Background(), []string{"Artist"})
		require.NoError(t, err)
		time.Sleep(50 * time.Millisecond)
		before := runtime.NumGoroutine()

		fail.Store(true)
		for range 3 {
			err = runWithTimeout(t, func() error {
				_, err := c.GetArtistImages(context.Background(), []string{"Artist"})
				return err
			})
			require.ErrorContains(t, err, "non-ok status")
		}
		requireNoGoroutineLeak(t, before)
	})

	t.Run("connection error returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		serverURL := server.URL
		server.Close()
		c := &DeezerClient{url: serverURL, userAgent: "test", requestQueue: newTestQueue(t)}

		err := runWithTimeout(t, func() error {
			_, err := c.GetArtistImages(context.Background(), []string{"Artist"})
			return err
		})
		require.Error(t, err)
	})
}

func TestSubsonicClient(t *testing.T) {
	t.Run("album cover uses matched album", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/rest/search3" {
				t.Errorf("unexpected path %q", r.URL.Path)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"artist":"Other","coverArt":"wrong"},{"artist":"Artist","coverArt":"right"}]}}}`))
		}))
		defer server.Close()
		c := &SubsonicClient{url: server.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}

		img, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(img, server.URL+"/rest/getCoverArt"), "got %q", img)
		require.Contains(t, img, "id=right")
	})

	t.Run("non-2xx returns error and does not leak goroutine", func(t *testing.T) {
		var fail atomic.Bool
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if fail.Load() {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"artist":"Artist","coverArt":"right"}]}}}`))
		}))
		defer server.Close()
		c := &SubsonicClient{url: server.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}

		_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
		require.NoError(t, err)
		time.Sleep(50 * time.Millisecond)
		before := runtime.NumGoroutine()

		fail.Store(true)
		for range 3 {
			err = runWithTimeout(t, func() error {
				_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
				return err
			})
			require.ErrorContains(t, err, "non-ok status")
		}
		requireNoGoroutineLeak(t, before)
	})

	t.Run("connection error returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		serverURL := server.URL
		server.Close()
		c := &SubsonicClient{url: serverURL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}

		err := runWithTimeout(t, func() error {
			_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
			return err
		})
		require.Error(t, err)
	})
}

func TestImageSourceArtistFallbackChain(t *testing.T) {
	t.Run("subsonic and deezer errors fall through to lastfm", func(t *testing.T) {
		subsonicFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer subsonicFail.Close()
		deezerFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer deezerFail.Close()

		var lastfm *httptest.Server
		lastfm = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"artist":{"image":[{"#text":%q,"size":"large"}]},"error":0}`, lastfm.URL+"/img.png")
		}))
		defer lastfm.Close()

		src := &ImageSource{
			subsonicEnabled: true,
			subsonicC:       &SubsonicClient{url: subsonicFail.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
			deezerEnabled:   true,
			deezerC:         &DeezerClient{url: deezerFail.URL, userAgent: "test", requestQueue: newTestQueue(t)},
			lastfmEnabled:   true,
			lastfmC:         &LastFMClient{apiKey: "key", baseUrl: lastfm.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
		require.NoError(t, err)
		require.Equal(t, lastfm.URL+"/img.png", img)
	})

	t.Run("subsonic success short circuits later providers", func(t *testing.T) {
		imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodHead {
				t.Errorf("unexpected method %s", r.Method)
			}
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
		}))
		defer imageServer.Close()

		subsonic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"artistImageUrl":%q}]}}}`, imageServer.URL+"/img.png")
		}))
		defer subsonic.Close()
		var deezerCalled atomic.Bool
		deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			deezerCalled.Store(true)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer deezer.Close()

		src := &ImageSource{
			subsonicEnabled: true,
			subsonicC:       &SubsonicClient{url: subsonic.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
			deezerEnabled:   true,
			deezerC:         &DeezerClient{url: deezer.URL, userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
		require.NoError(t, err)
		require.Equal(t, imageServer.URL+"/img.png", img)
		require.False(t, deezerCalled.Load())
	})

	t.Run("all provider errors are swallowed", func(t *testing.T) {
		fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer fail.Close()

		src := &ImageSource{
			subsonicEnabled: true,
			subsonicC:       &SubsonicClient{url: fail.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
			deezerEnabled:   true,
			deezerC:         &DeezerClient{url: fail.URL, userAgent: "test", requestQueue: newTestQueue(t)},
			lastfmEnabled:   true,
			lastfmC:         &LastFMClient{apiKey: "key", baseUrl: fail.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetArtistImage(context.Background(), ArtistImageOpts{Aliases: []string{"Artist"}})
		require.NoError(t, err)
		require.Empty(t, img)
	})
}

func TestImageSourceAlbumFallbackChain(t *testing.T) {
	t.Run("subsonic and lastfm errors fall through to deezer", func(t *testing.T) {
		fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer fail.Close()
		deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"title":"Album","cover_xl":"https://cdn.example/album.jpg"}]}`))
		}))
		defer deezer.Close()

		src := &ImageSource{
			subsonicEnabled: true,
			subsonicC:       &SubsonicClient{url: fail.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
			lastfmEnabled:   true,
			lastfmC:         &LastFMClient{apiKey: "key", baseUrl: fail.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)},
			deezerEnabled:   true,
			deezerC:         &DeezerClient{url: deezer.URL, userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{Artists: []string{"Artist"}, Album: "Album"})
		require.NoError(t, err)
		require.Equal(t, "https://cdn.example/album.jpg", img)
	})

	t.Run("subsonic success short circuits later providers", func(t *testing.T) {
		subsonic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"artist":"Artist","coverArt":"cover-1"}]}}}`))
		}))
		defer subsonic.Close()
		var deezerCalled atomic.Bool
		deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			deezerCalled.Store(true)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer deezer.Close()

		src := &ImageSource{
			subsonicEnabled: true,
			subsonicC:       &SubsonicClient{url: subsonic.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)},
			deezerEnabled:   true,
			deezerC:         &DeezerClient{url: deezer.URL, userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{Artists: []string{"Artist"}, Album: "Album"})
		require.NoError(t, err)
		require.Contains(t, img, "/rest/getCoverArt")
		require.Contains(t, img, "id=cover-1")
		require.False(t, deezerCalled.Load())
	})

	t.Run("lastfm success short circuits deezer", func(t *testing.T) {
		var lastfm *httptest.Server
		lastfm = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"album":{"name":"Album","image":[{"#text":%q,"size":"large"}]},"error":0}`, lastfm.URL+"/img.png")
		}))
		defer lastfm.Close()
		var deezerCalled atomic.Bool
		deezer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			deezerCalled.Store(true)
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer deezer.Close()

		src := &ImageSource{
			lastfmEnabled: true,
			lastfmC:       &LastFMClient{apiKey: "key", baseUrl: lastfm.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)},
			deezerEnabled: true,
			deezerC:       &DeezerClient{url: deezer.URL, userAgent: "test", requestQueue: newTestQueue(t)},
		}
		img, err := src.GetAlbumImage(context.Background(), AlbumImageOpts{Artists: []string{"Artist"}, Album: "Album"})
		require.NoError(t, err)
		require.Equal(t, lastfm.URL+"/img.png", img)
		require.False(t, deezerCalled.Load())
	})
}

func TestLastFMSelectBestImage(t *testing.T) {
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer imageServer.Close()
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer badServer.Close()

	good := imageServer.URL + "/300x300.png"
	overridden := imageServer.URL + "/600x600.png"
	bad := badServer.URL + "/300x300.png"

	tests := []struct {
		name   string
		images []lastFMImage
		want   string
	}{
		{name: "no images", images: nil, want: ""},
		{name: "placeholder filtered", images: []lastFMImage{{URL: "https://lastfm.example/" + lastFMPlaceholderHash + "/300x300.png", Size: "mega"}}, want: ""},
		{name: "empty url skipped", images: []lastFMImage{{URL: "", Size: "mega"}}, want: ""},
		{name: "mega preferred and resized", images: []lastFMImage{{URL: "https://lastfm.example/small.png", Size: "small"}, {URL: good, Size: "mega"}}, want: overridden},
		{name: "extralarge resized", images: []lastFMImage{{URL: good, Size: "extralarge"}}, want: overridden},
		{name: "large resized", images: []lastFMImage{{URL: good, Size: "large"}}, want: overridden},
		{name: "mega validation failure returns original", images: []lastFMImage{{URL: bad, Size: "mega"}}, want: bad},
		{name: "extralarge validation failure returns original", images: []lastFMImage{{URL: bad, Size: "extralarge"}}, want: bad},
		{name: "large validation failure returns original", images: []lastFMImage{{URL: bad, Size: "large"}}, want: bad},
		{name: "medium preferred over small", images: []lastFMImage{{URL: "https://lastfm.example/s.png", Size: "small"}, {URL: "https://lastfm.example/m.png", Size: "medium"}}, want: "https://lastfm.example/m.png"},
		{name: "small fallback", images: []lastFMImage{{URL: "https://lastfm.example/s.png", Size: "small"}}, want: "https://lastfm.example/s.png"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &LastFMClient{}
			require.Equal(t, tt.want, client.selectBestImage(context.Background(), tt.images))
		})
	}
}

func TestLastFMClientArtist(t *testing.T) {
	t.Run("mbid success", func(t *testing.T) {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"artist":{"name":"Artist","image":[{"#text":%q,"size":"large"}]},"error":0}`, server.URL+"/img.png")
		}))
		defer server.Close()
		client := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}
		mbid := uuid.New()
		img, err := client.GetArtistImage(context.Background(), &mbid, "Artist")
		require.NoError(t, err)
		require.Equal(t, server.URL+"/img.png", img)
	})

	t.Run("mbid api error falls back to name", func(t *testing.T) {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("mbid") != "" {
				_, _ = w.Write([]byte(`{"artist":{},"error":6,"message":"not found"}`))
				return
			}
			_, _ = fmt.Fprintf(w, `{"artist":{"name":"Artist","image":[{"#text":%q,"size":"large"}]},"error":0}`, server.URL+"/img.png")
		}))
		defer server.Close()
		client := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}
		mbid := uuid.New()
		img, err := client.GetArtistImage(context.Background(), &mbid, "Artist")
		require.NoError(t, err)
		require.Equal(t, server.URL+"/img.png", img)
	})

	t.Run("api error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"artist":{},"error":6,"message":"not found"}`))
		}))
		defer server.Close()
		client := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImage(context.Background(), nil, "Artist")
		require.ErrorContains(t, err, "LastFM API error 6")
	})

	t.Run("no suitable image", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"artist":{"name":"Artist","image":[]},"error":0}`))
		}))
		defer server.Close()
		client := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImage(context.Background(), nil, "Artist")
		require.ErrorContains(t, err, "no suitable image found")
	})

	t.Run("unvalidated image url is rejected", func(t *testing.T) {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"artist":{"name":"Artist","image":[{"#text":%q,"size":"large"}]},"error":0}`, server.URL+"/missing.png")
		}))
		defer server.Close()
		client := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImage(context.Background(), nil, "Artist")
		require.ErrorContains(t, err, "failed to validate image url")
	})
}

func TestDeezerClientFallbacks(t *testing.T) {
	t.Run("artist empty data is an error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImages(context.Background(), []string{"Artist"})
		require.ErrorContains(t, err, "artist image not found")
	})

	t.Run("artist name mismatch is an error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"name":"Other","picture_xl":"https://cdn.example/other.jpg"}]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImages(context.Background(), []string{"Artist"})
		require.ErrorContains(t, err, "artist image not found")
	})

	t.Run("romanized match takes precedence", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("q") != "Artist" {
				t.Errorf("unexpected query %q", r.URL.Query().Get("q"))
				_, _ = w.Write([]byte(`{"data":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"name":"Artist","picture_xl":"https://cdn.example/artist.jpg"}]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		img, err := client.GetArtistImages(context.Background(), []string{"Artist"})
		require.NoError(t, err)
		require.Equal(t, "https://cdn.example/artist.jpg", img)
	})

	t.Run("artist empty data after non-ascii alias", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImages(context.Background(), []string{"Björk"})
		require.ErrorContains(t, err, "artist image not found")
	})

	t.Run("album falls back to title search", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			q := r.URL.Query().Get("q")
			if strings.Contains(q, "artist:") {
				_, _ = w.Write([]byte(`{"data":[]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"title":"Album","cover_xl":"https://cdn.example/album.jpg"}]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		img, err := client.GetAlbumImages(context.Background(), []string{"Artist"}, "Album")
		require.NoError(t, err)
		require.Equal(t, "https://cdn.example/album.jpg", img)
	})

	t.Run("album not found", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"title":"Other","cover_xl":"https://cdn.example/other.jpg"}]}`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetAlbumImages(context.Background(), []string{"Artist"}, "Album")
		require.ErrorContains(t, err, "album image not found")
	})

	t.Run("malformed json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`not json`))
		}))
		defer server.Close()
		client := &DeezerClient{url: server.URL, userAgent: "test", requestQueue: newTestQueue(t)}
		_, err := client.GetArtistImages(context.Background(), []string{"Artist"})
		require.ErrorContains(t, err, "getEntity")
	})
}

func TestSubsonicClientArtistAndMBID(t *testing.T) {
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer imageServer.Close()
	badImageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer badImageServer.Close()

	subsonic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		q := r.URL.Query().Get("query")
		switch q {
		case "Missing":
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[],"album":[]}}}`))
		case "BadUrl":
			_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"artistImageUrl":%q}]}}}`, badImageServer.URL+"/bad.png")
		case "Artist":
			_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"artistImageUrl":%q}]}}}`, imageServer.URL+"/img.png")
		default:
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[],"album":[]}}}`))
		}
	}))
	defer subsonic.Close()

	client := &SubsonicClient{url: subsonic.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}

	t.Run("artist name match", func(t *testing.T) {
		img, err := client.GetArtistImage(context.Background(), nil, "Artist")
		require.NoError(t, err)
		require.Equal(t, imageServer.URL+"/img.png", img)
	})

	t.Run("artist not found", func(t *testing.T) {
		_, err := client.GetArtistImage(context.Background(), nil, "Missing")
		require.ErrorContains(t, err, "failed to get artist art")
	})

	t.Run("artist image url validation error", func(t *testing.T) {
		_, err := client.GetArtistImage(context.Background(), nil, "BadUrl")
		require.ErrorContains(t, err, "failed to get validate image url")
	})

	t.Run("artist by mbid returns validated image without name fallback", func(t *testing.T) {
		mbid := uuid.New()
		var nameQueries atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("query") == mbid.String() {
				_, _ = fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","searchResult3":{"artist":[{"artistImageUrl":%q}]}}}`, imageServer.URL+"/img.png")
				return
			}
			nameQueries.Add(1)
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"artist":[]}}}`))
		}))
		defer server.Close()
		c := &SubsonicClient{url: server.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}
		img, err := c.GetArtistImage(context.Background(), &mbid, "Artist")
		require.NoError(t, err)
		require.Equal(t, imageServer.URL+"/img.png", img)
		require.Zero(t, nameQueries.Load())
	})

	t.Run("album by mbid returns cover art url", func(t *testing.T) {
		mbid := uuid.New()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("query") == mbid.String() {
				_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"coverArt":"cover-mbid"}]}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[]}}}`))
		}))
		defer server.Close()
		c := &SubsonicClient{url: server.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}
		img, err := c.GetAlbumImage(context.Background(), &mbid, "Artist", "Album")
		require.NoError(t, err)
		require.Contains(t, img, "id=cover-mbid")
	})

	t.Run("album artist mismatch is an error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"album":[{"artist":"Other","coverArt":"cover-1"}]}}}`))
		}))
		defer server.Close()
		c := &SubsonicClient{url: server.URL, userAgent: "test", authParams: "u=x&p=y", requestQueue: newTestQueue(t)}
		_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
		require.ErrorContains(t, err, "failed to get album art from subsonic")
	})
}

func TestLastFMClient(t *testing.T) {
	t.Run("parses successful response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/img" {
				w.Header().Set("Content-Type", "image/png")
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"album":{"name":"Album","image":[{"#text":"http://%s/img","size":"large"}]},"error":0}`, r.Host)
		}))
		defer server.Close()
		c := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}

		img, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
		require.NoError(t, err)
		require.Equal(t, server.URL+"/img", img)
	})

	t.Run("5xx returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()
		c := &LastFMClient{apiKey: "key", baseUrl: server.URL + "/", userAgent: "test", requestQueue: newTestQueue(t)}

		err := runWithTimeout(t, func() error {
			_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
			return err
		})
		require.ErrorContains(t, err, "server error")
	})

	t.Run("connection error returns error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		serverURL := server.URL
		server.Close()
		c := &LastFMClient{apiKey: "key", baseUrl: serverURL + "/", userAgent: "test", requestQueue: newTestQueue(t)}

		err := runWithTimeout(t, func() error {
			_, err := c.GetAlbumImage(context.Background(), nil, "Artist", "Album")
			return err
		})
		require.Error(t, err)
	})
}

func FuzzValidateImageURL(f *testing.F) {
	for _, seed := range []string{
		"",
		"http://example.invalid/image.jpg",
		"https://example.invalid/image.png?size=large",
		"://bad-url",
		"ftp://example.invalid/image",
		"http://",
		"http://[::1",
		"not a url",
		"http://example.invalid/a b",
		"http://user:pass@example.invalid/image",
	} {
		f.Add(seed)
	}

	orig := httpClient
	f.Cleanup(func() { httpClient = orig })

	var lastBody *closeTracker
	httpClient = httpclient.New(httpclient.Options{
		Timeout: time.Second,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			lastBody = &closeTracker{Reader: strings.NewReader("")}
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       lastBody,
				Request:    r,
			}, nil
		}),
	})

	f.Fuzz(func(t *testing.T, rawURL string) {
		lastBody = nil
		err := ValidateImageURL(rawURL)
		if err != nil {
			require.Nil(t, lastBody, "response body must not exist when validation fails before the request")
			require.Error(t, ValidateImageURL(rawURL))
			return
		}
		require.NotNil(t, lastBody)
		require.True(t, lastBody.closed, "response body must be closed on success")
		require.NoError(t, ValidateImageURL(rawURL))
	})
}
