package mbz

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// implements a mock caller

type MbzMockCaller struct {
	Artists        map[uuid.UUID]*MusicBrainzArtist
	ArtistSearches map[string][]*MusicBrainzArtist
	ReleaseGroups  map[uuid.UUID]*MusicBrainzReleaseGroup
	Releases       map[uuid.UUID]*MusicBrainzRelease
	Tracks         map[uuid.UUID]*MusicBrainzTrack
}

func (m *MbzMockCaller) GetReleaseGroup(ctx context.Context, id uuid.UUID) (*MusicBrainzReleaseGroup, error) {
	releaseGroup, exists := m.ReleaseGroups[id]
	if !exists {
		return nil, fmt.Errorf("release group with ID %s not found", id)
	}
	return releaseGroup, nil
}

func (m *MbzMockCaller) GetRelease(ctx context.Context, id uuid.UUID) (*MusicBrainzRelease, error) {
	release, exists := m.Releases[id]
	if !exists {
		return nil, fmt.Errorf("release group with ID %s not found", id)
	}
	return release, nil
}

func (m *MbzMockCaller) GetReleaseTitles(ctx context.Context, RGID uuid.UUID) ([]string, error) {
	rg, exists := m.ReleaseGroups[RGID]
	if !exists {
		return nil, fmt.Errorf("release with ID %s not found", RGID)
	}

	var titles []string
	for _, release := range rg.Releases {
		if !slices.Contains(titles, release.Title) {
			titles = append(titles, release.Title)
		}
	}
	return titles, nil
}

func (m *MbzMockCaller) GetTrack(ctx context.Context, id uuid.UUID) (*MusicBrainzTrack, error) {
	track, exists := m.Tracks[id]
	if !exists {
		return nil, fmt.Errorf("track with ID %s not found", id)
	}
	return track, nil
}

func (m *MbzMockCaller) GetArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error) {
	artist, exists := m.Artists[id]
	if !exists {
		return nil, fmt.Errorf("artist with ID %s not found", id)
	}
	return artist, nil
}

func (m *MbzMockCaller) SearchArtists(ctx context.Context, name string) ([]*MusicBrainzArtist, error) {
	if artists, exists := m.ArtistSearches[name]; exists {
		return artists, nil
	}
	return []*MusicBrainzArtist{}, nil
}

func (m *MbzMockCaller) Shutdown() {}

type MbzErrorCaller struct{}

func (m *MbzErrorCaller) GetReleaseGroup(ctx context.Context, id uuid.UUID) (*MusicBrainzReleaseGroup, error) {
	return nil, fmt.Errorf("error: GetReleaseGroup not implemented")
}

func (m *MbzErrorCaller) GetRelease(ctx context.Context, id uuid.UUID) (*MusicBrainzRelease, error) {
	return nil, fmt.Errorf("error: GetRelease not implemented")
}

func (m *MbzErrorCaller) GetReleaseTitles(ctx context.Context, RGID uuid.UUID) ([]string, error) {
	return nil, fmt.Errorf("error: GetReleaseTitles not implemented")
}

func (m *MbzErrorCaller) GetTrack(ctx context.Context, id uuid.UUID) (*MusicBrainzTrack, error) {
	return nil, fmt.Errorf("error: GetTrack not implemented")
}

func (m *MbzErrorCaller) GetArtist(ctx context.Context, id uuid.UUID) (*MusicBrainzArtist, error) {
	return nil, fmt.Errorf("error: GetArtist not implemented")
}

func (m *MbzErrorCaller) SearchArtists(ctx context.Context, name string) ([]*MusicBrainzArtist, error) {
	return nil, fmt.Errorf("error: SearchArtists not implemented")
}

func (m *MbzErrorCaller) Shutdown() {}
