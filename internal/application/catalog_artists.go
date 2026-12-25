package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type AssociateArtistsOpts struct {
	ArtistMbzIDs     []uuid.UUID
	ArtistNames      []string
	ArtistMbidMap    []ArtistMbidMap
	ArtistName       string
	TrackTitle       string
	SkipCacheImage   bool
	ArtistSeparators []*regexp.Regexp
}

func (s *CatalogService) AssociateArtists(ctx context.Context, opts AssociateArtistsOpts) ([]*models.Artist, error) {
	var result []*models.Artist

	if len(opts.ArtistMbidMap) > 0 {
		mbzMatches, err := s.matchArtistsByMBIDMappings(ctx, opts)
		if err != nil {
			return nil, fmt.Errorf("AssociateArtists: %w", err)
		}
		result = append(result, mbzMatches...)
	}

	if len(opts.ArtistMbzIDs) > len(result) {
		mbzMatches, err := s.matchArtistsByMBID(ctx, opts, result)
		if err != nil {
			return nil, fmt.Errorf("AssociateArtists: %w", err)
		}
		result = append(result, mbzMatches...)
	}

	if len(opts.ArtistNames) > len(result) {
		nameMatches, err := s.matchArtistsByNames(ctx, opts.ArtistNames, result, opts)
		if err != nil {
			return nil, fmt.Errorf("AssociateArtists: %w", err)
		}
		result = append(result, nameMatches...)
	}

	if len(result) < 1 {
		allArtists := slices.Concat(opts.ArtistNames, ParseArtists(opts.ArtistName, opts.TrackTitle, resolveArtistSeparators(opts.ArtistSeparators)))
		fallbackMatches, err := s.matchArtistsByNames(ctx, allArtists, nil, opts)
		if err != nil {
			return nil, fmt.Errorf("AssociateArtists: %w", err)
		}
		result = append(result, fallbackMatches...)
	}

	return result, nil
}

func (s *CatalogService) matchArtistsByMBIDMappings(ctx context.Context, opts AssociateArtistsOpts) ([]*models.Artist, error) {
	var result []*models.Artist

	for _, a := range opts.ArtistMbidMap {
		artist, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{
			MusicBrainzID: a.Mbid,
		})
		if err == nil {
			result = append(result, artist)
			continue
		}
		if !errors.Is(err, db.ErrNotFound) {
			return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
		}

		artist, err = s.Repository.GetArtist(ctx, db.GetArtistOpts{
			Name: a.Artist,
		})
		if err == nil {
			if artist.MbzID == nil {
				err := s.Repository.UpdateArtist(ctx, db.UpdateArtistOpts{
					ID:            artist.ID,
					MusicBrainzID: a.Mbid,
				})
				if err != nil {
					return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
				}
			}
			err = s.Repository.UpdateArtist(ctx, db.UpdateArtistOpts{ID: artist.ID, MusicBrainzID: a.Mbid})
			if err == nil {
				artist.MbzID = &a.Mbid
			}
			result = append(result, artist)
			continue
		}
		if !errors.Is(err, db.ErrNotFound) {
			return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
		}

		artist, err = s.resolveAliasOrCreateArtist(ctx, a.Mbid, opts.ArtistNames, opts)
		if err != nil {
			var imgid uuid.UUID
			imgUrl, imgErr := s.getArtistImage(ctx, ports.ArtistImageOpts{
				Aliases: []string{a.Artist},
			})
			if imgErr == nil && imgUrl != "" {
				imgid = uuid.New()
				if !opts.SkipCacheImage && s.ImageCache != nil {
					_ = s.ImageCache.DownloadImage(ctx, imgid, imgUrl)
				}
			}

			artist, err = s.Repository.SaveArtist(ctx, db.SaveArtistOpts{
				Name:          a.Artist,
				MusicBrainzID: a.Mbid,
				Image:         imgid,
				ImageSrc:      imgUrl,
			})
			if err != nil {
				return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
			}
		}

		result = append(result, artist)
	}

	return result, nil
}

func (s *CatalogService) matchArtistsByMBID(ctx context.Context, opts AssociateArtistsOpts, existing []*models.Artist) ([]*models.Artist, error) {
	var result []*models.Artist

	for _, id := range opts.ArtistMbzIDs {
		if artistExistsByMbzID(id, existing) || artistExistsByMbzID(id, result) {
			continue
		}
		if id == uuid.Nil {
			return s.matchArtistsByNames(ctx, opts.ArtistNames, result, opts)
		}
		a, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{
			MusicBrainzID: id,
		})
		if err == nil {
			result = append(result, a)
			continue
		}
		if !errors.Is(err, db.ErrNotFound) {
			return nil, err
		}

		if len(opts.ArtistNames) < 1 {
			opts.ArtistNames = slices.Concat(opts.ArtistNames, ParseArtists(opts.ArtistName, opts.TrackTitle, resolveArtistSeparators(opts.ArtistSeparators)))
		}

		a, err = s.resolveAliasOrCreateArtist(ctx, id, opts.ArtistNames, opts)
		if err != nil {
			return s.matchArtistsByNames(ctx, opts.ArtistNames, result, opts)
		}

		result = append(result, a)
	}

	return result, nil
}

func (s *CatalogService) resolveAliasOrCreateArtist(ctx context.Context, mbzID uuid.UUID, names []string, opts AssociateArtistsOpts) (*models.Artist, error) {
	if s.MusicBrainz == nil {
		return nil, fmt.Errorf("resolveAliasOrCreateArtist: musicbrainz caller not configured")
	}
	artist, err := s.MusicBrainz.GetArtist(ctx, mbzID)
	if err != nil {
		return nil, fmt.Errorf("resolveAliasOrCreateArtist: %w", err)
	}
	aliases := artist.PrimaryAliases()
	country := artist.CountryCode()
	countryOpts, resolution := artistResolutionFields(mbzID, country, db.InformationSourceMusicBrainz)

	for _, alias := range aliases {
		a, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{
			Name: alias,
		})
		if err == nil && (a.MbzID == nil || *a.MbzID == uuid.Nil) {
			a.MbzID = &mbzID
			if updateErr := s.Repository.UpdateArtist(ctx, artistResolutionUpdate(a.ID, mbzID, country, db.InformationSourceMusicBrainz)); updateErr != nil {
				return nil, fmt.Errorf("resolveAliasOrCreateArtist: %w", updateErr)
			}
			if saveAliasErr := s.Repository.SaveArtistAliases(ctx, a.ID, aliases, "MusicBrainz"); saveAliasErr != nil {
				return nil, fmt.Errorf("resolveAliasOrCreateArtist: %w", saveAliasErr)
			}
			return a, nil
		}
	}

	canonical := aliases[0]
	for _, alias := range aliases {
		for _, name := range names {
			if strings.EqualFold(alias, name) {
				canonical = alias
				break
			}
		}
	}

	var imgid uuid.UUID
	imgUrl, err := s.getArtistImage(ctx, ports.ArtistImageOpts{
		Aliases: aliases,
	})
	if err == nil && imgUrl != "" {
		imgid = uuid.New()
		if !opts.SkipCacheImage && s.ImageCache != nil {
			_ = s.ImageCache.DownloadImage(ctx, imgid, imgUrl)
		}
	}

	u, err := s.Repository.SaveArtist(ctx, db.SaveArtistOpts{
		MusicBrainzID: mbzID,
		Name:          canonical,
		Aliases:       aliases,
		Image:         imgid,
		ImageSrc:      imgUrl,
		Country:       countryOpts,
		Resolution:    resolution,
	})
	if err != nil {
		return nil, fmt.Errorf("resolveAliasOrCreateArtist: %w", err)
	}
	return u, nil
}

func artistResolutionFields(mbid uuid.UUID, country string, source db.InformationSource) (models.ArtistCountry, models.ArtistResolution) {
	return artistCountryFor(country, source), artistResolutionForCountry(country, mbid != uuid.Nil)
}

func artistResolutionUpdate(id int32, mbid uuid.UUID, country string, source db.InformationSource) db.UpdateArtistOpts {
	countryOpts, resolution := artistResolutionFields(mbid, country, source)
	return db.UpdateArtistOpts{
		ID:                   id,
		MusicBrainzID:        mbid,
		Country:              countryOpts,
		Resolution:           resolution,
		ResolutionCandidates: clearResolutionCandidates(),
	}
}

func artistPendingUpdate(id int32, mbid uuid.UUID) db.UpdateArtistOpts {
	return db.UpdateArtistOpts{
		ID:                   id,
		MusicBrainzID:        mbid,
		Resolution:           models.ArtistResolution{Status: models.ArtistResolutionPending},
		ResolutionCandidates: clearResolutionCandidates(),
	}
}

func clearResolutionCandidates() *db.ResolutionCandidatesUpdate {
	return &db.ResolutionCandidatesUpdate{Clear: true}
}

func artistCountryFor(country string, source db.InformationSource) models.ArtistCountry {
	if country == "" {
		return models.ArtistCountry{}
	}
	return models.ArtistCountry{Country: country, Source: source}
}

func artistResolutionForCountry(country string, hasMBID bool) models.ArtistResolution {
	if country == "" {
		return artistResolutionNeedsReview(models.ArtistResolutionReasonNoCountry)
	}
	if !hasMBID {
		return models.ArtistResolution{Status: models.ArtistResolutionPending}
	}
	return models.ArtistResolution{Status: models.ArtistResolutionResolved}
}

func artistResolutionNeedsReview(reason models.ArtistResolutionReason) models.ArtistResolution {
	return models.ArtistResolution{
		Status: models.ArtistResolutionNeedsReview,
		Reason: &reason,
	}
}

func (s *CatalogService) matchArtistsByNames(ctx context.Context, names []string, existing []*models.Artist, opts AssociateArtistsOpts) ([]*models.Artist, error) {
	var result []*models.Artist

	for _, name := range names {
		if artistExists(name, existing) || artistExists(name, result) {
			continue
		}
		a, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{
			Name: name,
		})
		if err == nil {
			result = append(result, a)
			continue
		}
		if errors.Is(err, db.ErrNotFound) {
			var imgid uuid.UUID
			imgUrl, err := s.getArtistImage(ctx, ports.ArtistImageOpts{
				Aliases: []string{name},
			})
			if err == nil && imgUrl != "" {
				imgid = uuid.New()
				if !opts.SkipCacheImage && s.ImageCache != nil {
					_ = s.ImageCache.DownloadImage(ctx, imgid, imgUrl)
				}
			}
			a, err = s.Repository.SaveArtist(ctx, db.SaveArtistOpts{Name: name, Image: imgid, ImageSrc: imgUrl})
			if err != nil {
				return nil, fmt.Errorf("matchArtistsByNames: %w", err)
			}
			result = append(result, a)
		} else {
			return nil, fmt.Errorf("matchArtistsByNames: %w", err)
		}
	}
	return result, nil
}

func artistExists(name string, artists []*models.Artist) bool {
	for _, a := range artists {
		allAliases := append(a.Aliases, a.Name)
		for _, alias := range allAliases {
			if strings.EqualFold(name, alias) {
				return true
			}
		}
	}
	return false
}
func artistExistsByMbzID(id uuid.UUID, artists []*models.Artist) bool {
	for _, a := range artists {
		if a.MbzID != nil && *a.MbzID == id {
			return true
		}
	}
	return false
}
