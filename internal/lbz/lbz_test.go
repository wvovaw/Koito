package lbz_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/lbz"
)

func TestSubmitListenPayloadUnmarshalRealPayload(t *testing.T) {
	const raw = `{"inserted_at": 1749780613.952448, "listened_at": 1749780612, "track_metadata": {"track_name": "Desert", "artist_name": "OurR", "mbid_mapping": {"caa_id": 35501725291, "artists": [{"artist_mbid": "4b00640f-3be6-43f8-9b34-ff81bd89320a", "join_phrase": "", "artist_credit_name": "OurR"}], "artist_mbids": ["4b00640f-3be6-43f8-9b34-ff81bd89320a"], "release_mbid": "20d0530f-2176-447f-abf4-a9307f7d1c3f", "recording_mbid": "08e8f55b-f1a4-46b8-b2d1-fab4c592165c", "recording_name": "Desert", "caa_release_mbid": "20d0530f-2176-447f-abf4-a9307f7d1c3f"}, "release_name": "Desert", "recording_msid": "7ae12054-b489-41c7-9367-f53893a1990d", "additional_info": {"duration_ms": 245000, "artist_mbids": ["4b00640f-3be6-43f8-9b34-ff81bd89320a"], "release_mbid": "20d0530f-2176-447f-abf4-a9307f7d1c3f", "recording_mbid": "08e8f55b-f1a4-46b8-b2d1-fab4c592165c", "submission_client": "listenbrainz web", "release_group_mbid": "05446eff-76e8-4d80-b92e-2d0c575e8a87"}}}`

	var payload lbz.SubmitListenPayload
	require.NoError(t, json.Unmarshal([]byte(raw), &payload))

	assert.EqualValues(t, 1749780612, payload.ListenedAt)
	assert.Equal(t, "OurR", payload.TrackMeta.ArtistName)
	assert.Equal(t, "Desert", payload.TrackMeta.TrackName)
	assert.Equal(t, "Desert", payload.TrackMeta.ReleaseName)
	assert.Equal(t, "listenbrainz web", payload.TrackMeta.AdditionalInfo.SubmissionClient)
	assert.EqualValues(t, 245000, payload.TrackMeta.AdditionalInfo.DurationMs)
	assert.Equal(t, []string{"4b00640f-3be6-43f8-9b34-ff81bd89320a"}, payload.TrackMeta.AdditionalInfo.ArtistMBIDs)
	require.Len(t, payload.TrackMeta.MBIDMapping.Artists, 1)
	assert.Equal(t, "OurR", payload.TrackMeta.MBIDMapping.Artists[0].ArtistName)

	var req lbz.SubmitListenRequest
	require.NoError(t, json.Unmarshal([]byte(`{"listen_type":"playing_now","payload":[`+raw+`]}`), &req))
	assert.Equal(t, lbz.ListenTypePlayingNow, req.ListenType)
	require.Len(t, req.Payload, 1)
	assert.Equal(t, "Desert", req.Payload[0].TrackMeta.TrackName)
}
