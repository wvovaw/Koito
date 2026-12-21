package engine_test

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestIntegrationManualListen(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	unix := integrationBaseTime.Add(time.Hour).Unix()
	rec := env.do(http.MethodPost, "/apis/web/v1/listens", `{"track_id":1,"unix":`+strconv.FormatInt(unix, 10)+`}`)
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

	count, err := env.store.Count(`SELECT COUNT(*) FROM listens WHERE track_id = $1`, 1)
	require.NoError(t, err)
	assert.EqualValues(t, 2, count)

	future := time.Now().Add(24 * time.Hour).Unix()
	rec = env.do(http.MethodPost, "/apis/web/v1/listens", `{"track_id":1,"unix":`+strconv.FormatInt(future, 10)+`}`)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestIntegrationDeleteListen(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenBodies(lbzBody(t, lbz.ListenTypeSingle, fixtureListenB))

	rec := env.do(http.MethodGet, "/apis/web/v1/listens?period=all_time", "")
	require.Equal(t, http.StatusOK, rec.Code)
	listens := decodeResponse[dto.Paginated[dto.Listen]](t, rec)
	require.Len(t, listens.Items, 1)
	require.Greater(t, listens.Items[0].ID, int32(0))
	listenID := strconv.Itoa(int(listens.Items[0].ID))

	rec = env.do(http.MethodDelete, "/apis/web/v1/listens/"+listenID, "")
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	rec = env.do(http.MethodDelete, "/apis/web/v1/listens/"+listenID, "")
	require.Equal(t, http.StatusNotFound, rec.Code)

	env.submitListenBodies(lbzBody(t, lbz.ListenTypeSingle, fixtureListenB))

	rec = env.do(
		http.MethodDelete,
		"/apis/web/v1/listens?track_id=1&unix="+strconv.FormatInt(fixtureListenB.listenedAt, 10),
		"",
	)
	require.Equal(t, http.StatusNoContent, rec.Code, "body: %s", rec.Body.String())
	rec = env.do(
		http.MethodDelete,
		"/apis/web/v1/listens?track_id=1&unix="+strconv.FormatInt(fixtureListenB.listenedAt, 10),
		"",
	)
	require.Equal(t, http.StatusNotFound, rec.Code)

	rec = env.do(http.MethodGet, "/apis/web/v1/track/1", "")
	require.Equal(t, http.StatusOK, rec.Code)
	track := decodeResponse[dto.Track](t, rec)
	assert.EqualValues(t, 0, track.ListenCount)
}

func TestIntegrationNowPlaying(t *testing.T) {
	env := newIntegrationEnv(t)
	env.submitListenFixtures()

	rec := env.do(http.MethodGet, "/apis/web/v1/now-playing", "")
	require.Equal(t, http.StatusOK, rec.Code)
	result := decodeResponse[dto.NowPlaying](t, rec)
	require.False(t, result.CurrentlyPlaying)
	require.Nil(t, result.Track)

	playingNow := fixtureListenA
	playingNow.listenedAt = 0
	env.submitListenBodies(lbzBody(t, lbz.ListenTypePlayingNow, playingNow))

	rec = env.do(http.MethodGet, "/apis/web/v1/now-playing", "")
	require.Equal(t, http.StatusOK, rec.Code)
	result = decodeResponse[dto.NowPlaying](t, rec)
	require.True(t, result.CurrentlyPlaying)
	require.NotNil(t, result.Track)
	require.Equal(t, "花の塔", result.Track.Title)
}
