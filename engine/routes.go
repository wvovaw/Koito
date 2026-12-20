package engine

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"

	"github.com/gabehf/koito/engine/handlers"
	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/images"
	mbz "github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/utils"
)

// The React client is built by the pnpm workspace in apps/web and served
// relative to the working directory, so these have to match apps/web.
const (
	webDir       = "apps/web"
	webBuildDir  = webDir + "/build/client"
	webPublicDir = webDir + "/public"
)

func bindRoutes(
	r *chi.Mux,
	ready *atomic.Bool,
	db db.DB,
	mbz mbz.MusicBrainzCaller,
	imageCache *imagecache.Cache,
	imageProvider images.Provider,
	cache *memkv.InMemoryStore,
	backfillState *catalog.ArtistCountryBackfillState,
	app *application.App,
) {
	r.Use(chimiddleware.GetHead)

	r.With(chimiddleware.RequestSize(5<<20)).
		Get("/image/{image_id}/{filename}", handlers.ImageHandler(db, imageCache))

	r.Route("/apis/web/v1", func(r chi.Router) {
		if origins := cfg.AllowedOrigins(); len(origins) != 0 && origins[0] != "" {
			r.Use(cors.Handler(webCORSOptions(origins)))
		}

		r.Get("/config", handlers.GetCfgHandler())

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(db, middleware.AuthModeLoginGate))
			r.Get("/artist/{id}", handlers.GetArtistHandler(db))                  // done
			r.Get("/artist/{id}/aliases", handlers.GetArtistAliasesHandler(db))   // done
			r.Get("/artist/{id}/interest", handlers.GetArtistInterestHandler(db)) // done

			r.Get("/album/{id}", handlers.GetAlbumHandler(db))                   // done
			r.Get("/album/{id}/artists", handlers.GetArtistsForAlbumHandler(db)) // done
			r.Get("/album/{id}/aliases", handlers.GetAlbumAliasesHandler(db))    // done
			r.Get("/album/{id}/interest", handlers.GetAlbumInterestHandler(db))  // done

			r.Get("/track/{id}", handlers.GetTrackHandler(db))                   // done
			r.Get("/track/{id}/artists", handlers.GetArtistsForTrackHandler(db)) // done
			r.Get("/track/{id}/aliases", handlers.GetTrackAliasesHandler(db))    // done
			r.Get("/track/{id}/interest", handlers.GetTrackInterestHandler(db))  // done

			r.Get("/top/tracks", handlers.GetTopTracksHandler(db))
			r.Get("/top/albums", handlers.GetTopAlbumsHandler(db))
			r.Get("/top/artists", handlers.GetTopArtistsHandler(db))
			r.Get("/artist-countries", handlers.GetArtistCountryCountsHandler(db, backfillState))
			r.Get("/artist-countries/{country}/artists", handlers.GetArtistsByCountryHandler(db))

			r.Get("/listens", handlers.GetListensHandler(db))
			r.Get("/redirects", handlers.GetTrackRedirectsHandler(db))
			r.Get("/listen-activity", handlers.GetListenActivityHandler(db))
			r.Get("/first-activity", handlers.FirstActivityHandler(db))
			r.Get("/now-playing", handlers.NowPlayingHandler(db, cache))
			r.Get("/stats", handlers.StatsHandler(db, cache))
			r.Get("/search", handlers.SearchHandler(db))
			r.Get("/summary", handlers.SummaryHandler(db))
		})
		r.Post("/logout", handlers.LogoutHandler(db))
		if !cfg.RateLimitDisabled() {
			r.With(httprate.Limit(
				10,
				time.Minute,
				httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
					utils.WriteError(w, "too many requests", http.StatusTooManyRequests)
				}),
			)).Post("/login", handlers.LoginHandler(db))
		} else {
			r.Post("/login", handlers.LoginHandler(db))
		}

		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			if !ready.Load() {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		})

		r.Group(func(r chi.Router) {
			r.Use(middleware.Authenticate(db, middleware.AuthModeSessionOrAPIKey))

			r.Delete("/artist/{id}", handlers.DeleteArtistHandler(db, cache))
			r.Delete("/artist/{id}/aliases", handlers.DeleteArtistAliasHandler(db))
			r.Post("/artist/{id}/merge", handlers.MergeArtistsHandler(db, cache))
			r.Post("/artist/{id}/aliases", handlers.CreateArtistAliasHandler(db))
			r.Patch("/artist/{id}", handlers.UpdateArtistHandler(db))
			r.Patch("/artist/{id}/image", handlers.ReplaceArtistImageHandler(db, imageCache))
			r.Patch("/artist/{id}/aliases/primary", handlers.SetPrimaryArtistAliasHandler(db))

			r.Delete("/album/{id}", handlers.DeleteAlbumHandler(db, cache))
			r.Delete("/album/{id}/aliases", handlers.DeleteAlbumAliasHandler(db))
			r.Post("/album/{id}/merge", handlers.MergeAlbumsHandler(db, cache))
			r.Post("/album/{id}/aliases", handlers.CreateAlbumAliasHandler(db))
			r.Patch("/album/{id}", handlers.UpdateAlbumHandler(db))
			r.Patch("/album/{id}/image", handlers.ReplaceAlbumImageHandler(db, imageCache))
			r.Patch("/album/{id}/aliases/primary", handlers.SetPrimaryAlbumAliasHandler(db))
			r.Patch("/album/{id}/artists/{artist_id}", handlers.SetPrimaryAlbumArtistHandler(db))

			r.Delete("/track/{id}", handlers.DeleteTrackHandler(db, cache))
			r.Delete("/track/{id}/aliases", handlers.DeleteTrackAliasHandler(db))
			r.Delete("/track/{id}/artists/{artist_id}", handlers.DeleteTrackArtistHandler(db))
			r.Post("/track/{id}/merge", handlers.MergeTracksHandler(db, cache))
			r.Post("/track/{id}/aliases", handlers.CreateTrackAliasHandler(db))
			r.Post("/track/{id}/artists", handlers.AddTrackArtistsHandler(db))
			r.Patch("/track/{id}", handlers.UpdateTrackHandler(db))
			r.Patch("/track/{id}/aliases/primary", handlers.SetPrimaryTrackAliasHandler(db))
			r.Patch("/track/{id}/artists/{artist_id}", handlers.SetPrimaryTrackArtistHandler(db))

			r.Post("/listens", handlers.SubmitListenWithIDHandler(db, cache))
			r.Patch("/redirects/{id}", handlers.UpdateTrackRedirectHandler(db))
			r.Delete("/redirects/{id}", handlers.DeleteTrackRedirectHandler(db))
			r.Delete("/listens/{id}", handlers.DeleteListenByIDHandler(db, cache))
			// Deprecated: addressed by track id and timestamp; kept for older clients.
			r.Delete("/listens", handlers.DeleteListenHandler(db, cache))

			r.Get("/user/apikeys", handlers.GetApiKeysHandler(db))
			r.Post("/user/apikeys", handlers.GenerateApiKeyHandler(db))
			r.Patch("/user/apikeys/{id}", handlers.UpdateApiKeyLabelHandler(db))
			r.Delete("/user/apikeys/{id}", handlers.DeleteApiKeyHandler(db))

			r.Get("/user", handlers.MeHandler())
			r.Patch("/user", handlers.UpdateUserHandler(db))

			r.Get("/export", handlers.ExportHandler(db))
			r.Delete("/data", handlers.PurgeAllDataHandler(db, cache))
		})
	})

	r.Route("/apis/listenbrainz/1", func(r chi.Router) {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins: []string{"*"},
			AllowedMethods: []string{"GET", "POST", "HEAD", "OPTIONS"},
			AllowedHeaders: []string{"Content-Type", "Authorization"},
		}))

		r.With(middleware.Authenticate(db, middleware.AuthModeAPIKey)).
			Post("/submit-listens", handlers.LbzSubmitListenHandler(db, mbz, imageCache, imageProvider, cache))
		r.With(middleware.Authenticate(db, middleware.AuthModeAPIKey)).
			Get("/validate-token", handlers.LbzValidateTokenHandler())
	})

	workDir, _ := os.Getwd()
	registerStaticRoutes(r, workDir)
}

func registerStaticRoutes(r chi.Router, workDir string) {
	// serve react client
	fileServer(r, "/", filepath.Join(workDir, webBuildDir))

	// serve client public files
	publicServer(r, "/public", filepath.Join(workDir, webPublicDir))
}

func webCORSOptions(origins []string) cors.Options {
	allowCredentials := true
	for _, origin := range origins {
		if origin == "*" {
			allowCredentials = false
			break
		}
	}
	return cors.Options{
		AllowedOrigins:   origins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "Accept", "X-Request-ID"},
		ExposedHeaders:   []string{"Content-Disposition", "X-Request-ID"},
		AllowCredentials: allowCredentials,
	}
}

func fileServer(r chi.Router, routePrefix, rootDir string) {
	if strings.ContainsAny(routePrefix, "{}*") {
		panic("FileServer does not permit any URL parameters.")
	}

	r.Get(routePrefix+"*", func(w http.ResponseWriter, r *http.Request) {
		rel, ok := safeRelPath(r.URL.Path, routePrefix)
		if !ok {
			http.NotFound(w, r)
			return
		}
		root, err := os.OpenRoot(rootDir)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = root.Close() }()

		if rel != "" && serveStatic(w, r, root, staticFile{
			rel:          rel,
			cacheControl: buildCacheControl(rel),
			gzip:         true,
		}) {
			return
		}
		serveIndex(w, r, root)
	})
}

func publicServer(r chi.Router, routePrefix, rootDir string) {
	if strings.ContainsAny(routePrefix, "{}*") {
		panic("FileServer does not permit any URL parameters.")
	}

	r.Get(routePrefix+"*", func(w http.ResponseWriter, r *http.Request) {
		rel, ok := safeRelPath(r.URL.Path, routePrefix)
		if !ok || rel == "" {
			http.NotFound(w, r)
			return
		}
		root, err := os.OpenRoot(rootDir)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = root.Close() }()

		if !serveStatic(w, r, root, staticFile{
			rel:          rel,
			cacheControl: publicCacheControl(rel),
			gzip:         false,
		}) {
			http.NotFound(w, r)
		}
	})
}

func serveIndex(w http.ResponseWriter, r *http.Request, root *os.Root) {
	f, info, ok := openRegular(root, "index.html")
	if !ok {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	http.ServeContent(w, r, "index.html", info.ModTime(), f)
}

type staticFile struct {
	rel          string
	cacheControl string
	gzip         bool
}

func serveStatic(w http.ResponseWriter, r *http.Request, root *os.Root, file staticFile) bool {
	f, info, ok := openRegular(root, file.rel)
	if !ok {
		return false
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Cache-Control", file.cacheControl)

	if file.gzip {
		if gz, gzInfo, ok := openRegular(root, file.rel+".gz"); ok {
			defer func() { _ = gz.Close() }()
			w.Header().Add("Vary", "Accept-Encoding")
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				// Pass the original name so ServeContent picks the real Content-Type.
				http.ServeContent(w, r, file.rel, gzInfo.ModTime(), gz)
				return true
			}
		}
	}

	http.ServeContent(w, r, file.rel, info.ModTime(), f)
	return true
}

func openRegular(root *os.Root, name string) (*os.File, fs.FileInfo, bool) {
	f, err := root.Open(name)
	if err != nil {
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		return nil, nil, false
	}
	return f, info, true
}

// safeRelPath rejects traversal attempts and returns a root-relative slash path.
func safeRelPath(requestPath, routePrefix string) (string, bool) {
	if routePrefix != "/" && requestPath != routePrefix && !strings.HasPrefix(requestPath, routePrefix+"/") {
		return "", false
	}
	rel, ok := strings.CutPrefix(requestPath, routePrefix)
	if !ok {
		return "", false
	}
	if strings.ContainsRune(rel, '\\') || strings.ContainsRune(rel, 0) {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", false
		}
	}
	return strings.TrimPrefix(path.Clean("/"+rel), "/"), true
}

func buildCacheControl(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".js", ".css", ".woff", ".woff2", ".ttf", ".eot",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico":
		return "public, max-age=31536000, immutable"
	default:
		return "no-cache"
	}
}

func publicCacheControl(rel string) string {
	switch strings.ToLower(path.Ext(rel)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico",
		".woff", ".woff2", ".ttf", ".eot":
		return "public, max-age=3600"
	default:
		return "no-cache"
	}
}
