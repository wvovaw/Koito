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

// RouterDeps holds the dependencies for assembling the HTTP API without
// starting a listener or background tasks. Optional fields fall back to
// defaults; callers own the lifetimes of Store, ImageCache and Cache.
type RouterDeps struct {
	Store         ApplicationStore
	MusicBrainz   mbz.MusicBrainzCaller
	ImageProvider images.Provider
	ImageCache    *imagecache.Cache
	Cache         *memkv.InMemoryStore
	Ready         *atomic.Bool
	Clock         ports.Clock
}

// NewRouter builds the application graph and routes without starting an HTTP
// server, background jobs or touching the network.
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
