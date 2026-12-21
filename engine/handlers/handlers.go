package handlers

import (
	"net/http"

	"github.com/gabehf/koito/internal/transport/http/query"
)

type (
	GetItemsOpts       = query.GetItemsOpts
	Timeframe          = query.Timeframe
	ListenActivityOpts = query.ListenActivityOpts
)

func OptsFromRequest(r *http.Request) (query.GetItemsOpts, error) {
	return query.OptsFromRequest(r)
}

func TimeframeFromRequest(r *http.Request) (query.Timeframe, error) {
	return query.TimeframeFromRequest(r)
}

func timeframeDefaultAllTime(r *http.Request) (query.Timeframe, error) {
	return query.TimeframeDefaultAllTime(r)
}

func optsDefaultAllTime(r *http.Request) (query.GetItemsOpts, error) {
	return query.OptsDefaultAllTime(r)
}

func parseBuckets(r *http.Request) (int, error) {
	return query.ParseBuckets(r)
}

func listenActivityOptsFromRequest(r *http.Request) (query.ListenActivityOpts, error) {
	return query.ListenActivityOptsFromRequest(r)
}
