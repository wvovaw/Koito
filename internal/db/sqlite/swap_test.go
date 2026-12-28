package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func newSwapTestDB(t *testing.T) (*Sqlite, int32, int32, *modelsArtistStub) {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	wrong, err := s.SaveArtist(context.Background(), db.SaveArtistOpts{Name: "Song Name"})
	require.NoError(t, err)
	album, err := s.SaveAlbum(context.Background(), db.SaveAlbumOpts{
		Title:     "Band Name",
		ArtistIDs: []int32{wrong.ID},
	})
	require.NoError(t, err)
	track, err := s.SaveTrack(context.Background(), db.SaveTrackOpts{
		Title:     "Band Name",
		AlbumID:   album.ID,
		ArtistIDs: []int32{wrong.ID},
		Duration:  180,
	})
	require.NoError(t, err)
	require.NoError(t, s.SaveListen(context.Background(), db.SaveListenOpts{
		TrackID: track.ID,
		Time:    time.Unix(1000, 0),
		UserID:  1,
	}))
	return s, wrong.ID, track.ID, &modelsArtistStub{albumID: album.ID}
}

type modelsArtistStub struct {
	albumID int32
}

func TestSwapTrackTitleArtistSwapsInPlaceAndCreatesRedirect(t *testing.T) {
	s, wrongArtistID, trackID, meta := newSwapTestDB(t)
	ctx := context.Background()
	mbid := uuid.New()
	require.NoError(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{ID: trackID, MusicBrainzID: mbid}))

	orphanArtist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Unrelated Orphan Artist"})
	require.NoError(t, err)
	orphanTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Unrelated Orphan",
		AlbumID:   meta.albumID,
		ArtistIDs: []int32{orphanArtist.ID},
	})
	require.NoError(t, err)

	require.NoError(t, s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true}))

	track, err := s.GetTrack(ctx, db.GetTrackOpts{ID: trackID})
	require.NoError(t, err)
	assert.Equal(t, "Song Name", track.Title)
	assert.Nil(t, track.MbzID)
	require.Len(t, track.Artists, 1)
	assert.Equal(t, "Band Name", track.Artists[0].Name)
	assert.NotEqual(t, wrongArtistID, track.Artists[0].ID)
	assert.Equal(t, int64(1), track.ListenCount)

	listenCount, err := s.Count(`SELECT COUNT(*) FROM listens WHERE track_id = ?`, trackID)
	require.NoError(t, err)
	assert.Equal(t, 1, listenCount)

	_, err = s.GetArtist(ctx, db.GetArtistOpts{ID: wrongArtistID})
	require.ErrorIs(t, err, db.ErrNotFound)

	newArtist, err := s.GetArtist(ctx, db.GetArtistOpts{Name: "Band Name"})
	require.NoError(t, err)
	assert.Nil(t, newArtist.MbzID)
	assert.Equal(t, "Band Name", newArtist.Name)

	aliases, err := s.GetAllTrackAliases(ctx, trackID)
	require.NoError(t, err)
	require.Len(t, aliases, 2)
	primary := 0
	byAlias := map[string]bool{}
	for _, alias := range aliases {
		byAlias[alias.Alias] = alias.Primary
		if alias.Primary {
			primary++
		}
	}
	assert.Equal(t, 1, primary)
	assert.True(t, byAlias["Song Name"])
	assert.False(t, byAlias["Band Name"])

	var releasePrimaryArtist int32
	require.NoError(t, s.QueryRow(`
		SELECT artist_id FROM artist_releases WHERE release_id = ? AND is_primary = 1`,
		meta.albumID).Scan(&releasePrimaryArtist))
	assert.Equal(t, newArtist.ID, releasePrimaryArtist)

	oldReleaseCount, err := s.Count(
		`SELECT COUNT(*) FROM artist_releases WHERE artist_id = ? AND release_id = ?`,
		wrongArtistID, meta.albumID)
	require.NoError(t, err)
	assert.Zero(t, oldReleaseCount)

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 1)
	assert.Equal(t, "Song Name", redirects[0].SourceArtist)
	assert.Equal(t, "Band Name", redirects[0].SourceTitle)
	var sourceArtist, sourceTitle string
	require.NoError(t, s.QueryRow(`
		SELECT source_artist, source_title FROM track_redirects WHERE id = ?`,
		redirects[0].ID).Scan(&sourceArtist, &sourceTitle))
	assert.Equal(t, "song name", sourceArtist)
	assert.Equal(t, "band name", sourceTitle)
	assert.Empty(t, redirects[0].SourceAlbum)
	assert.Equal(t, trackID, redirects[0].TargetTrackID)
	assert.Equal(t, "swap", redirects[0].Origin)
	assert.True(t, redirects[0].Enabled)

	found, err := s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Song Name"},
		Title:       "Band Name",
		Album:       "Any Album",
	})
	require.NoError(t, err)
	assert.Equal(t, trackID, found.TargetTrackID)

	orphanExists, err := s.RowExists(`SELECT EXISTS(SELECT 1 FROM tracks WHERE id = ?)`, orphanTrack.ID)
	require.NoError(t, err)
	assert.True(t, orphanExists)
	orphanArtistExists, err := s.RowExists(`SELECT EXISTS(SELECT 1 FROM artists WHERE id = ?)`, orphanArtist.ID)
	require.NoError(t, err)
	assert.True(t, orphanArtistExists)
}

func TestSwapTrackTitleArtistReusesExistingArtistAndKeepsUsedOldArtist(t *testing.T) {
	s, wrongArtistID, trackID, meta := newSwapTestDB(t)
	ctx := context.Background()
	mbid := uuid.New()
	require.NoError(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{ID: trackID, MusicBrainzID: mbid}))

	otherTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Other Song",
		AlbumID:   meta.albumID,
		ArtistIDs: []int32{wrongArtistID},
	})
	require.NoError(t, err)
	existing, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Band Name Canonical"})
	require.NoError(t, err)
	require.NoError(t, s.SaveArtistAliases(ctx, existing.ID, []string{"Band Name"}, "Manual"))

	require.NoError(t, s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: false}))

	track, err := s.GetTrack(ctx, db.GetTrackOpts{ID: trackID})
	require.NoError(t, err)
	assert.Equal(t, "Song Name", track.Title)
	require.NotNil(t, track.MbzID)
	assert.Equal(t, mbid, *track.MbzID)
	require.Len(t, track.Artists, 1)
	assert.Equal(t, existing.ID, track.Artists[0].ID)
	assert.Equal(t, "Band Name Canonical", track.Artists[0].Name)

	oldArtist, err := s.GetArtist(ctx, db.GetArtistOpts{ID: wrongArtistID})
	require.NoError(t, err)
	assert.Equal(t, "Song Name", oldArtist.Name)

	other, err := s.GetTrack(ctx, db.GetTrackOpts{ID: otherTrack.ID})
	require.NoError(t, err)
	require.Len(t, other.Artists, 1)
	assert.Equal(t, wrongArtistID, other.Artists[0].ID)

	var oldReleasePrimary int
	require.NoError(t, s.QueryRow(`
		SELECT is_primary FROM artist_releases WHERE artist_id = ? AND release_id = ?`,
		wrongArtistID, meta.albumID).Scan(&oldReleasePrimary))
	assert.Zero(t, oldReleasePrimary)

	var newReleasePrimary int
	require.NoError(t, s.QueryRow(`
		SELECT is_primary FROM artist_releases WHERE artist_id = ? AND release_id = ?`,
		existing.ID, meta.albumID).Scan(&newReleasePrimary))
	assert.Equal(t, 1, newReleasePrimary)

	artistCount, err := s.Count(`SELECT COUNT(*) FROM artists`)
	require.NoError(t, err)
	assert.Equal(t, 2, artistCount)
}

func TestSwapTrackTitleArtistWithMultipleArtistsAndOldArtistEdgeCases(t *testing.T) {
	s, wrongArtistID, trackID, meta := newSwapTestDB(t)
	ctx := context.Background()
	secondary, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Feat Artist"})
	require.NoError(t, err)
	require.NoError(t, s.UpdateTrack(ctx, db.UpdateTrackOpts{
		ID:         trackID,
		AddArtists: []int32{secondary.ID},
	}))
	require.NoError(t, s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true}))

	var newPrimaryID int32
	require.NoError(t, s.QueryRow(`
		SELECT at.artist_id FROM artist_tracks at
		JOIN artist_aliases aa ON aa.artist_id = at.artist_id AND aa.alias = 'Band Name' AND aa.is_primary = 1
		WHERE at.track_id = ? AND at.is_primary = 1`, trackID).Scan(&newPrimaryID))
	assert.NotEqual(t, wrongArtistID, newPrimaryID)

	rows, err := s.Count(`SELECT COUNT(*) FROM artist_tracks WHERE track_id = ?`, trackID)
	require.NoError(t, err)
	assert.Equal(t, 2, rows)

	var secondaryPrimary int
	require.NoError(t, s.QueryRow(`
		SELECT is_primary FROM artist_tracks WHERE track_id = ? AND artist_id = ?`,
		trackID, secondary.ID).Scan(&secondaryPrimary))
	assert.Zero(t, secondaryPrimary)

	_, err = s.GetArtist(ctx, db.GetArtistOpts{ID: wrongArtistID})
	require.ErrorIs(t, err, db.ErrNotFound)

	var releaseArtistCount int
	require.NoError(t, s.QueryRow(`
		SELECT COUNT(*) FROM artist_releases WHERE release_id = ?`, meta.albumID).Scan(&releaseArtistCount))
	assert.Equal(t, 2, releaseArtistCount)
}

func TestSwapTrackTitleArtistDoesNotReenableDisabledRedirect(t *testing.T) {
	s, _, trackID, meta := newSwapTestDB(t)
	ctx := context.Background()
	otherTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Other Song",
		AlbumID:   meta.albumID,
		ArtistIDs: []int32{1},
	})
	require.NoError(t, err)
	redirectID := insertTrackRedirect(t, s, "Song Name", "Band Name", "", otherTrack.ID, false)

	require.NoError(t, s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true}))

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 1)
	assert.Equal(t, redirectID, redirects[0].ID)
	assert.False(t, redirects[0].Enabled)
	assert.Equal(t, trackID, redirects[0].TargetTrackID)
	assert.Equal(t, "swap", redirects[0].Origin)

	_, err = s.FindTrackRedirect(ctx, db.FindTrackRedirectOpts{
		ArtistNames: []string{"Song Name"},
		Title:       "Band Name",
	})
	require.ErrorIs(t, err, db.ErrNotFound)
}

func TestSwapTrackTitleArtistUpdatesEnabledRedirectTarget(t *testing.T) {
	s, _, trackID, meta := newSwapTestDB(t)
	ctx := context.Background()
	otherTrack, err := s.SaveTrack(ctx, db.SaveTrackOpts{
		Title:     "Other Song",
		AlbumID:   meta.albumID,
		ArtistIDs: []int32{1},
	})
	require.NoError(t, err)
	redirectID := insertTrackRedirect(t, s, "Song Name", "Band Name", "", otherTrack.ID, true)

	require.NoError(t, s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true}))

	redirects, err := s.ListTrackRedirects(ctx)
	require.NoError(t, err)
	require.Len(t, redirects, 1)
	assert.Equal(t, redirectID, redirects[0].ID)
	assert.True(t, redirects[0].Enabled)
	assert.Equal(t, trackID, redirects[0].TargetTrackID)
	assert.Equal(t, "swap", redirects[0].Origin)
}

func TestSwapTrackTitleArtistValidation(t *testing.T) {
	ctx := context.Background()
	t.Run("missing track", func(t *testing.T) {
		s, _, _, _ := newSwapTestDB(t)
		err := s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: 999, ClearMBID: true})
		require.ErrorIs(t, err, db.ErrNotFound)
	})

	t.Run("same normalized title and artist", func(t *testing.T) {
		s, err := NewInMemory()
		require.NoError(t, err)
		t.Cleanup(func() { s.Close(ctx) })
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Same Name"})
		require.NoError(t, err)
		album, err := s.SaveAlbum(ctx, db.SaveAlbumOpts{Title: "Album", ArtistIDs: []int32{artist.ID}})
		require.NoError(t, err)
		track, err := s.SaveTrack(ctx, db.SaveTrackOpts{
			Title:     " same   name ",
			AlbumID:   album.ID,
			ArtistIDs: []int32{artist.ID},
		})
		require.NoError(t, err)
		err = s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: track.ID, ClearMBID: true})
		require.ErrorIs(t, err, db.ErrInvalidInput)
	})

	t.Run("missing primary title", func(t *testing.T) {
		s, _, trackID, _ := newSwapTestDB(t)
		require.NoError(t, s.Exec(`UPDATE track_aliases SET is_primary = 0 WHERE track_id = ?`, trackID))
		err := s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true})
		require.ErrorIs(t, err, db.ErrInvalidInput)
	})

	t.Run("missing primary artist", func(t *testing.T) {
		s, _, trackID, _ := newSwapTestDB(t)
		require.NoError(t, s.Exec(`UPDATE artist_tracks SET is_primary = 0 WHERE track_id = ?`, trackID))
		err := s.SwapTrackTitleArtist(ctx, db.SwapTrackTitleArtistOpts{ID: trackID, ClearMBID: true})
		require.ErrorIs(t, err, db.ErrInvalidInput)
	})
}
