package application

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
)

type AssociateAlbumOpts struct {
	Artists           []*models.Artist
	ReleaseMbzID      uuid.UUID
	ReleaseGroupMbzID uuid.UUID
	ReleaseName       string
	TrackName         string // required
	SkipCacheImage    bool
}

func (s *CatalogService) AssociateAlbum(ctx context.Context, opts AssociateAlbumOpts) (*models.Album, error) {
	if opts.TrackName == "" {
		return nil, errors.New("AssociateAlbum: required parameter TrackName missing")
	}
	if opts.ReleaseMbzID != uuid.Nil {
		return s.matchAlbumByMbzReleaseID(ctx, opts)
	}
	return s.matchAlbumByTitle(ctx, opts)
}

func (s *CatalogService) matchAlbumByMbzReleaseID(ctx context.Context, opts AssociateAlbumOpts) (*models.Album, error) {
	a, err := s.Repository.GetAlbum(ctx, db.GetAlbumOpts{MusicBrainzID: opts.ReleaseMbzID})
	if err == nil {
		return &models.Album{
			ID:             a.ID,
			MbzID:          &opts.ReleaseMbzID,
			Title:          a.Title,
			VariousArtists: a.VariousArtists,
			Image:          a.Image,
		}, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchAlbumByMbzReleaseID: %w", err)
	}
	rg, err := s.createOrUpdateAlbumWithMbzReleaseID(ctx, opts)
	if err != nil {
		return s.matchAlbumByTitle(ctx, opts)
	}
	return rg, nil
}

func (s *CatalogService) createOrUpdateAlbumWithMbzReleaseID(ctx context.Context, opts AssociateAlbumOpts) (*models.Album, error) {
	if s.MusicBrainz == nil {
		return s.matchAlbumByTitle(ctx, opts)
	}
	release, err := s.MusicBrainz.GetRelease(ctx, opts.ReleaseMbzID)
	if err != nil {
		return s.matchAlbumByTitle(ctx, opts)
	}

	var album *models.Album
	titles := []string{release.Title, opts.ReleaseName}
	utils.Unique(&titles)

	album, err = s.Repository.GetAlbumWithNoMbzIDByTitles(ctx, opts.Artists[0].ID, titles)
	if err == nil {
		err := s.Repository.UpdateAlbum(ctx, db.UpdateAlbumOpts{
			ID:            album.ID,
			MusicBrainzID: opts.ReleaseMbzID,
		})
		if err != nil {
			return nil, fmt.Errorf("createOrUpdateAlbumWithMbzReleaseID: %w", err)
		}

		if opts.ReleaseGroupMbzID != uuid.Nil {
			aliases, err := s.MusicBrainz.GetReleaseTitles(ctx, opts.ReleaseGroupMbzID)
			if err == nil {
				_ = s.Repository.SaveAlbumAliases(ctx, album.ID, aliases, "MusicBrainz")
			}
		}
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("createOrUpdateAlbumWithMbzReleaseID: %w", err)
	} else {
		var variousArtists bool
		for _, artistCredit := range release.ArtistCredit {
			if artistCredit.Name == "Various Artists" {
				variousArtists = true
			}
		}

		var imgid uuid.UUID
		imgUrl, err := s.getAlbumImage(ctx, ports.AlbumImageOpts{
			Artists:      utils.UniqueIgnoringCase(slices.Concat(utils.FlattenMbzArtistCreditNames(release.ArtistCredit), utils.FlattenArtistNames(opts.Artists))),
			Album:        release.Title,
			ReleaseMbzID: &opts.ReleaseMbzID,
		})

		if err == nil && imgUrl != "" {
			imgid = uuid.New()
			if !opts.SkipCacheImage && s.ImageCache != nil {
				_ = s.ImageCache.DownloadImage(ctx, imgid, imgUrl)
			}
		}

		album, err = s.Repository.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:          release.Title,
			MusicBrainzID:  opts.ReleaseMbzID,
			ArtistIDs:      utils.FlattenArtistIDs(opts.Artists),
			VariousArtists: variousArtists,
			Image:          imgid,
			ImageSrc:       imgUrl,
		})
		if err != nil {
			return nil, fmt.Errorf("createOrUpdateAlbumWithMbzReleaseID: %w", err)
		}

		if opts.ReleaseGroupMbzID != uuid.Nil {
			aliases, err := s.MusicBrainz.GetReleaseTitles(ctx, opts.ReleaseGroupMbzID)
			if err == nil {
				_ = s.Repository.SaveAlbumAliases(ctx, album.ID, aliases, "MusicBrainz")
			}
		}
	}

	return &models.Album{
		ID:             album.ID,
		MbzID:          &opts.ReleaseMbzID,
		Title:          album.Title,
		VariousArtists: album.VariousArtists,
	}, nil
}

func (s *CatalogService) matchAlbumByTitle(ctx context.Context, opts AssociateAlbumOpts) (*models.Album, error) {
	var releaseName string
	if opts.ReleaseName != "" {
		releaseName = opts.ReleaseName
	} else {
		releaseName = opts.TrackName
	}

	a, err := s.Repository.GetAlbum(ctx, db.GetAlbumOpts{
		Title:    releaseName,
		ArtistID: opts.Artists[0].ID,
	})
	if err == nil {
		if a.MbzID == nil && opts.ReleaseMbzID != uuid.Nil {
			_ = s.Repository.UpdateAlbum(ctx, db.UpdateAlbumOpts{
				ID:            a.ID,
				MusicBrainzID: opts.ReleaseMbzID,
			})
		}
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchAlbumByTitle: %w", err)
	} else {
		var imgid uuid.UUID
		imgUrl, err := s.getAlbumImage(ctx, ports.AlbumImageOpts{
			Artists:      utils.FlattenArtistNames(opts.Artists),
			Album:        opts.ReleaseName,
			ReleaseMbzID: &opts.ReleaseMbzID,
		})
		if err == nil && imgUrl != "" {
			imgid = uuid.New()
			if !opts.SkipCacheImage && s.ImageCache != nil {
				_ = s.ImageCache.DownloadImage(ctx, imgid, imgUrl)
			}
		}

		a, err = s.Repository.SaveAlbum(ctx, db.SaveAlbumOpts{
			Title:         releaseName,
			ArtistIDs:     utils.FlattenArtistIDs(opts.Artists),
			Image:         imgid,
			MusicBrainzID: opts.ReleaseMbzID,
			ImageSrc:      imgUrl,
		})
		if err != nil {
			return nil, fmt.Errorf("matchAlbumByTitle: %w", err)
		}
	}

	return &models.Album{
		ID:    a.ID,
		Title: a.Title,
	}, nil
}
