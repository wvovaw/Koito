package models

import "time"

type TrackRedirect struct {
	ID            int32     `json:"id"`
	SourceArtist  string    `json:"source_artist"`
	SourceTitle   string    `json:"source_title"`
	SourceAlbum   string    `json:"source_album,omitempty"`
	TargetTrackID int32     `json:"target_track_id"`
	TargetTitle   string    `json:"target_title"`
	TargetArtist  string    `json:"target_artist"`
	TargetImage   ImageList `json:"target_image"`
	Origin        string    `json:"origin"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
}
