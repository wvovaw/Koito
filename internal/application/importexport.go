package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

// ListenSubmitter is the narrow catalog dependency used by the importers.
type ListenSubmitter interface {
	SubmitListen(ctx context.Context, opts SubmitListenOpts) error
}

type ImportExportConfig struct {
	ConfigDir               string
	ThrottleImportMs        int
	ImportBefore            time.Time
	ImportAfter             time.Time
	FetchImagesDuringImport bool
	ArtistSeparators        []*regexp.Regexp
}

type ImportExportDeps struct {
	Repository    ports.ImportExportRepository
	Catalog       ListenSubmitter
	Config        ImportExportConfig
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
	UnitOfWork    ports.UnitOfWork
}

type ImportExportService struct {
	Repository    ports.ImportExportRepository
	Catalog       ListenSubmitter
	Config        ImportExportConfig
	MusicBrainz   ports.MusicBrainzCaller
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Cache         ports.Cache
	Clock         ports.Clock
	TxManager     ports.TxManager
	UnitOfWork    ports.UnitOfWork
	sleep         func(time.Duration)
}

func NewImportExportService(deps ImportExportDeps) *ImportExportService {
	clock := deps.Clock
	if clock == nil {
		clock = ports.SystemClock{}
	}
	uow := deps.UnitOfWork
	if uow == nil {
		if provider, ok := deps.Repository.(interface{ UnitOfWork() ports.UnitOfWork }); ok {
			uow = provider.UnitOfWork()
		}
	}
	return &ImportExportService{
		Repository:    deps.Repository,
		Catalog:       deps.Catalog,
		Config:        deps.Config,
		MusicBrainz:   deps.MusicBrainz,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Cache:         deps.Cache,
		Clock:         clock,
		TxManager:     deps.TxManager,
		UnitOfWork:    uow,
		sleep:         time.Sleep,
	}
}

type KoitoExport struct {
	Version    string        `json:"version"`
	ExportedAt time.Time     `json:"exported_at"` // RFC3339
	User       string        `json:"user"`        // username
	Listens    []KoitoListen `json:"listens"`
}
type KoitoListen struct {
	ListenedAt time.Time     `json:"listened_at"`
	Client     string        `json:"client"`
	Track      KoitoTrack    `json:"track"`
	Album      KoitoAlbum    `json:"album"`
	Artists    []KoitoArtist `json:"artists"`
}
type KoitoTrack struct {
	MBID     *uuid.UUID     `json:"mbid"`
	Duration int            `json:"duration"`
	Aliases  []models.Alias `json:"aliases"`
}
type KoitoAlbum struct {
	ImageUrl       string         `json:"image_url"`
	MBID           *uuid.UUID     `json:"mbid"`
	Aliases        []models.Alias `json:"aliases"`
	VariousArtists bool           `json:"various_artists"`
}
type KoitoArtist struct {
	ImageUrl  string         `json:"image_url"`
	MBID      *uuid.UUID     `json:"mbid"`
	IsPrimary bool           `json:"is_primary"`
	Aliases   []models.Alias `json:"aliases"`
}

func (s *ImportExportService) ExportData(ctx context.Context, user *models.User, out io.Writer) error {
	lastTime := time.Unix(0, 0)
	lastTrackId := int32(0)
	const pageSize int32 = 1000

	exportedAt := s.Clock.Now()

	// Fetch the first page before writing anything so an immediate store error
	// can still be reported with a clean error response.
	rows, err := s.Repository.GetExportPage(ctx, db.GetExportPageOpts{
		UserID:     user.ID,
		ListenedAt: lastTime,
		TrackID:    lastTrackId,
		Limit:      pageSize,
	})
	if err != nil {
		return fmt.Errorf("ExportData: %w", err)
	}

	// Write the opening of the JSON manually
	_, err = fmt.Fprintf(
		out,
		"{\n  \"version\": \"1\",\n  \"exported_at\": \"%s\",\n  \"user\": \"%s\",\n  \"listens\": [\n",
		exportedAt.UTC().Format(time.RFC3339),
		user.Username,
	)
	if err != nil {
		return fmt.Errorf("ExportData: %w", err)
	}

	first := true
	for len(rows) > 0 {
		for _, r := range rows {
			// Adds a comma after each listen item
			if !first {
				if _, err := out.Write([]byte(",\n")); err != nil {
					return fmt.Errorf("ExportData: write: %w", err)
				}
			}
			first = false

			exported := convertToExportFormat(r)

			raw, err := json.MarshalIndent(exported, "    ", "  ")
			if err != nil {
				return fmt.Errorf("ExportData: marshal: %w", err)
			}
			// needed to make the listen item start at the right indent level
			if _, err := out.Write([]byte("    ")); err != nil {
				return fmt.Errorf("ExportData: write: %w", err)
			}
			if _, err := out.Write(raw); err != nil {
				return fmt.Errorf("ExportData: write: %w", err)
			}

			if r.TrackID > lastTrackId {
				lastTrackId = r.TrackID
			}
			if r.ListenedAt.After(lastTime) {
				lastTime = r.ListenedAt
			}
		}

		rows, err = s.Repository.GetExportPage(ctx, db.GetExportPageOpts{
			UserID:     user.ID,
			ListenedAt: lastTime,
			TrackID:    lastTrackId,
			Limit:      pageSize,
		})
		if err != nil {
			return fmt.Errorf("ExportData: %w", err)
		}
	}

	// Write closing of the JSON array and object
	_, err = out.Write([]byte("\n  ]\n}\n"))
	if err != nil {
		return fmt.Errorf("ExportData: f.Write: %w", err)
	}

	return nil
}

func convertToExportFormat(item *db.ExportItem) *KoitoListen {
	var client string
	if item.Client != nil {
		client = *item.Client
	}
	ret := &KoitoListen{
		ListenedAt: item.ListenedAt.UTC(),
		Track: KoitoTrack{
			MBID:     item.TrackMbid,
			Duration: int(item.TrackDuration),
			Aliases:  item.TrackAliases,
		},
		Client: client,
		Album: KoitoAlbum{
			MBID:           item.ReleaseMbid,
			ImageUrl:       item.ReleaseImageSource,
			VariousArtists: item.VariousArtists,
			Aliases:        item.ReleaseAliases,
		},
	}
	for i := range item.Artists {
		ret.Artists = append(ret.Artists, KoitoArtist{
			IsPrimary: item.Artists[i].IsPrimary,
			MBID:      item.Artists[i].MbzID,
			Aliases:   item.Artists[i].Aliases,
			ImageUrl:  item.Artists[i].ImageSource,
		})
	}
	return ret
}
