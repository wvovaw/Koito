// Package lbz contains ListenBrainz submission DTOs and payload mapping.
package lbz

type ListenType string

const (
	ListenTypeSingle     ListenType = "single"
	ListenTypePlayingNow ListenType = "playing_now"
	ListenTypeImport     ListenType = "import"
)

type SubmitListenRequest struct {
	ListenType ListenType            `json:"listen_type,omitempty"`
	Payload    []SubmitListenPayload `json:"payload,omitempty"`
}

type SubmitListenPayload struct {
	ListenedAt int64     `json:"listened_at,omitempty"`
	TrackMeta  TrackMeta `json:"track_metadata"`
}

type TrackMeta struct {
	ArtistName     string         `json:"artist_name"` // required
	TrackName      string         `json:"track_name"`  // required
	ReleaseName    string         `json:"release_name,omitempty"`
	MBIDMapping    MBIDMapping    `json:"mbid_mapping"`
	AdditionalInfo AdditionalInfo `json:"additional_info,omitempty"`
}

type Artist struct {
	ArtistMBID string `json:"artist_mbid"`
	ArtistName string `json:"artist_credit_name"`
}

type MBIDMapping struct {
	ReleaseMBID   string   `json:"release_mbid"`
	RecordingMBID string   `json:"recording_mbid"`
	ArtistMBIDs   []string `json:"artist_mbids"`
	Artists       []Artist `json:"artists"`
}

type AdditionalInfo struct {
	MediaPlayer             string   `json:"media_player,omitempty"`
	SubmissionClient        string   `json:"submission_client,omitempty"`
	SubmissionClientVersion string   `json:"submission_client_version,omitempty"`
	ReleaseMBID             string   `json:"release_mbid,omitempty"`
	ReleaseGroupMBID        string   `json:"release_group_mbid,omitempty"`
	ArtistMBIDs             []string `json:"artist_mbids,omitempty"`
	ArtistNames             []string `json:"artist_names,omitempty"`
	RecordingMBID           string   `json:"recording_mbid,omitempty"`
	DurationMs              int32    `json:"duration_ms,omitempty"`
	Duration                int32    `json:"duration,omitempty"`
	Tags                    []string `json:"tags,omitempty"`
	AlbumArtist             string   `json:"albumartist,omitempty"`
}
