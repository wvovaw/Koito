package mbz

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/queue"
)

const queenFixture = `{"name":"Queen","disambiguation":"British rock band","life-span":{"begin":"1970","end":"","ended":false},"area":{"id":"8a754a16-0027-3a29-b6d7-2b40ea0481ed","iso-3166-1-codes":["GB"],"name":"United Kingdom","sort-name":"United Kingdom","type":null,"type-id":null,"disambiguation":""},"id":"0383dadf-2a4e-4d10-a46a-e9e041da8eb3","type":"Group","country":"GB","begin-area":{"id":"f03d09b3-39dc-4083-afd6-159e3f0d462f","name":"London","sort-name":"London","type":null,"type-id":null,"disambiguation":"Greater London"},"aliases":[{"name":"Queen","sort-name":"Queen","primary":true,"type":"Artist name","locale":"en"},{"name":"クイーン","sort-name":"クイーン","primary":true,"type":"Artist name","locale":"ja"},{"name":"Old Name","sort-name":"Old Name","primary":false,"type":"Artist name","locale":"en"}]}`

func TestCountryCode(t *testing.T) {
	tests := []struct {
		name string
		a    *MusicBrainzArtist
		want string
	}{
		{"area", &MusicBrainzArtist{Country: "US", Area: MusicBrainzArea{Iso3166_1Codes: []string{"GB"}}}, "GB"},
		{"begin-area", &MusicBrainzArtist{Country: "US", BeginArea: MusicBrainzArea{Iso3166_1Codes: []string{"JP"}}}, "JP"},
		{"country", &MusicBrainzArtist{Country: "de"}, "DE"},
		{"invalid ignored", &MusicBrainzArtist{Country: "USA"}, ""},
		{"invalid area falls back", &MusicBrainzArtist{Country: "GB", Area: MusicBrainzArea{Iso3166_1Codes: []string{"GBR"}}}, "GB"},
		{"non-letters ignored", &MusicBrainzArtist{Country: "G1"}, ""},
		{"worldwide is not a country", &MusicBrainzArtist{Country: "XW", Area: MusicBrainzArea{Iso3166_1Codes: []string{"XW"}}}, ""},
		{"kosovo kept", &MusicBrainzArtist{Area: MusicBrainzArea{Iso3166_1Codes: []string{"XK"}}}, "XK"},
		{"empty", &MusicBrainzArtist{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.a.CountryCode(); got != tt.want {
				t.Fatalf("CountryCode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrimaryAliases(t *testing.T) {
	var artist MusicBrainzArtist
	if err := json.Unmarshal([]byte(queenFixture), &artist); err != nil {
		t.Fatal(err)
	}
	want := []string{"Queen", "クイーン"}
	if got := artist.PrimaryAliases(); !slices.Equal(got, want) {
		t.Fatalf("PrimaryAliases() = %v, want %v", got, want)
	}
}

func TestGetArtist(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path != "/ws/2/artist/0383dadf-2a4e-4d10-a46a-e9e041da8eb3" || r.URL.RawQuery != "inc=aliases" {
			t.Errorf("unexpected request URL: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		w.Write([]byte(queenFixture))
	}))
	defer srv.Close()

	c := &MusicBrainzClient{
		url:          srv.URL,
		userAgent:    "test",
		requestQueue: queue.NewRequestQueue(10, 10),
	}
	defer c.Shutdown()

	id := uuid.MustParse("0383dadf-2a4e-4d10-a46a-e9e041da8eb3")
	artist, err := c.GetArtist(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	require.Equal(t, "Queen", artist.Name)
	require.Equal(t, "British rock band", artist.Disambiguation)
	require.Equal(t, "Group", artist.Type)
	require.Equal(t, "GB", artist.CountryCode())
	require.Equal(t, MusicBrainzLifeSpan{Begin: "1970", End: "", Ended: false}, artist.LifeSpan)
	if n := requests.Load(); n != 1 {
		t.Fatalf("expected 1 request, got %d", n)
	}
}

func TestSearchArtists(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		q := r.URL.Query()
		if r.URL.Path != "/ws/2/artist" || q.Get("query") != `artist:"Queen"` || q.Get("fmt") != "json" || q.Get("limit") != "10" {
			t.Errorf("unexpected request URL: %s?%s", r.URL.Path, r.URL.RawQuery)
		}
		w.Write([]byte(`{"artists":[{"id":"0383dadf-2a4e-4d10-a46a-e9e041da8eb3","name":"Queen","disambiguation":"British rock band","country":"GB","area":{"name":"United Kingdom","iso-3166-1-codes":["GB"]},"type":"Group","life-span":{"begin":"1970","end":"1991","ended":true},"aliases":[{"name":"Queen","primary":true},{"name":"クイーン","primary":true}],"score":100}],"count":1}`))
	}))
	defer srv.Close()

	c := &MusicBrainzClient{
		url:          srv.URL,
		userAgent:    "test",
		requestQueue: queue.NewRequestQueue(10, 10),
	}
	defer c.Shutdown()

	artists, err := c.SearchArtists(context.Background(), "Queen")
	if err != nil {
		t.Fatal(err)
	}
	require.Len(t, artists, 1)
	artist := artists[0]
	require.Equal(t, "0383dadf-2a4e-4d10-a46a-e9e041da8eb3", artist.ID)
	require.Equal(t, "Queen", artist.Name)
	require.Equal(t, "British rock band", artist.Disambiguation)
	require.Equal(t, "GB", artist.CountryCode())
	require.Equal(t, "United Kingdom", artist.Area.Name)
	require.Equal(t, "Group", artist.Type)
	require.Equal(t, MusicBrainzLifeSpan{Begin: "1970", End: "1991", Ended: true}, artist.LifeSpan)
	require.Equal(t, 100, artist.Score)
	require.Equal(t, []MusicBrainzArtistAlias{
		{Name: "Queen", Primary: true},
		{Name: "クイーン", Primary: true},
	}, artist.Aliases)
	if n := requests.Load(); n != 1 {
		t.Fatalf("expected 1 request, got %d", n)
	}
}

func TestSearchArtistsEscapesQuotes(t *testing.T) {
	queries := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries <- r.URL.Query().Get("query")
		_, _ = w.Write([]byte(`{"artists":[],"count":0}`))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	artists, err := c.SearchArtists(context.Background(), `AC/DC "Live" & More`)
	require.NoError(t, err)
	require.Empty(t, artists)
	require.Equal(t, `artist:"AC/DC Live & More"`, <-queries)
}

func TestSearchArtistsErrors(t *testing.T) {
	t.Run("non-ok status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		c := newTestMBZClient(t, srv.URL, 10)
		artists, err := c.SearchArtists(context.Background(), "Queen")
		require.Nil(t, artists)
		require.ErrorContains(t, err, "SearchArtists")
		require.ErrorContains(t, err, "non-ok status")
		require.ErrorIs(t, err, ports.ErrMusicBrainzTransient)
	})

	t.Run("not found is not transient", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		c := newTestMBZClient(t, srv.URL, 10)
		artists, err := c.SearchArtists(context.Background(), "Queen")
		require.Nil(t, artists)
		require.ErrorIs(t, err, ports.ErrMusicBrainzNotFound)
		require.False(t, errors.Is(err, ports.ErrMusicBrainzTransient))
	})

	for _, tt := range []struct {
		name   string
		status int
	}{
		{name: "rate limited", status: http.StatusTooManyRequests},
		{name: "unavailable", status: http.StatusServiceUnavailable},
	} {
		t.Run("retry after is exposed on http error/"+tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(tt.status)
			}))
			defer srv.Close()

			c := newTestMBZClient(t, srv.URL, 10)
			_, err := c.SearchArtists(context.Background(), "Queen")
			require.Error(t, err)
			var mbzErr *ports.MusicBrainzError
			require.ErrorAs(t, err, &mbzErr)
			require.True(t, mbzErr.Transient)
			require.Equal(t, 7*time.Second, mbzErr.RetryAfter)
			require.ErrorIs(t, err, ports.ErrMusicBrainzTransient)
		})
	}

	t.Run("malformed json", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"artists":`))
		}))
		defer srv.Close()

		c := newTestMBZClient(t, srv.URL, 10)
		artists, err := c.SearchArtists(context.Background(), "Queen")
		require.Nil(t, artists)
		require.ErrorContains(t, err, "SearchArtists")
	})
}

func TestSearchArtistsContextDeadlineDuringRequest(t *testing.T) {
	handlerDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(handlerDone)
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.SearchArtists(ctx, "Queen")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(start), 2*time.Second)

	select {
	case <-handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("server handler did not observe request cancellation")
	}
}
