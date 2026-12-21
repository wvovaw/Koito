package dto

import "github.com/gabehf/koito/internal/db"

type Ranked[T any] struct {
	Item T     `json:"item"`
	Rank int64 `json:"rank"`
}

type Paginated[T any] struct {
	Items        []T   `json:"items"`
	TotalCount   int64 `json:"total_record_count"`
	ItemsPerPage int32 `json:"items_per_page"`
	HasNextPage  bool  `json:"has_next_page"`
	CurrentPage  int32 `json:"current_page"`
}

func MapRanked[T any, D any](src db.RankedItem[T], mapItem func(T) D) Ranked[D] {
	return Ranked[D]{Item: mapItem(src.Item), Rank: src.Rank}
}

func MapPaginated[T any, D any](src *db.PaginatedResponse[T], mapItem func(T) D) Paginated[D] {
	if src == nil {
		return Paginated[D]{Items: []D{}}
	}
	items := make([]D, 0, len(src.Items))
	for _, item := range src.Items {
		items = append(items, mapItem(item))
	}
	return Paginated[D]{
		Items:        items,
		TotalCount:   src.TotalCount,
		ItemsPerPage: src.ItemsPerPage,
		HasNextPage:  src.HasNextPage,
		CurrentPage:  src.CurrentPage,
	}
}

func mapSlice[T any, D any](src []T, mapItem func(T) D) []D {
	out := make([]D, 0, len(src))
	for _, item := range src {
		out = append(out, mapItem(item))
	}
	return out
}

func mapRankedSlice[T any, D any](src []db.RankedItem[T], mapItem func(T) D) []Ranked[D] {
	out := make([]Ranked[D], 0, len(src))
	for _, item := range src {
		out = append(out, MapRanked(item, mapItem))
	}
	return out
}

func mapPaginatedRanked[T any, D any](src *db.PaginatedResponse[db.RankedItem[T]], mapItem func(T) D) Paginated[Ranked[D]] {
	return MapPaginated(src, func(item db.RankedItem[T]) Ranked[D] {
		return MapRanked(item, mapItem)
	})
}
