package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/gabehf/koito/engine/middleware"
	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/db/sqlite"
	"github.com/gabehf/koito/internal/httpclient"
	"github.com/gabehf/koito/internal/images"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
	"github.com/gabehf/koito/internal/memkv"
	"github.com/gabehf/koito/internal/models"
)

func initLogger(getenv func(string) string, version string, w io.Writer) (*zerolog.Logger, context.Context, error) {
	if err := cfg.Load(getenv, version); err != nil {
		return nil, nil, fmt.Errorf("failed to load configuration: %w", err)
	}

	l := logger.New(cfg.LogLevel())
	*l = l.Hook(middleware.RequestIDHook{})

	if cfg.StructuredLogging() {
		l.Debug().Msg("Engine: Enabling structured logging")
		*l = l.Output(w)
	} else {
		l.Debug().Msg("Engine: Enabling console logging")
		*l = l.Output(zerolog.ConsoleWriter{
			Out:        w,
			TimeFormat: time.RFC3339,
			FormatMessage: func(i any) string {
				return fmt.Sprintf("\u001b[30;1m>\u001b[0m %s |", i)
			},
		})
	}

	ctx := logger.NewContext(l)
	l.Info().Msgf("Koito %s", version)
	return l, ctx, nil
}

func connectDB(l *zerolog.Logger, configDir string) *sqlite.Sqlite {
	l.Debug().Msg("Engine: Initializing database connection")
	l.Info().Msg("Engine: Using SQLite database driver")
	s, err := sqlite.New(configDir)
	for err != nil {
		l.Error().Err(err).Msg("Engine: Failed to connect to database; retrying in 5 seconds")
		time.Sleep(5 * time.Second)
		s, err = sqlite.New(configDir)
	}
	l.Info().Msg("Engine: Database connection established")
	return s
}

func Run(
	getenv func(string) string,
	w io.Writer,
	version string,
) error {
	l, ctx, err := initLogger(getenv, version, w)
	if err != nil {
		log.Fatalf("Engine: %v", err)
	}
	appCtx, cancelApp := context.WithCancel(ctx)
	defer cancelApp()

	l.Debug().Msg("Engine: Starting application initialization")

	l.Debug().Msgf("Engine: Checking config directory: %s", cfg.ConfigDir())
	_, err = os.Stat(cfg.ConfigDir())
	if err != nil {
		l.Info().Msgf("Engine: Creating config directory: %s", cfg.ConfigDir())
		err = os.MkdirAll(cfg.ConfigDir(), 0744)
		if err != nil {
			l.Fatal().Err(err).Msg("Engine: Failed to create config directory")
			return err
		}
	}
	f, err := os.CreateTemp(cfg.ConfigDir(), ".koito_perm_check_*")
	if err != nil {
		l.Fatal().Err(err).Msg("Engine: Config directory is not writable")
		return err
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	l.Info().Msgf("Engine: Using config directory: %s", cfg.ConfigDir())

	l.Debug().Msgf("Engine: Checking import directory: %s", path.Join(cfg.ConfigDir(), "import"))
	_, err = os.Stat(path.Join(cfg.ConfigDir(), "import"))
	if err != nil {
		l.Info().Msgf("Engine: Creating import directory: %s", path.Join(cfg.ConfigDir(), "import"))
		err = os.Mkdir(path.Join(cfg.ConfigDir(), "import"), 0744)
		if err != nil {
			l.Fatal().Err(err).Msg("Engine: Failed to create import directory")
			return err
		}
	}

	store := connectDB(l, cfg.ConfigDir())
	defer store.Close(ctx)

	if cfg.ForceTZ() != nil {
		l.Debug().Msgf("Engine: Forcing the use of timezone '%s'", cfg.ForceTZ().String())
	}

	l.Debug().Msg("Engine: Initializing MusicBrainz client")
	var mbzC mbz.MusicBrainzCaller
	if !cfg.MusicBrainzDisabled() {
		mbzC = mbz.NewMusicBrainzClient(mbz.Config{
			URL:       cfg.MusicBrainzUrl(),
			UserAgent: cfg.UserAgent(),
			RateLimit: cfg.MusicBrainzRateLimit(),
		})
		l.Info().Msg("Engine: MusicBrainz client initialized")
	} else {
		mbzC = &mbz.MbzErrorCaller{}
		l.Warn().Msg("Engine: MusicBrainz client disabled")
	}

	if cfg.SubsonicEnabled() {
		l.Debug().Msg("Engine: Checking Subsonic configuration")
		pingURL := cfg.SubsonicUrl() + "/rest/ping.view?" + cfg.SubsonicParams() + "&f=json&v=1&c=koito"
		pingClient := httpclient.New(httpclient.Options{
			Timeout:      10 * time.Second,
			UserAgent:    cfg.UserAgent(),
			MaxBodyBytes: 1 << 20,
		})

		resp, err := pingClient.Get(ctx, pingURL)
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			l.Fatal().Err(err).Msg("Engine: Failed to contact Subsonic server! Ensure the provided URL is correct")
		} else {
			defer func() { _ = resp.Body.Close() }()
			body, err := httpclient.ReadLimited(resp.Body, 1<<20)
			if err != nil {
				l.Fatal().Err(err).Msg("Engine: Failed to read Subsonic response")
			}

			var result struct {
				Response struct {
					Status string `json:"status"`
				} `json:"subsonic-response"`
			}

			if err := json.Unmarshal(body, &result); err != nil {
				l.Fatal().Err(err).Msg("Engine: Failed to parse Subsonic response")
			} else if result.Response.Status != "ok" {
				l.Fatal().Msg("Engine: Provided Subsonic credentials are invalid")
			} else {
				l.Info().Msg("Engine: Subsonic credentials validated successfully")
			}
		}
	}

	l.Debug().Msg("Engine: Initializing image sources")
	imageProvider := images.New(images.ImageSourceOpts{
		UserAgent:      cfg.UserAgent(),
		EnableCAA:      !cfg.CoverArtArchiveDisabled(),
		EnableDeezer:   !cfg.DeezerDisabled(),
		EnableSubsonic: cfg.SubsonicEnabled(),
		EnableLastFM:   cfg.LastFMApiKey() != "",
		SubsonicURL:    cfg.SubsonicUrl(),
		SubsonicParams: cfg.SubsonicParams(),
		LastFMApiKey:   cfg.LastFMApiKey(),
	})
	l.Info().Msg("Engine: Image sources initialized")

	if len(cfg.AllowedOrigins()) == 0 || cfg.AllowedOrigins()[0] == "" {
		l.Info().Msgf("Engine: Using default CORS policy")
	} else {
		l.Info().Msgf("Engine: CORS policy: Allowing origins: %v", cfg.AllowedOrigins())
	}

	if cfg.LbzRelayEnabled() && (cfg.LbzRelayUrl() == "" || cfg.LbzRelayToken() == "") {
		l.Warn().Msg("You have enabled ListenBrainz relay, but either the URL or token is missing. Double check your configuration to make sure it is correct!")
	}

	l.Debug().Msg("Engine: Setting up HTTP server")

	imageCache := imagecache.NewWithUserAgent(cfg.ConfigDir(), cfg.UserAgent())
	cache := memkv.NewStore(10 * time.Minute)
	defer cache.Close()
	app := buildApplication(applicationOptions{
		ctx:           appCtx,
		store:         store,
		mbzc:          mbzC,
		imageProvider: imageProvider,
		imageCache:    imageCache,
		cache:         cache,
	})

	l.Debug().Msg("Engine: Checking for default user")
	userCount, _ := store.CountUsers(ctx)
	if userCount < 1 {
		l.Info().Msg("Engine: Creating default user")
		user, err := store.SaveUser(ctx, db.SaveUserOpts{
			Username: cfg.DefaultUsername(),
			Password: cfg.DefaultPassword(),
			Role:     models.UserRoleAdmin,
		})
		if err != nil {
			l.Fatal().Err(err).Msg("Engine: Failed to save default user in database")
		}
		if _, err := app.Auth.CreateAPIKey(ctx, user.ID, "Default"); err != nil {
			l.Fatal().Err(err).Msg("Engine: Failed to save default API key in database")
		}
		l.Info().Msgf("Engine: Default user created. Login: %s : %s", cfg.DefaultUsername(), cfg.DefaultPassword())
	}

	var ready atomic.Bool
	mux := chi.NewRouter()
	mux.Use(middleware.WithRequestID)
	mux.Use(middleware.Logger(l))
	mux.Use(chimiddleware.Recoverer)
	mux.Use(chimiddleware.RealIP)
	bindRoutes(mux, &ready, app)

	httpServer := &http.Server{
		Addr:    cfg.ListenAddr(),
		Handler: mux,
	}

	go func() {
		ready.Store(true)
		l.Info().Msgf("Engine: Listening on %s", cfg.ListenAddr())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			l.Fatal().Err(err).Msg("Engine: Error when running ListenAndServe")
		}
	}()

	l.Info().Msg("Engine: Beginning startup tasks...")

	l.Debug().Msg("Engine: Checking import configuration")
	if !cfg.SkipImport() {
		go func() {
			if err := app.ImportExport.ImportDirectory(logger.NewContext(l)); err != nil {
				l.Err(err).Msg("Importer: Failed to import files")
			}
		}()
	}

	l.Info().Msg("Engine: Pruning orphaned images")
	go func() {
		if err := app.Images.PruneOrphanedImages(logger.NewContext(l)); err != nil {
			l.Err(err).Msg("Engine: Failed to prune orphaned images")
		}
	}()
	l.Info().Msg("Engine: Checking image cache migration status")
	go func() {
		if err := app.Images.MigrateImageCache(logger.NewContext(l)); err != nil {
			l.Err(err).Msg("Engine: Failed to migrate image cache")
		}
	}()
	l.Info().Msg("Engine: Running duration backfill task")
	go func() {
		if err := app.Catalog.BackfillTrackDurationsFromMusicBrainz(appCtx); err != nil {
			l.Err(err).Msg("Engine: Failed to backfill track durations")
		}
	}()
	l.Info().Msg("Engine: Running artist resolution backfill task")
	go func() {
		if err := app.Catalog.BackfillArtistResolution(appCtx); err != nil {
			l.Err(err).Msg("Engine: Failed to backfill artist resolution")
		}
	}()
	l.Info().Msg("Engine: Running artist resolution candidates backfill task")
	go func() {
		if err := app.Catalog.BackfillArtistResolutionCandidates(appCtx); err != nil {
			l.Err(err).Msg("Engine: Failed to backfill artist resolution candidates")
		}
	}()
	l.Info().Msg("Engine: Attempting to fetch missing artist images")
	go func() {
		if err := app.Images.FetchMissingArtistImages(appCtx); err != nil {
			l.Err(err).Msg("Engine: Failed to fetch missing artist images")
		}
	}()
	l.Info().Msg("Engine: Attempting to fetch missing album images")
	go func() {
		if err := app.Images.FetchMissingAlbumImages(appCtx); err != nil {
			l.Err(err).Msg("Engine: Failed to fetch missing album images")
		}
	}()

	l.Info().Msg("Engine: Initialization finished")
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	l.Info().Msg("Engine: Received server shutdown notice")

	cancelApp()
	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	l.Info().Msg("Engine: Waiting for all processes to finish")
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		l.Error().Err(err).Msg("Engine: Error during server shutdown")
		mbzC.Shutdown()
		imageProvider.Shutdown()
		return err
	}
	mbzC.Shutdown()
	imageProvider.Shutdown()
	l.Info().Msg("Engine: Shutdown successful")
	return nil
}
