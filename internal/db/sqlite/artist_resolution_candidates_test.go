package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func addAmbiguousArtist(t *testing.T, s *Sqlite, id int32, name string) {
	t.Helper()
	addTestArtist(t, s, id, name, nil, nil)
	require.NoError(t, s.Exec(
		`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'ambiguous' WHERE id = ?`,
		id,
	))
}

func TestArtistResolutionCandidatesRoundTrip(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "Artist", nil, nil)

	firstMBID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	secondMBID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	fetchedAt := time.Unix(1760000000, 0).UTC()
	candidates := []models.ArtistResolutionCandidate{
		{
			MbzID:          firstMBID,
			Name:           "Motorama",
			Disambiguation: "Russian band",
			Country:        "RU",
			Area:           "Russia",
			Type:           "Group",
			Gender:         "Male",
			BeginDate:      "2006",
			EndDate:        "2020",
			Ended:          true,
			Score:          100,
			Aliases:        []string{"Моторама", "Motorama"},
		},
		{
			MbzID:     secondMBID,
			Name:      "Motorama Two",
			BeginDate: "2010",
			Score:     95,
		},
	}
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: candidates,
			FetchedAt:  fetchedAt,
		},
	}))

	got, gotFetchedAt, err := s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, fetchedAt, *gotFetchedAt)
	expected := []models.ArtistResolutionCandidate{
		{
			MbzID:          firstMBID,
			Name:           "Motorama",
			Disambiguation: "Russian band",
			Country:        "RU",
			Area:           "Russia",
			Type:           "Group",
			Gender:         "Male",
			BeginDate:      "2006",
			EndDate:        "2020",
			Ended:          true,
			Score:          100,
			Aliases:        []string{"Моторама", "Motorama"},
			Position:       0,
		},
		{
			MbzID:     secondMBID,
			Name:      "Motorama Two",
			BeginDate: "2010",
			Score:     95,
			Aliases:   []string{},
			Position:  1,
		},
	}
	require.Equal(t, expected, got)

	var rowFetchedAt int64
	require.NoError(t, s.QueryRow(
		`SELECT fetched_at FROM artist_resolution_candidates WHERE artist_id = 1 AND mbid = ?`,
		firstMBID.String(),
	).Scan(&rowFetchedAt))
	require.Equal(t, fetchedAt.Unix(), rowFetchedAt)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: 1}))
	got, gotFetchedAt, err = s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, fetchedAt, *gotFetchedAt)
	require.Equal(t, expected, got)

	replacementMBID := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	replacementFetchedAt := time.Unix(1760000100, 0).UTC()
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: replacementMBID, Name: "Replacement", Aliases: []string{}},
			},
			FetchedAt: replacementFetchedAt,
		},
	}))
	got, gotFetchedAt, err = s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, replacementFetchedAt, *gotFetchedAt)
	require.Equal(t, []models.ArtistResolutionCandidate{
		{MbzID: replacementMBID, Name: "Replacement", Aliases: []string{}, Position: 0},
	}, got)

	emptyFetchedAt := time.Unix(1760000200, 0).UTC()
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			FetchedAt: emptyFetchedAt,
		},
	}))
	got, gotFetchedAt, err = s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, emptyFetchedAt, *gotFetchedAt)
	require.NotNil(t, got)
	require.Empty(t, got)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{ID: 1}))
	got, gotFetchedAt, err = s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, emptyFetchedAt, *gotFetchedAt)
	require.Empty(t, got)
}

func TestGetArtistResolutionCandidatesAliasesJSON(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "Artist", nil, nil)
	mbid := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: mbid, Name: "Candidate", Aliases: []string{"Zeta", "Alpha"}},
			},
			FetchedAt: time.Unix(100, 0),
		},
	}))

	for _, raw := range []string{"", "null", "[]", `["Beta","Alpha"]`} {
		t.Run(fmt.Sprintf("raw %q", raw), func(t *testing.T) {
			require.NoError(t, s.Exec(
				`UPDATE artist_resolution_candidates SET aliases_json = ? WHERE artist_id = 1 AND mbid = ?`,
				raw, mbid.String(),
			))
			got, _, err := s.GetArtistResolutionCandidates(ctx, 1)
			require.NoError(t, err)
			require.Len(t, got, 1)
			switch raw {
			case `["Beta","Alpha"]`:
				require.Equal(t, []string{"Beta", "Alpha"}, got[0].Aliases)
			default:
				require.NotNil(t, got[0].Aliases)
				require.Empty(t, got[0].Aliases)
			}
		})
	}
}

func TestUpdateArtistResolutionCandidatesClear(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addAmbiguousArtist(t, s, 1, "Artist")
	mbid := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: mbid, Name: "Candidate", Aliases: []string{"Alias"}},
			},
			FetchedAt: time.Unix(100, 0),
		},
	}))

	resolvedMBID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:            1,
		MusicBrainzID: resolvedMBID,
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution:    models.ArtistResolution{Status: models.ArtistResolutionResolved},
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Clear: true,
		},
	}))

	got, fetchedAt, err := s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, fetchedAt)
	require.NotNil(t, got)
	require.Empty(t, got)

	var candidateCount int
	require.NoError(t, s.QueryRow(`SELECT COUNT(*) FROM artist_resolution_candidates WHERE artist_id = 1`).Scan(&candidateCount))
	require.Zero(t, candidateCount)

	country, source, status, reason := artistResolutionState(t, s, 1)
	require.Equal(t, "US", country.String)
	require.Equal(t, "MusicBrainz", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)
	var gotMBID sql.NullString
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id FROM artists WHERE id = 1`).Scan(&gotMBID))
	require.Equal(t, resolvedMBID.String(), gotMBID.String)
}

func TestUpdateArtistResolutionCandidatesAtomicOnError(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addAmbiguousArtist(t, s, 1, "Artist")

	oldMBID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	oldFetchedAt := time.Unix(100, 0).UTC()
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: oldMBID, Name: "Old", Aliases: []string{}},
			},
			FetchedAt: oldFetchedAt,
		},
	}))

	duplicateMBID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	newMBID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	err := s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:            1,
		MusicBrainzID: newMBID,
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution:    models.ArtistResolution{Status: models.ArtistResolutionResolved},
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: duplicateMBID, Name: "First"},
				{MbzID: duplicateMBID, Name: "Duplicate"},
			},
			FetchedAt: time.Unix(200, 0),
		},
	})
	require.ErrorContains(t, err, "UNIQUE constraint failed")

	country, source, status, reason := artistResolutionState(t, s, 1)
	require.False(t, country.Valid)
	require.False(t, source.Valid)
	require.Equal(t, "needs_review", status)
	require.Equal(t, "ambiguous", reason.String)
	var gotMBID sql.NullString
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id FROM artists WHERE id = 1`).Scan(&gotMBID))
	require.False(t, gotMBID.Valid)

	got, gotFetchedAt, err := s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, oldFetchedAt, *gotFetchedAt)
	require.Equal(t, []models.ArtistResolutionCandidate{
		{MbzID: oldMBID, Name: "Old", Aliases: []string{}, Position: 0},
	}, got)
}

func TestUpdateArtistResolutionCandidatesRejectsZeroFetchedAt(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addAmbiguousArtist(t, s, 1, "Artist")

	oldMBID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	oldFetchedAt := time.Unix(100, 0).UTC()
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: oldMBID, Name: "Old", Aliases: []string{}},
			},
			FetchedAt: oldFetchedAt,
		},
	}))

	newMBID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	err := s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:            1,
		MusicBrainzID: newMBID,
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution:    models.ArtistResolution{Status: models.ArtistResolutionResolved},
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), Name: "New"},
			},
		},
	})
	require.ErrorContains(t, err, "fetched at must be set")

	country, source, status, reason := artistResolutionState(t, s, 1)
	require.False(t, country.Valid)
	require.False(t, source.Valid)
	require.Equal(t, "needs_review", status)
	require.Equal(t, "ambiguous", reason.String)
	var gotMBID sql.NullString
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id FROM artists WHERE id = 1`).Scan(&gotMBID))
	require.False(t, gotMBID.Valid)

	got, gotFetchedAt, err := s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.NotNil(t, gotFetchedAt)
	require.Equal(t, oldFetchedAt, *gotFetchedAt)
	require.Equal(t, []models.ArtistResolutionCandidate{
		{MbzID: oldMBID, Name: "Old", Aliases: []string{}, Position: 0},
	}, got)
}

func TestDeleteArtistCascadesResolutionCandidates(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "Artist", nil, nil)
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 1,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			Candidates: []models.ArtistResolutionCandidate{
				{MbzID: uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"), Name: "First"},
				{MbzID: uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"), Name: "Second"},
			},
			FetchedAt: time.Unix(100, 0),
		},
	}))

	require.NoError(t, s.DeleteArtist(ctx, 1))
	count, err := s.Count(`SELECT COUNT(*) FROM artist_resolution_candidates`)
	require.NoError(t, err)
	require.Zero(t, count)

	_, _, err = s.GetArtistResolutionCandidates(ctx, 1)
	require.ErrorIs(t, err, db.ErrNotFound)
}

func TestGetArtistResolutionCandidatesNotFoundAndEmpty(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()

	_, _, err := s.GetArtistResolutionCandidates(ctx, 999)
	require.ErrorIs(t, err, db.ErrNotFound)

	addTestArtist(t, s, 1, "Artist", nil, nil)
	got, fetchedAt, err := s.GetArtistResolutionCandidates(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, fetchedAt)
	require.NotNil(t, got)
	require.Empty(t, got)
}

func TestArtistsMissingResolutionCandidates(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	for i := 1; i <= 55; i++ {
		addAmbiguousArtist(t, s, int32(i), fmt.Sprintf("Ambiguous %d", i))
	}
	addTestTrack(t, s, 1000, 1)
	addTestListen(t, s, 1000, 100)
	addTestListen(t, s, 1000, 101)
	firstMBID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = ? WHERE id = 1`, firstMBID.String()))
	require.NoError(t, s.Exec(`UPDATE artists SET country = 'GB', country_source = 'Search' WHERE id = 2`))

	addAmbiguousArtist(t, s, 60, "Filled")
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_candidates_fetched_at = 100 WHERE id = 60`))
	addTestArtist(t, s, 61, "Not Found", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'not_found' WHERE id = 61`))
	addTestArtist(t, s, 62, "No Country", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'no_country' WHERE id = 62`))
	addTestArtist(t, s, 63, "Pending", nil, nil)
	addTestArtist(t, s, 64, "Resolved", "US", "MusicBrainz")

	first, err := s.ArtistsMissingResolutionCandidates(ctx, 0)
	require.NoError(t, err)
	require.Len(t, first, 50)
	require.Equal(t, int32(1), first[0].ID)
	require.Equal(t, "Ambiguous 1", first[0].Name)
	require.NotNil(t, first[0].MbzID)
	require.Equal(t, firstMBID.String(), first[0].MbzID.String())
	require.Equal(t, int64(2), first[0].ListenCount)
	require.Equal(t, int32(2), first[1].ID)
	require.Equal(t, "GB", first[1].Country)
	require.Equal(t, models.InformationSourceSearch, first[1].Source)
	for i, artist := range first {
		require.Equal(t, int32(i+1), artist.ID)
	}
	require.Equal(t, int32(50), first[len(first)-1].ID)

	second, err := s.ArtistsMissingResolutionCandidates(ctx, 50)
	require.NoError(t, err)
	require.Len(t, second, 5)
	for i, artist := range second {
		require.Equal(t, int32(51+i), artist.ID)
	}

	none, err := s.ArtistsMissingResolutionCandidates(ctx, 55)
	require.NoError(t, err)
	require.Empty(t, none)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID: 55,
		ResolutionCandidates: &db.ResolutionCandidatesUpdate{
			FetchedAt: time.Unix(100, 0),
		},
	}))
	none, err = s.ArtistsMissingResolutionCandidates(ctx, 54)
	require.NoError(t, err)
	require.Empty(t, none)
}
