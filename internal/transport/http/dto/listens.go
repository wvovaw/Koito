package dto

import (
	"time"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type Listen struct {
	ID    int32       `json:"id"`
	Time  time.Time   `json:"time"`
	Track SimpleTrack `json:"track"`
}

type ListenActivityItem struct {
	Start   time.Time `json:"start_time"`
	Listens int64     `json:"listens"`
}

type ListenActivityResponse struct {
	Activity []ListenActivityItem `json:"activity"`
	Streak   int                  `json:"streak"`
}

type FirstActivityResponse struct {
	Time time.Time `json:"time"`
}

type NowPlaying struct {
	CurrentlyPlaying bool   `json:"currently_playing"`
	Track            *Track `json:"track,omitempty"`
}

func MapListen(src *models.Listen) Listen {
	if src == nil {
		return Listen{}
	}
	return Listen{
		ID:    src.ID,
		Time:  src.Time,
		Track: MapSimpleTrack(src.Track),
	}
}

func MapPaginatedListens(src *db.PaginatedResponse[*models.Listen]) Paginated[Listen] {
	return MapPaginated(src, MapListen)
}

func MapListenActivityItem(src db.ListenActivityItem) ListenActivityItem {
	return ListenActivityItem{
		Start:   src.Start,
		Listens: src.Listens,
	}
}

func MapListenActivityResponse(src *application.ListenActivityResponse) ListenActivityResponse {
	if src == nil {
		return ListenActivityResponse{Activity: []ListenActivityItem{}}
	}
	return ListenActivityResponse{
		Activity: mapSlice(src.Activity, MapListenActivityItem),
		Streak:   src.Streak,
	}
}

func MapFirstActivity(t time.Time) FirstActivityResponse {
	return FirstActivityResponse{Time: t}
}

func MapNowPlaying(src *models.Track) NowPlaying {
	if src == nil {
		return NowPlaying{CurrentlyPlaying: false}
	}
	track := MapTrack(src)
	return NowPlaying{CurrentlyPlaying: true, Track: &track}
}
