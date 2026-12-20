package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type AssociateTrackOpts struct {
	ArtistIDs  []int32
	AlbumID    int32
	TrackMbzID uuid.UUID
	TrackName  string
	Duration   int32
}

func (s *CatalogService) AssociateTrack(ctx context.Context, opts AssociateTrackOpts) (*models.Track, error) {
	if opts.TrackName == "" {
		return nil, errors.New("AssociateTrack: missing required parameter 'opts.TrackName'")
	}
	if len(opts.ArtistIDs) < 1 {
		return nil, errors.New("AssociateTrack: at least one artist id must be specified")
	}
	if opts.AlbumID == 0 {
		return nil, errors.New("AssociateTrack: release group id must be specified")
	}
	if opts.TrackMbzID != uuid.Nil {
		return s.matchTrackByMbzID(ctx, opts)
	}
	return s.matchTrackByTrackInfo(ctx, opts)
}

// If no match is found, will call matchTrackByTitleAndArtist and associate the Mbz ID with the result
func (s *CatalogService) matchTrackByMbzID(ctx context.Context, opts AssociateTrackOpts) (*models.Track, error) {
	track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{
		MusicBrainzID: opts.TrackMbzID,
	})
	if err == nil {
		return track, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
	}

	track, err = s.matchTrackByTrackInfo(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("matchTrackByMbzID: %w", err)
	}
	if track.MbzID == nil || *track.MbzID == uuid.Nil {
		err := s.Repository.UpdateTrack(ctx, db.UpdateTrackOpts{
			ID:            track.ID,
			MusicBrainzID: opts.TrackMbzID,
		})
		if err != nil {
			return nil, fmt.Errorf("matchArtistsByMBIDMappings: %w", err)
		}
	}
	track.MbzID = &opts.TrackMbzID
	return track, nil
}

func (s *CatalogService) matchTrackByTrackInfo(ctx context.Context, opts AssociateTrackOpts) (*models.Track, error) {
	track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{
		Title:     opts.TrackName,
		ReleaseID: opts.AlbumID,
		ArtistIDs: opts.ArtistIDs,
	})
	if err == nil {
		return track, nil
	} else if !errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("matchTrackByTrackInfo: %w", err)
	}

	if opts.TrackMbzID != uuid.Nil && s.MusicBrainz != nil {
		mbzTrack, err := s.MusicBrainz.GetTrack(ctx, opts.TrackMbzID)
		if err == nil {
			track, err := s.Repository.GetTrack(ctx, db.GetTrackOpts{
				Title:     mbzTrack.Title,
				ReleaseID: opts.AlbumID,
				ArtistIDs: opts.ArtistIDs,
			})
			if err == nil {
				if track.MbzID == nil || *track.MbzID == uuid.Nil || *track.MbzID == opts.TrackMbzID {
					return track, nil
				}
			}
		}
	}

	t, err := s.Repository.SaveTrack(ctx, db.SaveTrackOpts{
		RecordingMbzID: opts.TrackMbzID,
		AlbumID:        opts.AlbumID,
		Title:          opts.TrackName,
		ArtistIDs:      opts.ArtistIDs,
		Duration:       opts.Duration,
	})
	if err != nil {
		return nil, fmt.Errorf("matchTrackByTrackInfo: %w", err)
	}
	return t, nil
}
