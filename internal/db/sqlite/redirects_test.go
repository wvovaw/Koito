package sqlite

import (
	"context"
	"testing"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/stretchr/testify/require"
)

func newRedirectTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (1)`))
	require.NoError(t, s.Exec(`INSERT INTO tracks(id, release_id) VALUES (1,1),(2,1),(3,1)`))
	require.NoError(t, s.Exec(`
		INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES
		(1, 'No Quarter', 'Canonical', 1),
		(2, 'No Quarter (salival)', 'Canonical', 1),
		(3, 'Other Track', 'Canonical', 1)`))
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (1)`))
	require.NoError(t, s.Exec(`
		INSERT INTO artist_aliases(artist_id, alias, source, is_primary)
		VALUES (1, 'Tool', 'Canonical', 1)`))
	require.NoError(t, s.Exec(`
		INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES
		(1,1,1),(1,2,1),(1,3,1)`))
	require.NoError(t, s.Exec(`
		INSERT INTO listens(track_id, listened_at, user_id, client)
		VALUES (1, 100, 1, '')`))
	return s
}

func TestTrackRedirectsCRUDAndMatching(t *testing.T) {
	s := newRedirectTestDB(t)
	ctx := context.Background()

	wildcard, err := s.SaveTrackRedirect(ctx, db.SaveTrackRedirectOpts{
		SourceArtist:  "Tool",
		SourceTitle:   "No Quarter (salival)",
		TargetTrackID: 1,
		Origin:        "manual",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), wildcard.TargetTrackID)

	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"tool"},
		Title:       "  no quarter (SALIVAL) ",
		Album:       "Salival",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID)

	specific, err := s.SaveTrackRedirect(ctx, db.SaveTrackRedirectOpts{
		SourceArtist:  "Tool",
		SourceTitle:   "No Quarter (salival)",
		SourceAlbum:   "Salival",
		TargetTrackID: 2,
		Origin:        "manual",
	})
	require.NoError(t, err)
	require.Equal(t, int32(2), specific.TargetTrackID)

	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "No Quarter (salival)",
		Album:       "Salival",
	})
	require.NoError(t, err)
	require.Equal(t, int32(2), found.TargetTrackID, "album-specific rule should win")

	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "No Quarter (salival)",
		Album:       "Another Album",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID, "album wildcard should still match")

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 2)

	require.NoError(t, s.SetTrackRedirectEnabled(ctx, specific.ID, false))
	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "No Quarter (salival)",
		Album:       "Salival",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID, "disabled rule should be skipped")

	require.NoError(t, s.DeleteTrackRedirect(ctx, specific.ID))
	_, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		Title: "No Quarter (salival)",
		Album: "unknown",
	})
	require.ErrorIs(t, err, db.ErrNotFound, "non-matching album should not match wildcard rule for empty artist candidates")

	require.ErrorIs(t, s.SetTrackRedirectEnabled(ctx, 999999, true), db.ErrNotFound)
	require.ErrorIs(t, s.DeleteTrackRedirect(ctx, 999999), db.ErrNotFound)
}

func TestMergeTracksCreatesAndRetargetsRedirects(t *testing.T) {
	s := newRedirectTestDB(t)
	ctx := context.Background()

	existing, err := s.SaveTrackRedirect(ctx, db.SaveTrackRedirectOpts{
		SourceArtist:  "Tool",
		SourceTitle:   "Earlier Source",
		TargetTrackID: 2,
		Origin:        "manual",
	})
	require.NoError(t, err)

	conflicts, err := s.MergeTracks(ctx, 2, 1, true)
	require.NoError(t, err)
	require.Zero(t, conflicts)

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)

	bySource := make(map[string]int32)
	for _, redirect := range redirects {
		bySource[redirect.SourceTitle] = redirect.TargetTrackID
	}
	require.Equal(t, int32(1), bySource["Earlier Source"])
	require.Equal(t, int32(1), bySource["No Quarter (salival)"])
	require.Equal(t, existing.ID, findRedirectID(redirects, "Earlier Source"))

	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "No Quarter (salival)",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID)

	var sourceTrackExists bool
	require.NoError(t, s.QueryRow(`SELECT EXISTS(SELECT 1 FROM tracks WHERE id = 2)`).Scan(&sourceTrackExists))
	require.False(t, sourceTrackExists)
}

func findRedirectID(redirects []*models.TrackRedirect, sourceTitle string) int32 {
	for _, redirect := range redirects {
		if redirect.SourceTitle == sourceTitle {
			return redirect.ID
		}
	}
	return 0
}
