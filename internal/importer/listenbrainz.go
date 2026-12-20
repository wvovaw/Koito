package importer

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/gabehf/koito/imagecache"
	"github.com/gabehf/koito/internal/catalog"
	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/lbz"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/mbz"
)

func ImportListenBrainzExport(ctx context.Context, store importStore, mbzc mbz.MusicBrainzCaller, filename string) error {
	l := logger.FromContext(ctx)

	r, err := zip.OpenReader(path.Join(path.Join(cfg.ConfigDir(), "import", filename)))
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()

	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			l.Debug().Msgf("File %s is dir, skipping...", f.Name)
			continue
		}

		if strings.HasPrefix(f.Name, "listens/") && strings.HasSuffix(f.Name, ".jsonl") {
			l.Info().Msgf("Found: %s\n", f.Name)

			rc, err := f.Open()
			if err != nil {
				l.Err(err).Msgf("Failed to open %s\n", f.Name)
				continue
			}

			err = ImportListenBrainzFile(ctx, store, mbzc, rc, f.Name)
			if err != nil {
				l.Err(err).Msgf("Failed to import listens from file: %s", f.Name)
			}

			_ = rc.Close()
		}
	}
	return finishImport(ctx, filename, 0)
}

func ImportListenBrainzFile(ctx context.Context, store importStore, mbzc mbz.MusicBrainzCaller, r io.Reader, filename string) error {
	l := logger.FromContext(ctx)
	l.Info().Msgf("Beginning ListenBrainz import on file: %s", filename)

	scanner := bufio.NewScanner(r)

	var throttleFunc = func() {}
	if ms := cfg.ThrottleImportMs(); ms > 0 {
		throttleFunc = func() {
			time.Sleep(time.Duration(ms) * time.Millisecond)
		}
	}
	cache := imagecache.New(cfg.ConfigDir())
	count := 0
	for scanner.Scan() {
		line := scanner.Bytes()
		payload := new(lbz.SubmitListenPayload)
		err := json.Unmarshal(line, payload)
		if err != nil {
			l.Err(err).Msg("Error unmarshaling JSON")
			continue
		}
		ts := time.Unix(payload.ListenedAt, 0)
		if !inImportTimeWindow(ts) {
			l.Debug().Msgf("Skipping import due to import time rules")
			continue
		}
		opts := lbz.ToSubmitListenOpts(ctx, *payload, ts, cfg.ArtistSeparators())
		opts.MbzCaller = mbzc
		opts.UserID = 1
		opts.SkipCacheImage = !cfg.FetchImagesDuringImport()
		opts.ImageCache = cache
		err = catalog.SubmitListen(ctx, store, opts)
		if err != nil {
			l.Err(err).Msg("Failed to import LastFM playback item")
			return fmt.Errorf("ImportListenBrainzFile: %w", err)
		}
		count++
		throttleFunc()
	}
	l.Info().Msgf("Finished importing %s; imported %d items", filename, count)
	return nil
}
