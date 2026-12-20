package lbz_test

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/catalog"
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

func TestToSubmitListenOptsPrefersAdditionalInfo(t *testing.T) {
	artistID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	mappingArtistID := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	releaseGroupID := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	releaseID := uuid.MustParse("00000000-0000-0000-0000-000000000004")
	mappingReleaseID := uuid.MustParse("00000000-0000-0000-0000-000000000005")
	recordingID := uuid.MustParse("00000000-0000-0000-0000-000000000006")
	mappingRecordingID := uuid.MustParse("00000000-0000-0000-0000-000000000007")
	mappedArtistID := uuid.MustParse("00000000-0000-0000-0000-000000000008")

	payload := lbz.SubmitListenPayload{
		ListenedAt: 1700000000,
		TrackMeta: lbz.TrackMeta{
			ArtistName:  "Artist",
			TrackName:   "Track",
			ReleaseName: "Release",
			MBIDMapping: lbz.MBIDMapping{
				ReleaseMBID:   mappingReleaseID.String(),
				RecordingMBID: mappingRecordingID.String(),
				ArtistMBIDs:   []string{mappingArtistID.String()},
				Artists: []lbz.Artist{
					{ArtistMBID: mappedArtistID.String(), ArtistName: "Mapped Artist"},
					{ArtistMBID: "", ArtistName: "Skipped Empty MBID"},
					{ArtistMBID: mappedArtistID.String(), ArtistName: ""},
				},
			},
			AdditionalInfo: lbz.AdditionalInfo{
				ArtistNames:      []string{"Artist", "Featured"},
				ArtistMBIDs:      []string{artistID.String()},
				ReleaseGroupMBID: releaseGroupID.String(),
				ReleaseMBID:      releaseID.String(),
				RecordingMBID:    recordingID.String(),
				MediaPlayer:      "mp",
				SubmissionClient: "sc",
				Duration:         180,
				DurationMs:       999000,
			},
		},
	}

	separators := []*regexp.Regexp{regexp.MustCompile(`\s*//\s*`)}
	opts := lbz.ToSubmitListenOpts(context.Background(), payload, time.Now(), separators)

	assert.Equal(t, separators, opts.ArtistSeparators)
	assert.Equal(t, []string{"Artist", "Featured"}, opts.ArtistNames)
	assert.Equal(t, "Artist", opts.Artist)
	assert.Equal(t, []uuid.UUID{artistID}, opts.ArtistMbzIDs)
	assert.Equal(t, "Track", opts.TrackTitle)
	assert.Equal(t, "Release", opts.ReleaseTitle)
	assert.Equal(t, releaseID, opts.ReleaseMbzID)
	assert.Equal(t, releaseGroupID, opts.ReleaseGroupMbzID)
	assert.Equal(t, recordingID, opts.RecordingMbzID)
	assert.Equal(t, "mp", opts.Client)
	assert.EqualValues(t, 180, opts.Duration)
	assert.Equal(t, time.Unix(1700000000, 0), opts.Time)
	assert.Equal(t, []catalog.ArtistMbidMap{{Artist: "Mapped Artist", Mbid: mappedArtistID}}, opts.ArtistMbidMappings)
	// Caller-specific fields are left for the caller to fill.
	assert.Zero(t, opts.UserID)
	assert.False(t, opts.IsNowPlaying)
	assert.False(t, opts.SkipSaveListen)
	assert.False(t, opts.SkipCacheImage)
	assert.Nil(t, opts.MbzCaller)
}

func TestToSubmitListenOptsFallsBackToMBIDMapping(t *testing.T) {
	mappingArtistID := uuid.MustParse("00000000-0000-0000-0000-000000000011")
	mappingReleaseID := uuid.MustParse("00000000-0000-0000-0000-000000000012")
	mappingRecordingID := uuid.MustParse("00000000-0000-0000-0000-000000000013")

	payload := lbz.SubmitListenPayload{
		TrackMeta: lbz.TrackMeta{
			ArtistName: "Artist",
			TrackName:  "Track",
			MBIDMapping: lbz.MBIDMapping{
				ReleaseMBID:   mappingReleaseID.String(),
				RecordingMBID: mappingRecordingID.String(),
				ArtistMBIDs:   []string{mappingArtistID.String()},
			},
			AdditionalInfo: lbz.AdditionalInfo{
				ArtistMBIDs:      []string{"not-a-uuid"},
				ReleaseMBID:      "not-a-uuid",
				ReleaseGroupMBID: "not-a-uuid",
				RecordingMBID:    "not-a-uuid",
				SubmissionClient: "sc",
				MediaPlayer:      "",
				DurationMs:       199999,
			},
		},
	}

	opts := lbz.ToSubmitListenOpts(context.Background(), payload, time.Now(), nil)

	assert.Equal(t, []uuid.UUID{mappingArtistID}, opts.ArtistMbzIDs)
	assert.Equal(t, mappingReleaseID, opts.ReleaseMbzID)
	assert.Equal(t, mappingRecordingID, opts.RecordingMbzID)
	assert.Equal(t, uuid.Nil, opts.ReleaseGroupMbzID)
	assert.Equal(t, "sc", opts.Client)
	assert.EqualValues(t, 199, opts.Duration)
	assert.Nil(t, opts.ArtistMbidMappings)
}

func TestToSubmitListenOptsInvalidUUIDsAndArtistMappings(t *testing.T) {
	payload := lbz.SubmitListenPayload{
		TrackMeta: lbz.TrackMeta{
			ArtistName: "Artist",
			TrackName:  "Track",
			MBIDMapping: lbz.MBIDMapping{
				ReleaseMBID:   "not-a-uuid",
				RecordingMBID: "not-a-uuid",
				ArtistMBIDs:   []string{"not-a-uuid"},
				Artists: []lbz.Artist{
					{ArtistMBID: "not-a-uuid", ArtistName: "Broken"},
				},
			},
			AdditionalInfo: lbz.AdditionalInfo{
				ReleaseMBID:      "not-a-uuid",
				ReleaseGroupMBID: "not-a-uuid",
				RecordingMBID:    "not-a-uuid",
			},
		},
	}

	opts := lbz.ToSubmitListenOpts(context.Background(), payload, time.Now(), nil)

	assert.Empty(t, opts.ArtistMbzIDs)
	assert.Equal(t, uuid.Nil, opts.ReleaseMbzID)
	assert.Equal(t, uuid.Nil, opts.ReleaseGroupMbzID)
	assert.Equal(t, uuid.Nil, opts.RecordingMbzID)
	assert.Equal(t, "Artist", opts.Artist)
	assert.Equal(t, "Track", opts.TrackTitle)
	// An invalid artist UUID is kept as uuid.Nil, matching the existing behavior.
	assert.Equal(t, []catalog.ArtistMbidMap{{Artist: "Broken", Mbid: uuid.Nil}}, opts.ArtistMbidMappings)
}

func TestToSubmitListenOptsTime(t *testing.T) {
	defaultTime := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	base := lbz.SubmitListenPayload{
		TrackMeta: lbz.TrackMeta{ArtistName: "Artist", TrackName: "Track"},
	}

	opts := lbz.ToSubmitListenOpts(context.Background(), base, defaultTime, nil)
	assert.True(t, opts.Time.Equal(defaultTime))

	base.ListenedAt = 1749780612
	opts = lbz.ToSubmitListenOpts(context.Background(), base, defaultTime, nil)
	assert.True(t, opts.Time.Equal(time.Unix(1749780612, 0)))

	// Importer passes time.Unix(0, 0) to keep its zero-timestamp behavior.
	base.ListenedAt = 0
	opts = lbz.ToSubmitListenOpts(context.Background(), base, time.Unix(0, 0), nil)
	assert.True(t, opts.Time.Equal(time.Unix(0, 0)))
}
