package application_test

import (
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/lbz"
)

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
	opts := application.ToSubmitListenOpts(payload, time.Now(), separators)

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
	assert.Equal(t, []application.ArtistMbidMap{{Artist: "Mapped Artist", Mbid: mappedArtistID}}, opts.ArtistMbidMappings)
	// Caller-specific fields are left for the caller to fill.
	assert.Zero(t, opts.UserID)
	assert.False(t, opts.IsNowPlaying)
	assert.False(t, opts.SkipSaveListen)
	assert.False(t, opts.SkipCacheImage)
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

	opts := application.ToSubmitListenOpts(payload, time.Now(), nil)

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

	opts := application.ToSubmitListenOpts(payload, time.Now(), nil)

	assert.Empty(t, opts.ArtistMbzIDs)
	assert.Equal(t, uuid.Nil, opts.ReleaseMbzID)
	assert.Equal(t, uuid.Nil, opts.ReleaseGroupMbzID)
	assert.Equal(t, uuid.Nil, opts.RecordingMbzID)
	assert.Equal(t, "Artist", opts.Artist)
	assert.Equal(t, "Track", opts.TrackTitle)
	// An invalid artist UUID is kept as uuid.Nil, matching the existing behavior.
	assert.Equal(t, []application.ArtistMbidMap{{Artist: "Broken", Mbid: uuid.Nil}}, opts.ArtistMbidMappings)
}

func TestToSubmitListenOptsTime(t *testing.T) {
	defaultTime := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	base := lbz.SubmitListenPayload{
		TrackMeta: lbz.TrackMeta{ArtistName: "Artist", TrackName: "Track"},
	}

	opts := application.ToSubmitListenOpts(base, defaultTime, nil)
	assert.True(t, opts.Time.Equal(defaultTime))

	base.ListenedAt = 1749780612
	opts = application.ToSubmitListenOpts(base, defaultTime, nil)
	assert.True(t, opts.Time.Equal(time.Unix(1749780612, 0)))

	// Importer passes time.Unix(0, 0) to keep its zero-timestamp behavior.
	base.ListenedAt = 0
	opts = application.ToSubmitListenOpts(base, time.Unix(0, 0), nil)
	assert.True(t, opts.Time.Equal(time.Unix(0, 0)))
}
