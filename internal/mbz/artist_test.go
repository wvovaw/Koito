package mbz

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/gabehf/koito/queue"
)

const queenFixture = `{"name":"Queen","area":{"id":"8a754a16-0027-3a29-b6d7-2b40ea0481ed","iso-3166-1-codes":["GB"],"name":"United Kingdom","sort-name":"United Kingdom","type":null,"type-id":null,"disambiguation":""},"id":"0383dadf-2a4e-4d10-a46a-e9e041da8eb3","type":"Group","country":"GB","begin-area":{"id":"f03d09b3-39dc-4083-afd6-159e3f0d462f","name":"London","sort-name":"London","type":null,"type-id":null,"disambiguation":"Greater London"},"aliases":[{"name":"Queen","sort-name":"Queen","primary":true,"type":"Artist name","locale":"en"},{"name":"クイーン","sort-name":"クイーン","primary":true,"type":"Artist name","locale":"ja"},{"name":"Old Name","sort-name":"Old Name","primary":false,"type":"Artist name","locale":"en"}]}`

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
	if artist.Name != "Queen" || artist.Type != "Group" || artist.CountryCode() != "GB" {
		t.Fatalf("unexpected artist: %+v", artist)
	}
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
		w.Write([]byte(`{"artists":[{"name":"Queen","country":"GB","score":100}],"count":1}`))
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
	if len(artists) != 1 || artists[0].Name != "Queen" || artists[0].CountryCode() != "GB" || artists[0].Score != 100 {
		t.Fatalf("unexpected artists: %+v", artists)
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("expected 1 request, got %d", n)
	}
}
