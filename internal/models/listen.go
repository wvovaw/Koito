package models

import (
	"time"
)

// a Listen is the same thing as a 'scrobble' but i despise the word scrobble so i will not use it
type Listen struct {
	// ID is the local identifier of this listen row. It is stable within a Koito
	// instance and is used to address a single listen, e.g. when deleting it.
	ID    int32       `json:"id"`
	Time  time.Time   `json:"time"`
	Track SimpleTrack `json:"track"`
}
