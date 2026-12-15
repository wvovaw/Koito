package models

import "time"

// TrackRedirect maps an incoming scrobble signature to an existing track.
// Matching is done against normalized source fields; the display fields shown
// here are the original values captured when the redirect was created.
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
