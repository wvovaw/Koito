package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/utils"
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

	insertTrackRedirect(t, s, "Tool", "No Quarter (salival)", "", 1, true)

	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"tool"},
		Title:       "  no quarter (SALIVAL) ",
		Album:       "Salival",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID)

	specificID := insertTrackRedirect(t, s, "Tool", "No Quarter (salival)", "Salival", 2, true)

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

	require.NoError(t, s.SetTrackRedirectEnabled(ctx, specificID, false))
	found, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Tool"},
		Title:       "No Quarter (salival)",
		Album:       "Salival",
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), found.TargetTrackID, "disabled rule should be skipped")

	require.NoError(t, s.DeleteTrackRedirect(ctx, specificID))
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

	existingID := insertTrackRedirect(t, s, "Tool", "Earlier Source", "", 2, true)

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
	require.Equal(t, existingID, findRedirectID(redirects, "Earlier Source"))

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

func TestMergeTracksDoesNotReenableDisabledRedirect(t *testing.T) {
	s := newRedirectTestDB(t)
	ctx := context.Background()

	insertTrackRedirect(t, s, "Tool", "No Quarter (salival)", "", 3, false)

	_, err := s.MergeTracks(ctx, 2, 1, true)
	require.NoError(t, err)

	var enabled int
	require.NoError(t, s.QueryRow(`
		SELECT enabled FROM track_redirects
		WHERE source_title = 'no quarter (salival)' AND target_track_id = 1`).Scan(&enabled))
	require.Zero(t, enabled, "merge must not re-enable a redirect disabled by the user")
}

func TestDeleteTrackCascadesRedirects(t *testing.T) {
	s := newRedirectTestDB(t)
	ctx := context.Background()

	insertTrackRedirect(t, s, "Tool", "No Quarter (salival)", "", 1, true)

	require.NoError(t, s.DeleteTrack(ctx, 1))

	count, err := s.Count(`SELECT COUNT(*) FROM track_redirects WHERE target_track_id = 1`)
	require.NoError(t, err)
	require.Zero(t, count, "deleting the target track must remove its redirects")
}

func insertTrackRedirect(t *testing.T, s *Sqlite, artist, title, album string, target int32, enabled bool) int32 {
	t.Helper()
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	require.NoError(t, s.Exec(`
		INSERT INTO track_redirects (
			source_artist, source_title, source_album,
			display_artist, display_title, display_album,
			target_track_id, origin, enabled, created_at
		) VALUES (?,?,?,?,?,?,?,'test',?,100)`,
		utils.NormalizeName(artist), utils.NormalizeName(title), utils.NormalizeName(album),
		artist, title, album, target, enabledInt))
	var id int32
	require.NoError(t, s.QueryRow(
		`SELECT id FROM track_redirects WHERE source_artist = ? AND source_title = ? AND source_album = ?`,
		utils.NormalizeName(artist), utils.NormalizeName(title), utils.NormalizeName(album),
	).Scan(&id))
	return id
}

func findRedirectID(redirects []*models.TrackRedirect, sourceTitle string) int32 {
	for _, redirect := range redirects {
		if redirect.SourceTitle == sourceTitle {
			return redirect.ID
		}
	}
	return 0
}
