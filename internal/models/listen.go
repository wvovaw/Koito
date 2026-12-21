package models

import (
	"time"
)

type Listen struct {
	ID    int32       `json:"id"`
	Time  time.Time   `json:"time"`
	Track SimpleTrack `json:"track"`
}
