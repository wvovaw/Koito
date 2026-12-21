package mbz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const recordingFixture = `{"title":"Bohemian Rhapsody","length":355000}`

func TestGetTrack(t *testing.T) {
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3d")
	requests := make(chan requestURL, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- requestURL{path: r.URL.Path, query: r.URL.RawQuery}
		_, _ = w.Write([]byte(recordingFixture))
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	track, err := c.GetTrack(context.Background(), id)
	require.NoError(t, err)
	require.Equal(t, "Bohemian Rhapsody", track.Title)
	require.Equal(t, 355000, track.LengthMs)

	req := <-requests
	require.Equal(t, "/ws/2/recording/"+id.String(), req.path)
	require.Empty(t, req.query)
}

func TestGetTrackError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestMBZClient(t, srv.URL, 10)
	id := uuid.MustParse("6b7e4c4f-5d5e-4a5e-8f4b-3d3b3b3b3b3d")
	track, err := c.GetTrack(context.Background(), id)
	require.Nil(t, track)
	require.ErrorContains(t, err, "GetTrack")
	require.ErrorContains(t, err, "non-ok status")
}
