package application

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

type LastFMExportPage struct {
	Track []LastFMTrack `json:"track"`
}
type LastFMTrack struct {
	Artist LastFMItem    `json:"artist"`
	Images []LastFMImage `json:"image"`
	MBID   string        `json:"mbid"`
	Album  LastFMItem    `json:"album"`
	Name   string        `json:"name"`
	Date   LastFMDate    `json:"date"`
}
type LastFMItem struct {
	MBID string `json:"mbid"`
	Text string `json:"#text"`
}
type LastFMDate struct {
	Unix string `json:"uts"`
	Text string `json:"#text"`
}
type LastFMImage struct {
	Size string `json:"size"`
	Url  string `json:"#text"`
}

type SpotifyExportItem struct {
	Timestamp  time.Time `json:"ts"`
	TrackName  string    `json:"master_metadata_track_name"`
	ArtistName string    `json:"master_metadata_album_artist_name"`
	AlbumName  string    `json:"master_metadata_album_album_name"`
	ReasonEnd  string    `json:"reason_end"`
	MsPlayed   int32     `json:"ms_played"`
}

type MalojaExport struct {
	Scrobbles []MalojaExportItem `json:"scrobbles"`
}
type MalojaExportItem struct {
	Time  int64       `json:"time"`
	Track MalojaTrack `json:"track"`
}
type MalojaTrack struct {
	Artists []string `json:"artists"`
	Title   string   `json:"title"`
	Album   struct {
		Title string `json:"albumtitle"`
	} `json:"album"`
}

func (s *ImportExportService) importPath(filename string) string {
	return filepath.Join(s.Config.ConfigDir, "import", filename)
}

// finishImport runs after every successful importer and moves the source file
// out of the import directory so it is not processed again on restart.
func (s *ImportExportService) finishImport(filename string) error {
	completeDir := filepath.Join(s.Config.ConfigDir, "import_complete")
	if err := os.MkdirAll(completeDir, 0744); err != nil {
		return fmt.Errorf("finishImport: create complete dir: %w", err)
	}
	if err := os.Rename(s.importPath(filename), filepath.Join(completeDir, filename)); err != nil {
		return fmt.Errorf("finishImport: move %s: %w", filename, err)
	}
	return nil
}

func (s *ImportExportService) throttle() {
	if ms := s.Config.ThrottleImportMs; ms > 0 {
		sleep := s.sleep
		if sleep == nil {
			sleep = time.Sleep
		}
		sleep(time.Duration(ms) * time.Millisecond)
	}
}

// from https://stackoverflow.com/a/55093788 with modification to check for zero values
func (s *ImportExportService) inImportTimeWindow(check time.Time) bool {
	end, start := s.Config.ImportBefore, s.Config.ImportAfter
	if start.IsZero() && end.IsZero() {
		return true
	}
	if !start.IsZero() && end.IsZero() {
		return !check.Before(start)
	}
	if start.IsZero() && !end.IsZero() {
		return !check.After(end)
	}
	return !check.Before(start) && !check.After(end)
}

// ImportDirectory dispatches all recognized files in the import directory.
// Files that are not recognized are left in place.
func (s *ImportExportService) ImportDirectory(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("ImportDirectory: panic: %v", r)
		}
	}()

	files, err := os.ReadDir(filepath.Join(s.Config.ConfigDir, "import"))
	if err != nil {
		return fmt.Errorf("ImportDirectory: %w", err)
	}

	var errs []error
	for _, file := range files {
		if file.IsDir() {
			continue
		}
		name := file.Name()
		var importErr error
		switch {
		case strings.Contains(name, "Streaming_History_Audio"):
			importErr = s.ImportSpotifyFile(ctx, name)
		case strings.Contains(name, "maloja"):
			importErr = s.ImportMalojaFile(ctx, name)
		case strings.Contains(name, "recenttracks"):
			importErr = s.ImportLastFMFile(ctx, name)
		case strings.Contains(name, "listenbrainz"):
			importErr = s.ImportListenBrainzExport(ctx, name)
		case strings.Contains(name, "koito"):
			importErr = s.ImportKoitoFile(ctx, name)
		default:
			continue
		}
		if importErr != nil {
			errs = append(errs, fmt.Errorf("import %s: %w", name, importErr))
		}
	}
	return errors.Join(errs...)
}

func (s *ImportExportService) ImportLastFMFile(ctx context.Context, filename string) error {
	file, err := os.Open(s.importPath(filename))
	if err != nil {
		return fmt.Errorf("ImportLastFMFile: %w", err)
	}
	defer func() { _ = file.Close() }()

	export := make([]LastFMExportPage, 0)
	err = json.NewDecoder(file).Decode(&export)
	if err != nil {
		return fmt.Errorf("ImportLastFMFile: %w", err)
	}
	for _, item := range export {
		for _, track := range item.Track {
			album := track.Album.Text
			if album == "" {
				album = track.Name
			}
			if track.Name == "" || track.Artist.Text == "" {
				continue
			}
			albumMbzID, err := uuid.Parse(track.Album.MBID)
			if err != nil {
				albumMbzID = uuid.Nil
			}
			artistMbzID, err := uuid.Parse(track.Artist.MBID)
			if err != nil {
				artistMbzID = uuid.Nil
			}
			trackMbzID, err := uuid.Parse(track.MBID)
			if err != nil {
				trackMbzID = uuid.Nil
			}
			var ts time.Time
			unix, err := strconv.ParseInt(track.Date.Unix, 10, 64)
			if err != nil {
				ts, err = time.Parse("02 Jan 2006, 15:04", track.Date.Text)
				if err != nil {
					continue
				}
			} else {
				ts = time.Unix(unix, 0).UTC()
			}
			if !s.inImportTimeWindow(ts) {
				continue
			}

			var artistMbidMap []ArtistMbidMap
			if artistMbzID != uuid.Nil {
				artistMbidMap = append(artistMbidMap, ArtistMbidMap{Artist: track.Artist.Text, Mbid: artistMbzID})
			}

			opts := SubmitListenOpts{
				Artist:             track.Artist.Text,
				ArtistMbzIDs:       []uuid.UUID{artistMbzID},
				TrackTitle:         track.Name,
				RecordingMbzID:     trackMbzID,
				ReleaseTitle:       album,
				ReleaseMbzID:       albumMbzID,
				ArtistMbidMappings: artistMbidMap,
				Client:             "lastfm",
				Time:               ts,
				UserID:             models.SingleUserID,
				SkipCacheImage:     !s.Config.FetchImagesDuringImport,
				ArtistSeparators:   s.Config.ArtistSeparators,
			}
			err = s.Catalog.SubmitListen(ctx, opts)
			if err != nil {
				return fmt.Errorf("ImportLastFMFile: %w", err)
			}
			s.throttle()
		}
	}
	return s.finishImport(filename)
}

func (s *ImportExportService) ImportSpotifyFile(ctx context.Context, filename string) error {
	file, err := os.Open(s.importPath(filename))
	if err != nil {
		return fmt.Errorf("ImportSpotifyFile: %w", err)
	}
	defer func() { _ = file.Close() }()

	export := make([]SpotifyExportItem, 0)
	err = json.NewDecoder(file).Decode(&export)
	if err != nil {
		return fmt.Errorf("ImportSpotifyFile: %w", err)
	}

	for _, item := range export {
		if item.ReasonEnd != "trackdone" {
			continue
		}
		if !s.inImportTimeWindow(item.Timestamp) {
			continue
		}
		dur := item.MsPlayed
		if item.TrackName == "" || item.ArtistName == "" {
			continue
		}
		opts := SubmitListenOpts{
			Artist:           item.ArtistName,
			TrackTitle:       item.TrackName,
			ReleaseTitle:     item.AlbumName,
			Duration:         dur / 1000,
			Time:             item.Timestamp,
			Client:           "spotify",
			UserID:           models.SingleUserID,
			SkipCacheImage:   !s.Config.FetchImagesDuringImport,
			ArtistSeparators: s.Config.ArtistSeparators,
		}
		err = s.Catalog.SubmitListen(ctx, opts)
		if err != nil {
			return fmt.Errorf("ImportSpotifyFile: %w", err)
		}
		s.throttle()
	}
	return s.finishImport(filename)
}

func (s *ImportExportService) ImportMalojaFile(ctx context.Context, filename string) error {
	file, err := os.Open(s.importPath(filename))
	if err != nil {
		return fmt.Errorf("ImportMalojaFile: %w", err)
	}
	defer func() { _ = file.Close() }()

	export := new(MalojaExport)
	err = json.NewDecoder(file).Decode(&export)
	if err != nil {
		return fmt.Errorf("ImportMalojaFile: %w", err)
	}
	for _, item := range export.Scrobbles {
		martists := make([]string, 0)
		// Maloja has a tendency to have the the artist order ['feature', 'main \u2022 feature'], so
		// here we try to turn that artist array into ['main', 'feature']
		item.Track.Artists = utils.MoveFirstMatchToFront(item.Track.Artists, " \u2022 ")
		for _, an := range item.Track.Artists {
			ans := strings.Split(an, " \u2022 ")
			martists = append(martists, ans...)
		}
		artists := utils.UniqueIgnoringCase(martists)
		if len(item.Track.Artists) < 1 || item.Track.Title == "" {
			continue
		}
		ts := time.Unix(item.Time, 0)
		if !s.inImportTimeWindow(ts) {
			continue
		}
		opts := SubmitListenOpts{
			Artist:           item.Track.Artists[0],
			ArtistNames:      artists,
			TrackTitle:       item.Track.Title,
			ReleaseTitle:     item.Track.Album.Title,
			Time:             ts.Local(),
			Client:           "maloja",
			UserID:           models.SingleUserID,
			SkipCacheImage:   !s.Config.FetchImagesDuringImport,
			ArtistSeparators: s.Config.ArtistSeparators,
		}
		err = s.Catalog.SubmitListen(ctx, opts)
		if err != nil {
			return fmt.Errorf("ImportMalojaFile: %w", err)
		}
		s.throttle()
	}
	return s.finishImport(filename)
}

func (s *ImportExportService) ImportListenBrainzExport(ctx context.Context, filename string) error {
	r, err := zip.OpenReader(s.importPath(filename))
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	var errs []error
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.HasPrefix(f.Name, "listens/") && strings.HasSuffix(f.Name, ".jsonl") {
			rc, err := f.Open()
			if err != nil {
				errs = append(errs, fmt.Errorf("ImportListenBrainzExport: open %s: %w", f.Name, err))
				continue
			}
			err = s.ImportListenBrainzFile(ctx, rc, f.Name)
			_ = rc.Close()
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return s.finishImport(filename)
}

func (s *ImportExportService) ImportListenBrainzFile(ctx context.Context, r io.Reader, filename string) error {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Bytes()
		payload := new(lbz.SubmitListenPayload)
		err := json.Unmarshal(line, payload)
		if err != nil {
			continue
		}
		ts := time.Unix(payload.ListenedAt, 0)
		if !s.inImportTimeWindow(ts) {
			continue
		}
		opts := ToSubmitListenOpts(*payload, ts, s.Config.ArtistSeparators)
		opts.UserID = models.SingleUserID
		opts.SkipCacheImage = !s.Config.FetchImagesDuringImport
		err = s.Catalog.SubmitListen(ctx, opts)
		if err != nil {
			return fmt.Errorf("ImportListenBrainzFile: %w", err)
		}
		s.throttle()
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("ImportListenBrainzFile: %w", err)
	}
	return nil
}

func (s *ImportExportService) ImportKoitoFile(ctx context.Context, filename string) error {
	data := new(KoitoExport)
	f, err := os.Open(s.importPath(filename))
	if err != nil {
		return fmt.Errorf("ImportKoitoFile: os.Open: %w", err)
	}
	defer func() { _ = f.Close() }()
	err = json.NewDecoder(f).Decode(data)
	if err != nil {
		return fmt.Errorf("ImportKoitoFile: Decode: %w", err)
	}

	if data.Version != "1" {
		return fmt.Errorf("ImportKoitoFile: unupported version: %s", data.Version)
	}

	err = withinTx(ctx, s.UnitOfWork, s.TxManager, func(ctx context.Context) error {
		for i := range data.Listens {
			if !s.inImportTimeWindow(data.Listens[i].ListenedAt) {
				continue
			}
			// use this for save/get mbid for all artist/album/track
			var mbid uuid.UUID

			artistIds := make([]int32, 0)
			for _, ia := range data.Listens[i].Artists {
				mbid = uuid.Nil
				if ia.MBID != nil {
					mbid = *ia.MBID
				}
				artist, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{
					MusicBrainzID: mbid,
					Name:          getPrimaryAliasFromAliasSlice(ia.Aliases),
				})
				if errors.Is(err, db.ErrNotFound) {
					var imgid = uuid.Nil
					// not a perfect way to check if the image url is an actual source vs manual upload but
					// im like 99% sure it will work perfectly
					if strings.HasPrefix(ia.ImageUrl, "http") {
						imgid = uuid.New()
					}
					// save artist
					artist, err := s.Repository.SaveArtist(ctx, db.SaveArtistOpts{
						Name:          getPrimaryAliasFromAliasSlice(ia.Aliases),
						Image:         imgid,
						ImageSrc:      ia.ImageUrl,
						MusicBrainzID: mbid,
						Aliases:       utils.FlattenAliases(ia.Aliases),
					})
					if err != nil {
						return fmt.Errorf("ImportKoitoFile: %w", err)
					}
					artistIds = append(artistIds, artist.ID)
				} else if err != nil {
					return fmt.Errorf("ImportKoitoFile: %w", err)
				} else {
					artistIds = append(artistIds, artist.ID)
				}
			}
			if len(artistIds) == 0 {
				return fmt.Errorf("ImportKoitoFile: listen %d: no artists", i)
			}
			// call associate album
			albumId := int32(0)
			mbid = uuid.Nil
			if data.Listens[i].Album.MBID != nil {
				mbid = *data.Listens[i].Album.MBID
			}
			album, err := s.Repository.GetAlbum(ctx, db.GetAlbumOpts{
				MusicBrainzID: mbid,
				Title:         getPrimaryAliasFromAliasSlice(data.Listens[i].Album.Aliases),
				ArtistID:      artistIds[0],
			})
			if errors.Is(err, db.ErrNotFound) {
				var imgid = uuid.Nil
				// not a perfect way to check if the image url is an actual source vs manual upload but
				// im like 99% sure it will work perfectly
				if strings.HasPrefix(data.Listens[i].Album.ImageUrl, "http") {
					imgid = uuid.New()
				}
				// save album
				album, err = s.Repository.SaveAlbum(ctx, db.SaveAlbumOpts{
					Title:          getPrimaryAliasFromAliasSlice(data.Listens[i].Album.Aliases),
					Image:          imgid,
					ImageSrc:       data.Listens[i].Album.ImageUrl,
					MusicBrainzID:  mbid,
					Aliases:        utils.FlattenAliases(data.Listens[i].Album.Aliases),
					ArtistIDs:      artistIds,
					VariousArtists: data.Listens[i].Album.VariousArtists,
				})
				if err != nil {
					return fmt.Errorf("ImportKoitoFile: %w", err)
				}
				albumId = album.ID
			} else if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			} else {
				albumId = album.ID
			}

			// call associate track
			mbid = uuid.Nil
			if data.Listens[i].Track.MBID != nil {
				mbid = *data.Listens[i].Track.MBID
			}
			track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{
				MusicBrainzID: mbid,
				Title:         getPrimaryAliasFromAliasSlice(data.Listens[i].Track.Aliases),
				ReleaseID:     albumId,
				ArtistIDs:     artistIds,
			})
			if errors.Is(err, db.ErrNotFound) {
				// save track
				track, err = s.Repository.SaveTrack(ctx, db.SaveTrackOpts{
					Title:          getPrimaryAliasFromAliasSlice(data.Listens[i].Track.Aliases),
					RecordingMbzID: mbid,
					Duration:       int32(data.Listens[i].Track.Duration),
					ArtistIDs:      artistIds,
					AlbumID:        albumId,
					Aliases:        utils.FlattenAliases(data.Listens[i].Track.Aliases),
					AliasSource:    "Import",
				})
				if err != nil {
					return fmt.Errorf("ImportKoitoFile: %w", err)
				}
			} else if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			}

			// save listen
			err = s.Repository.SaveListen(ctx, db.SaveListenOpts{
				TrackID: track.ID,
				Time:    data.Listens[i].ListenedAt,
				Client:  data.Listens[i].Client,
				UserID:  models.SingleUserID,
			})
			if err != nil {
				return fmt.Errorf("ImportKoitoFile: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	return s.finishImport(filename)
}

func getPrimaryAliasFromAliasSlice(aliases []models.Alias) string {
	for _, a := range aliases {
		if a.Primary {
			return a.Alias
		}
	}
	return ""
}
