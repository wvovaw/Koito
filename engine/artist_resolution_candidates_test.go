package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

type countingMBZCaller struct {
	mbz.MbzErrorCaller
	calls atomic.Int64
}

func (c *countingMBZCaller) GetArtist(context.Context, uuid.UUID) (*mbz.MusicBrainzArtist, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func (c *countingMBZCaller) SearchArtists(context.Context, string) ([]*mbz.MusicBrainzArtist, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func (c *countingMBZCaller) GetReleaseTitles(context.Context, uuid.UUID) ([]string, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func (c *countingMBZCaller) GetTrack(context.Context, uuid.UUID) (*mbz.MusicBrainzTrack, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func (c *countingMBZCaller) GetReleaseGroup(context.Context, uuid.UUID) (*mbz.MusicBrainzReleaseGroup, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func (c *countingMBZCaller) GetRelease(context.Context, uuid.UUID) (*mbz.MusicBrainzRelease, error) {
	c.calls.Add(1)
	return nil, errors.New("mbz must not be called")
}

func TestArtistResolutionCandidatesEndpointDoesNotCallMusicBrainz(t *testing.T) {
	store, err := sqlite.NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { store.Close(context.Background()) })

	cache := memkv.NewStore(10 * time.Minute)
	t.Cleanup(cache.Close)
	mbzCaller := &countingMBZCaller{}
	app := buildApplication(applicationOptions{
		store:         store,
		mbzc:          mbzCaller,
		imageProvider: &images.MockFinder{},
		imageCache:    imagecache.New(t.TempDir()),
		cache:         cache,
	})
	r := chi.NewRouter()
	bindRoutes(r, &atomic.Bool{}, app)

	ctx := context.Background()
	artist, err := store.SaveArtist(ctx, db.SaveArtistOpts{Name: "Motorama"})
	require.NoError(t, err)
	mbid := uuid.MustParse("c7bee23e-f9bb-4dee-b1e3-5d49f81cde11")
	require.NoError(t, store.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: artist.ID,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{{
				MbzID:          mbid,
				Name:           "Motorama",
				Disambiguation: "Russian band",
				Country:        "RU",
				Area:           "Russia",
				Type:           "Group",
				BeginDate:      "2006",
				Score:          100,
			}},
			FetchedAt: time.Unix(1760000000, 0).UTC(),
		},
	}))

	rec := doRouteRequest(r, http.MethodGet, fmt.Sprintf("/apis/web/v1/artist/%d/resolution-candidates", artist.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var resp dto.ArtistResolutionCandidatesResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.NotNil(t, resp.FetchedAt)
	assert.Equal(t, int64(1760000000), *resp.FetchedAt)
	require.Len(t, resp.Candidates, 1)
	assert.Equal(t, mbid, resp.Candidates[0].MbzID)
	assert.Equal(t, "Motorama", resp.Candidates[0].Name)

	rec = doRouteRequest(r, http.MethodGet, "/apis/web/v1/artist/999999/resolution-candidates", "")
	require.Equal(t, http.StatusNotFound, rec.Code)

	assert.Zero(t, mbzCaller.calls.Load())
}
