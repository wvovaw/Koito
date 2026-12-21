package engine

import (
	"net/http"
	"sync/atomic"

	"github.com/go-chi/chi/v5"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
)

type RouterDeps struct {
	Store         ApplicationStore
	MusicBrainz   mbz.MusicBrainzCaller
	ImageProvider images.Provider
	ImageCache    *imagecache.Cache
	Cache         *memkv.InMemoryStore
	Ready         *atomic.Bool
	Clock         ports.Clock
}

func NewRouter(deps RouterDeps) http.Handler {
	ready := deps.Ready
	if ready == nil {
		ready = &atomic.Bool{}
		ready.Store(true)
	}
	app := buildApplicationWithClock(
		deps.Store,
		deps.MusicBrainz,
		deps.ImageProvider,
		deps.ImageCache,
		deps.Cache,
		deps.Clock,
	)
	mux := chi.NewRouter()
	bindRoutes(mux, ready, app)
	return mux
}
