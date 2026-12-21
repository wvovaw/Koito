package mbz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const releaseGroupFixture = `{
	"title": "A Night at the Opera",
	"primary_type": "Album",
	"artist-credit": [{"name": "Queen", "artist": {"name": "Queen"}}],
	"releases": [
		{"title": "A Night at the Opera", "id": "release-1", "status": "Official", "text-representation": {"language": "eng", "script": "Latn"}},
		{"title": "A Night at the Opera", "id": "release-2", "status": "Official", "text-representation": {"language": "eng", "script": "Latn"}},
		{"title": "A Night at the Opera (Pseudo)", "id": "release-3", "status": "Pseudo-Release", "text-representation": {"language": "jpn", "script": "Latn"}},
		{"title": "A Night at the Opera (Pseudo Cyrillic)", "id": "release-4", "status": "Pseudo-Release", "text-representation": {"language": "rus", "script": "Cyrl"}}
	]
}`

const releaseFixture = `{
	"title": "A Night at the Opera",
	"id": "release-1",
	"status": "Official",
	"artist-credit": [{"name": "Queen", "artist": {"name": "Queen"}}],
	"text-representation": {"language": "eng", "script": "Latn"}
}`

type requestURL struct {
	path  string
	query string
}

func TestGetReleaseGroup(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3b")
	requests := make(chan requestURL, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- requestURL{path: r.URL.Path, query: r.URL.RawQuery}
		_, _ = w.Write([]byte(releaseGroupFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	rg, err := c.GetReleaseGroup(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "A Night at the Opera", rg.Title)
	require.Equal(t, "Album", rg.Type)
	require.Len(t, rg.Releases, 4)
	require.Equal(t, "Queen", rg.ArtistCredit[0].Name)

	req := <-requests
	require.Equal(t, "/ws/2/release-group/"+id.String(), req.path)
	require.Equal(t, "inc=releases+artists", req.query)
}

func TestGetRelease(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3c")
	requests := make(chan requestURL, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- requestURL{path: r.URL.Path, query: r.URL.RawQuery}
		_, _ = w.Write([]byte(releaseFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	release, err := c.GetRelease(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "A Night at the Opera", release.Title)
	require.Equal(t, "release-1", release.ID)
	require.Equal(t, "Official", release.Status)
	require.Equal(t, "Latn", release.TextRepresentation.Script)

	req := <-requests
	require.Equal(t, "/ws/2/release/"+id.String(), req.path)
	require.Equal(t, "inc=artists", req.query)
}

func TestGetReleaseTitles(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3b")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(releaseGroupFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	titles, err := c.GetReleaseTitles(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, []string{
		"A Night at the Opera",
		"A Night at the Opera (Pseudo)",
		"A Night at the Opera (Pseudo Cyrillic)",
	}, titles)
}

func TestReleaseGroupToTitles(t *testing.T) {
	require.Empty(t, ReleaseGroupToTitles(&MusicBrainzReleaseGroup{}))
	require.Equal(t, []string{"A", "B"}, ReleaseGroupToTitles(&MusicBrainzReleaseGroup{
		Releases: []MusicBrainzRelease{
			{Title: "A"},
			{Title: "B"},
			{Title: "A"},
		},
	}))
}

func TestGetLatinTitles(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3b")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(releaseGroupFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	titles, err := c.GetLatinTitles(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, []string{"A Night at the Opera (Pseudo)"}, titles)
}

func TestReleaseMethodsPropagateErrors(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3b")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	tests := []struct {
		name string
		call func(*MusicBrainzClient) error
		want string
	}{
		{
			name: "GetReleaseGroup",
			call: func(c *MusicBrainzClient) error {
				_, err := c.GetReleaseGroup(context.Background(), id)
				return err
			},
			want: "GetReleaseGroup",
		},
		{
			name: "GetRelease",
			call: func(c *MusicBrainzClient) error {
				_, err := c.GetRelease(context.Background(), id)
				return err
			},
			want: "GetRelease",
		},
		{
			name: "GetReleaseTitles",
			call: func(c *MusicBrainzClient) error {
				_, err := c.GetReleaseTitles(context.Background(), id)
				return err
			},
			want: "GetReleaseTitles",
		},
		{
			name: "GetLatinTitles",
			call: func(c *MusicBrainzClient) error {
				_, err := c.GetLatinTitles(context.Background(), id)
				return err
			},
			want: "GetLatinTitles",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestMBZClient(t, srv.URL, 100)
			err := tt.call(c)
			require.ErrorContains(t, err, tt.want)
			require.ErrorContains(t, err, "non-ok status")
		})
	}
}
