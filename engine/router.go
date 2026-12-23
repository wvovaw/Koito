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
	app := buildApplication(applicationOptions{
		store:         deps.Store,
		mbzc:          deps.MusicBrainz,
		imageProvider: deps.ImageProvider,
		imageCache:    deps.ImageCache,
		cache:         deps.Cache,
		clock:         deps.Clock,
	})
	mux := chi.NewRouter()
	bindRoutes(mux, ready, app)
	return mux
}
