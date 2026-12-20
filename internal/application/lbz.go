package application

import (
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/utils"
)

// ToSubmitListenOpts maps a ListenBrainz payload to SubmitListenOpts.
// Fields supplied by the caller (UserID, IsNowPlaying, SkipSaveListen,
// SkipCacheImage) are left unset. A zero ListenedAt uses defaultTime.
func ToSubmitListenOpts(payload lbz.SubmitListenPayload, defaultTime time.Time, artistSeparators []*regexp.Regexp) SubmitListenOpts {
	artistMbzIDs, _ := utils.ParseUUIDSlice(payload.TrackMeta.AdditionalInfo.ArtistMBIDs)
	if len(artistMbzIDs) < 1 {
		artistMbzIDs, _ = utils.ParseUUIDSlice(payload.TrackMeta.MBIDMapping.ArtistMBIDs)
	}
	rgMbzID, err := uuid.Parse(payload.TrackMeta.AdditionalInfo.ReleaseGroupMBID)
	if err != nil {
		rgMbzID = uuid.Nil
	}
	releaseMbzID, err := uuid.Parse(payload.TrackMeta.AdditionalInfo.ReleaseMBID)
	if err != nil {
		releaseMbzID, err = uuid.Parse(payload.TrackMeta.MBIDMapping.ReleaseMBID)
		if err != nil {
			releaseMbzID = uuid.Nil
		}
	}
	recordingMbzID, err := uuid.Parse(payload.TrackMeta.AdditionalInfo.RecordingMBID)
	if err != nil {
		recordingMbzID, err = uuid.Parse(payload.TrackMeta.MBIDMapping.RecordingMBID)
		if err != nil {
			recordingMbzID = uuid.Nil
		}
	}

	var client string
	if payload.TrackMeta.AdditionalInfo.MediaPlayer != "" {
		client = payload.TrackMeta.AdditionalInfo.MediaPlayer
	} else if payload.TrackMeta.AdditionalInfo.SubmissionClient != "" {
		client = payload.TrackMeta.AdditionalInfo.SubmissionClient
	}

	var duration int32
	if payload.TrackMeta.AdditionalInfo.Duration != 0 {
		duration = payload.TrackMeta.AdditionalInfo.Duration
	} else if payload.TrackMeta.AdditionalInfo.DurationMs != 0 {
		duration = payload.TrackMeta.AdditionalInfo.DurationMs / 1000
	}

	var artistMbidMap []ArtistMbidMap
	for _, a := range payload.TrackMeta.MBIDMapping.Artists {
		if a.ArtistMBID == "" || a.ArtistName == "" {
			continue
		}
		mbid, _ := uuid.Parse(a.ArtistMBID)
		artistMbidMap = append(artistMbidMap, ArtistMbidMap{Artist: a.ArtistName, Mbid: mbid})
	}

	listenedAt := defaultTime
	if payload.ListenedAt != 0 {
		listenedAt = time.Unix(payload.ListenedAt, 0)
	}

	return SubmitListenOpts{
		ArtistNames:        payload.TrackMeta.AdditionalInfo.ArtistNames,
		Artist:             payload.TrackMeta.ArtistName,
		ArtistMbzIDs:       artistMbzIDs,
		TrackTitle:         payload.TrackMeta.TrackName,
		RecordingMbzID:     recordingMbzID,
		ReleaseTitle:       payload.TrackMeta.ReleaseName,
		ReleaseMbzID:       releaseMbzID,
		ReleaseGroupMbzID:  rgMbzID,
		ArtistMbidMappings: artistMbidMap,
		Duration:           duration,
		Time:               listenedAt,
		Client:             client,
		ArtistSeparators:   artistSeparators,
	}
}
