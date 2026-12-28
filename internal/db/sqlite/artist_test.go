package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func aliasMap(aliases []models.Alias) map[string]models.Alias {
	m := make(map[string]models.Alias, len(aliases))
	for _, a := range aliases {
		m[a.Alias] = a
	}
	return m
}

func TestSaveArtistWithAliases(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:    "  Artist  ",
		Aliases: []string{"Alias One", " Alias Two ", "Alias One", "Artist"},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"Alias One", " Alias Two ", "Alias One", "Artist"}, artist.Aliases)

	aliases, err := s.GetAllArtistAliases(ctx, artist.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 3)
	byName := aliasMap(aliases)
	assert.Equal(t, "Canonical", byName["Artist"].Source)
	assert.True(t, byName["Artist"].Primary)
	assert.Equal(t, "MusicBrainz", byName["Alias One"].Source)
	assert.False(t, byName["Alias One"].Primary)
	assert.Equal(t, "MusicBrainz", byName["Alias Two"].Source)
	assert.False(t, byName["Alias Two"].Primary)

	require.NoError(t, s.SaveArtistAliases(ctx, artist.ID, []string{"Manual Alias", "Alias One"}, "Manual"))
	aliases, err = s.GetAllArtistAliases(ctx, artist.ID)
	require.NoError(t, err)
	require.Len(t, aliases, 4)
	assert.Equal(t, "Manual", aliasMap(aliases)["Manual Alias"].Source)
}

func TestSaveArtistAliasFailureRollsBack(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:    "Broken",
		Aliases: []string{"Valid", "   "},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "blank")
	assert.Nil(t, artist)

	count, err := s.Count(`SELECT COUNT(*) FROM artists`)
	require.NoError(t, err)
	assert.Zero(t, count)
	count, err = s.Count(`SELECT COUNT(*) FROM artist_aliases`)
	require.NoError(t, err)
	assert.Zero(t, count)
}

func TestArtistErrorConsistency(t *testing.T) {
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	ctx := context.Background()

	mbid := uuid.New()
	first, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "First", MusicBrainzID: mbid})
	require.NoError(t, err)
	_, err = s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Duplicate", MusicBrainzID: mbid})
	require.ErrorIs(t, err, db.ErrConflict)

	second, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Second"})
	require.NoError(t, err)

	otherMbid := uuid.New()
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: second.ID, MusicBrainzID: otherMbid}))
	require.ErrorIs(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: first.ID, MusicBrainzID: otherMbid}), db.ErrConflict)
	require.ErrorIs(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: 999, MusicBrainzID: uuid.New()}), db.ErrNotFound)

	require.ErrorIs(t, s.DeleteArtist(ctx, 999), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteArtistAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SetPrimaryArtistAlias(ctx, first.ID, "missing"), db.ErrNotFound)
	require.ErrorIs(t, s.SaveArtistAliases(ctx, 999, []string{"alias"}, "Manual"), db.ErrNotFound)
	require.ErrorIs(t, s.SetPrimaryAlbumArtist(ctx, 999, first.ID, true), db.ErrNotFound)
	require.ErrorIs(t, s.SetPrimaryTrackArtist(ctx, 999, first.ID, true), db.ErrNotFound)
	require.ErrorIs(t, s.MergeArtists(ctx, 999, first.ID, false, false), db.ErrNotFound)
	require.ErrorIs(t, s.MergeArtists(ctx, first.ID, 999, false, false), db.ErrNotFound)
	selfErr := s.MergeArtists(ctx, first.ID, first.ID, false, false)
	require.ErrorIs(t, selfErr, db.ErrInvalidInput)
	assert.Contains(t, selfErr.Error(), "source and target artists must differ")
}
