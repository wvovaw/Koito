package images

import (
	"context"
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
	require.Positive(t, httpClient.Timeout)
}

func TestReadLimited(t *testing.T) {
	got, err := readLimited(strings.NewReader("abcd"), 4)
	require.NoError(t, err)
	require.Equal(t, []byte("abcd"), got)

	_, err = readLimited(strings.NewReader("abcde"), 4)
	require.ErrorContains(t, err, "exceeds")
}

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
		httpClient = &http.Client{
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
		}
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

	status, err := caaHead(server.URL + "/ok")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	status, err = caaHead(server.URL + "/fail")
	require.NoError(t, err)
	require.Equal(t, http.StatusInternalServerError, status)

	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	_, err = caaHead(closedURL)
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
