package engine_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestIntegrationStats(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/stats?period=all_time&tz=UTC", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	stats := decodeResponse[dto.StatsResponse](t, rec)
	assert.EqualValues(t, 3, stats.ListenCount)
	assert.EqualValues(t, 3, stats.TrackCount)
	assert.EqualValues(t, 3, stats.AlbumCount)
	assert.EqualValues(t, 3, stats.ArtistCount)
	assert.EqualValues(t, 11, stats.MinutesListened)
	assert.EqualValues(t, 1, stats.AlbumsPerArtist)
	assert.EqualValues(t, 1, stats.TracksPerArtist)
	assert.EqualValues(t, 3, stats.AvgDailyPlays)
	assert.EqualValues(t, 1, stats.LongestStreak)
	assert.EqualValues(t, 1, stats.DaysActive)
}

func TestIntegrationListenActivity(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/listen-activity?year=2024&month=1&step=day&tz=UTC", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	activity := decodeResponse[dto.ListenActivityResponse](t, rec)
	require.Len(t, activity.Activity, 31)
	assert.Equal(t, 0, activity.Streak)

	var total int64
	var jan10 int64
	for _, item := range activity.Activity {
		total += item.Listens
		if item.Start.Equal(time.Date(2024, time.January, 10, 0, 0, 0, 0, time.UTC)) {
			jan10 = item.Listens
		}
	}
	assert.EqualValues(t, 3, total)
	assert.EqualValues(t, 3, jan10)
}

func TestIntegrationFirstActivityAndSummary(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/first-activity", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	first := decodeResponse[dto.FirstActivityResponse](t, rec)
	assert.True(t, first.Time.Equal(time.Unix(fixtureListenA.listenedAt, 0).UTC()))

	rec = env.do(http.MethodGet, "/apis/web/v1/summary?year=2024&tz=UTC", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	summary := decodeResponse[dto.Summary](t, rec)
	assert.Equal(t, 3, summary.Plays)
	assert.Equal(t, 11, summary.MinutesListened)
	assert.Equal(t, 3, summary.UniqueTracks)
	assert.Equal(t, 3, summary.UniqueAlbums)
	assert.Equal(t, 3, summary.UniqueArtists)
	assert.Equal(t, 3, summary.NewTracks)
	assert.Equal(t, 3, summary.NewAlbums)
	assert.Equal(t, 3, summary.NewArtists)
	require.Len(t, summary.TopArtists, 3)
	require.Len(t, summary.TopAlbums, 3)
	require.Len(t, summary.TopTracks, 3)
}

func TestIntegrationExportAndPurge(t *testing.T) {
	exportTime := time.Date(2025, time.February, 3, 4, 5, 6, 0, time.UTC)
	env := newIntegrationEnvWithClock(t, fixedClock{now: exportTime})
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/export", "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="koito_export.json"`, rec.Header().Get("Content-Disposition"))

	exported := decodeResponse[application.KoitoExport](t, rec)
	assert.Equal(t, "1", exported.Version)
	assert.True(t, exported.ExportedAt.Equal(exportTime))
	assert.Equal(t, integrationUsername, exported.User)
	require.Len(t, exported.Listens, 3)
	for _, listen := range exported.Listens {
		assert.Equal(t, "navidrome", listen.Client)
	}

	rec = env.do(http.MethodDelete, "/apis/web/v1/data", "")
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())

	rec = env.do(http.MethodGet, "/apis/web/v1/listens?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	listens := decodeResponse[dto.Paginated[dto.Listen]](t, rec)
	assert.Empty(t, listens.Items)

	rec = env.do(http.MethodGet, "/apis/web/v1/track/1", "")
	require.Equal(t, http.StatusNotFound, rec.Code)
	rec = env.do(http.MethodGet, "/apis/web/v1/artist/1", "")
	require.Equal(t, http.StatusNotFound, rec.Code)
	rec = env.do(http.MethodGet, "/apis/web/v1/user", "")
	require.Equal(t, http.StatusOK, rec.Code)
	user := decodeResponse[dto.User](t, rec)
	assert.Equal(t, integrationUsername, user.Username)
}
