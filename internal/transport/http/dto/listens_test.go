package dto_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestMapListen(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	got := dto.MapListen(&models.Listen{
		ID:    9,
		Time:  ts,
		Track: models.SimpleTrack{ID: 4, Title: "Track", Artists: []models.SimpleArtist{{ID: 1, Name: "Artist"}}},
	})
	assert.Equal(t, int32(9), got.ID)
	assert.True(t, ts.Equal(got.Time))
	assert.Equal(t, int32(4), got.Track.ID)
	assert.Equal(t, []dto.SimpleArtist{{ID: 1, Name: "Artist"}}, got.Track.Artists)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Equal(t, "2023-11-14T22:13:20Z", raw["time"])
	assert.Contains(t, raw, "track")
}

func TestMapPaginatedListens(t *testing.T) {
	got := dto.MapPaginatedListens(&db.PaginatedResponse[*models.Listen]{
		Items:      []*models.Listen{{ID: 1}},
		TotalCount: 1,
	})
	require.Len(t, got.Items, 1)
	assert.Equal(t, int32(1), got.Items[0].ID)
	assert.NotNil(t, got.Items[0].Track.Artists)

	empty := dto.MapPaginatedListens(&db.PaginatedResponse[*models.Listen]{})
	assert.NotNil(t, empty.Items)
	assert.Empty(t, empty.Items)
}

func TestMapListenActivityResponse(t *testing.T) {
	start := time.Unix(1700000000, 0).UTC()
	got := dto.MapListenActivityResponse(&application.ListenActivityResponse{
		Activity: []db.ListenActivityItem{{Start: start, Listens: 5}},
		Streak:   3,
	})
	require.Len(t, got.Activity, 1)
	assert.True(t, start.Equal(got.Activity[0].Start))
	assert.Equal(t, int64(5), got.Activity[0].Listens)
	assert.Equal(t, 3, got.Streak)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Contains(t, raw["activity"].([]any)[0], "start_time")

	empty := dto.MapListenActivityResponse(&application.ListenActivityResponse{})
	assert.NotNil(t, empty.Activity)
	assert.Empty(t, empty.Activity)

	nilResp := dto.MapListenActivityResponse(nil)
	assert.NotNil(t, nilResp.Activity)
	assert.Empty(t, nilResp.Activity)
}

func TestMapFirstActivity(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	got := dto.MapFirstActivity(ts)
	assert.True(t, ts.Equal(got.Time))

	body, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, `{"time":"2023-11-14T22:13:20Z"}`, string(body))
}

func TestMapNowPlaying(t *testing.T) {
	t.Run("idle omits track", func(t *testing.T) {
		got := dto.MapNowPlaying(nil)
		assert.False(t, got.CurrentlyPlaying)
		assert.Nil(t, got.Track)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `{"currently_playing":false}`, string(body))
	})

	t.Run("playing includes track", func(t *testing.T) {
		got := dto.MapNowPlaying(&models.Track{ID: 8, Title: "Track"})
		assert.True(t, got.CurrentlyPlaying)
		require.NotNil(t, got.Track)
		assert.Equal(t, int32(8), got.Track.ID)
		assert.NotNil(t, got.Track.Artists)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		assert.Equal(t, true, raw["currently_playing"])
		assert.Contains(t, raw, "track")
	})
}
