package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

func newArtistCountryTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })

	require.NoError(t, s.Exec(`INSERT INTO users(id, username, password) VALUES (1, 'test', x'00')`))
	require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (1)`))
	return s
}

func addTestArtist(t *testing.T, s *Sqlite, id int32, name string, country, source any) {
	t.Helper()
	status := "pending"
	if country != nil {
		status = "resolved"
	}
	require.NoError(t, s.Exec(`INSERT INTO artists(id, country, country_source, resolution_status) VALUES (?,?,?,?)`, id, country, source, status))
	require.NoError(t, s.Exec(`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (?,?,'Canonical',1)`, id, name))
}

func addTestTrack(t *testing.T, s *Sqlite, id, artistID int32) {
	t.Helper()
	require.NoError(t, s.Exec(`INSERT INTO tracks(id, release_id) VALUES (?,1)`, id))
	require.NoError(t, s.Exec(`INSERT INTO track_aliases(track_id, alias, source, is_primary) VALUES (?,?,'Canonical',1)`, id, fmt.Sprintf("Track %d", id)))
	require.NoError(t, s.Exec(`INSERT INTO artist_tracks(artist_id, track_id, is_primary) VALUES (?,?,1)`, artistID, id))
}

func addTestListen(t *testing.T, s *Sqlite, trackID int32, listenedAt int64) {
	t.Helper()
	require.NoError(t, s.Exec(`INSERT INTO listens(track_id, listened_at, user_id, client) VALUES (?,?,1,'')`, trackID, listenedAt))
}

func artistResolutionState(t *testing.T, s *Sqlite, id int32) (sql.NullString, sql.NullString, string, sql.NullString) {
	t.Helper()
	var country, source, reason sql.NullString
	var status string
	require.NoError(t, s.QueryRow(
		`SELECT country, country_source, resolution_status, resolution_reason FROM artists WHERE id = ?`, id,
	).Scan(&country, &source, &status, &reason))
	return country, source, status, reason
}

func TestSaveArtistCountry(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	searchMbid := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	a, err := s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:          "Tool",
		MusicBrainzID: mbid,
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
	})
	require.NoError(t, err)
	country, source, status, reason := artistResolutionState(t, s, a.ID)
	require.True(t, country.Valid)
	require.Equal(t, "US", country.String)
	require.True(t, source.Valid)
	require.Equal(t, "MusicBrainz", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)

	a, err = s.SaveArtist(ctx, db.SaveArtistOpts{Name: "No Country"})
	require.NoError(t, err)
	country, source, status, reason = artistResolutionState(t, s, a.ID)
	require.False(t, country.Valid, "empty country must be stored as NULL")
	require.False(t, source.Valid, "empty country source must be stored as NULL")
	require.Equal(t, "pending", status)
	require.False(t, reason.Valid)

	a, err = s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:    "Country Without MBID",
		Country: models.ArtistCountry{Country: "GB", Source: db.InformationSourceSearch},
	})
	require.NoError(t, err)
	country, source, status, reason = artistResolutionState(t, s, a.ID)
	require.Equal(t, "GB", country.String)
	require.Equal(t, "Search", source.String)
	require.Equal(t, "pending", status)
	require.False(t, reason.Valid)

	a, err = s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:          "Search",
		MusicBrainzID: searchMbid,
		Country:       models.ArtistCountry{Country: "GB", Source: db.InformationSourceSearch},
	})
	require.NoError(t, err)
	country, source, status, reason = artistResolutionState(t, s, a.ID)
	require.Equal(t, "GB", country.String)
	require.Equal(t, "Search", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)

	noCountryReason := models.ArtistResolutionReasonNoCountry
	a, err = s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:       "Unreviewed",
		Country:    models.ArtistCountry{Source: db.InformationSourceMusicBrainz},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionNeedsReview, Reason: &noCountryReason},
	})
	require.NoError(t, err)
	country, source, status, reason = artistResolutionState(t, s, a.ID)
	require.False(t, country.Valid)
	require.False(t, source.Valid, "country source must not be stored without country")
	require.Equal(t, "needs_review", status)
	require.Equal(t, "no_country", reason.String)

	_, err = s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:       "Invalid Resolved",
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	})
	require.ErrorContains(t, err, "requires country")

	_, err = s.SaveArtist(ctx, db.SaveArtistOpts{
		Name:       "Invalid Resolved Without MBID",
		Country:    models.ArtistCountry{Country: "US"},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	})
	require.ErrorContains(t, err, "requires musicbrainz id")
}

func TestUpdateArtistCountry(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "Tool", nil, nil)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:      1,
		Country: models.ArtistCountry{Country: "GB", Source: db.InformationSourceMusicBrainz},
	}))
	country, source, status, reason := artistResolutionState(t, s, 1)
	require.True(t, country.Valid)
	require.Equal(t, "GB", country.String)
	require.True(t, source.Valid)
	require.Equal(t, "MusicBrainz", source.String)
	require.Equal(t, "pending", status)
	require.False(t, reason.Valid)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:            1,
		MusicBrainzID: uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Country:       models.ArtistCountry{Country: "US"},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "GB", country.String, "empty CountrySource must not change country")
	require.Equal(t, "MusicBrainz", source.String, "empty CountrySource must not change country source")
	require.Equal(t, "pending", status, "empty CountrySource must not change resolution status")
	require.False(t, reason.Valid)
	var mbzID sql.NullString
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id FROM artists WHERE id = 1`).Scan(&mbzID))
	require.Equal(t, "11111111-1111-1111-1111-111111111111", mbzID.String)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:      1,
		Country: models.ArtistCountry{Source: db.InformationSourceSearch},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "GB", country.String, "empty country must preserve known country")
	require.Equal(t, "MusicBrainz", source.String, "empty country must preserve known country source")
	require.Equal(t, "pending", status)
	require.False(t, reason.Valid)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         1,
		Country:    models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "US", country.String)
	require.Equal(t, "MusicBrainz", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)

	noCountryReason := models.ArtistResolutionReasonNoCountry
	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         1,
		Country:    models.ArtistCountry{Source: db.InformationSourceMusicBrainz},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionNeedsReview, Reason: &noCountryReason},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "US", country.String, "review without country must preserve known country")
	require.Equal(t, "MusicBrainz", source.String, "review without country must preserve known country source")
	require.Equal(t, "needs_review", status)
	require.Equal(t, "no_country", reason.String)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         1,
		Country:    models.ArtistCountry{Country: "JP", Source: db.InformationSourceSearch},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "JP", country.String)
	require.Equal(t, "Search", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         1,
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionPending},
	}))
	country, source, status, reason = artistResolutionState(t, s, 1)
	require.Equal(t, "JP", country.String, "pending must preserve known country")
	require.Equal(t, "Search", source.String, "pending must preserve known country source")
	require.Equal(t, "pending", status)
	require.False(t, reason.Valid)
}

func TestUpdateArtistResolvedRequiresMBID(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "No MBID", nil, nil)
	addTestArtist(t, s, 2, "Has MBID", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = ? WHERE id = 2`, "11111111-1111-1111-1111-111111111111"))

	err := s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         1,
		Country:    models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	})
	require.ErrorContains(t, err, "requires musicbrainz id")

	require.NoError(t, s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:         2,
		Country:    models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution: models.ArtistResolution{Status: models.ArtistResolutionResolved},
	}))
	country, source, status, reason := artistResolutionState(t, s, 2)
	require.Equal(t, "US", country.String)
	require.Equal(t, "MusicBrainz", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)
}

func TestUpdateArtistResolutionIsAtomic(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "First", "GB", "MusicBrainz")
	addTestArtist(t, s, 2, "Second", "FR", "Search")
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = ? WHERE id = 1`, "11111111-1111-1111-1111-111111111111"))

	err := s.UpdateArtist(ctx, db.UpdateArtistOpts{
		ID:            2,
		MusicBrainzID: uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Country:       models.ArtistCountry{Country: "US", Source: db.InformationSourceMusicBrainz},
		Resolution:    models.ArtistResolution{Status: models.ArtistResolutionResolved},
	})
	require.ErrorIs(t, err, db.ErrConflict)
	country, source, status, reason := artistResolutionState(t, s, 2)
	require.Equal(t, "FR", country.String)
	require.Equal(t, "Search", source.String)
	require.Equal(t, "resolved", status)
	require.False(t, reason.Valid)
	var mbzID sql.NullString
	require.NoError(t, s.QueryRow(`SELECT musicbrainz_id FROM artists WHERE id = 2`).Scan(&mbzID))
	require.False(t, mbzID.Valid)
}

func TestArtistsPendingResolution(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "Unresolved One", nil, nil)
	addTestArtist(t, s, 2, "Resolved", "GB", "MusicBrainz")
	addTestArtist(t, s, 3, "Needs Review", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'not_found' WHERE id = 3`))
	addTestArtist(t, s, 4, "Unresolved Two", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = ? WHERE id = 4`, "11111111-1111-1111-1111-111111111111"))
	addTestTrack(t, s, 10, 4)
	addTestListen(t, s, 10, 100)
	addTestListen(t, s, 10, 101)
	addTestArtist(t, s, 5, "Pending With Country", "FR", "Search")
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'pending' WHERE id = 5`))

	artists, err := s.ArtistsPendingResolution(ctx, 1)
	require.NoError(t, err)
	require.Len(t, artists, 2)
	require.Equal(t, int32(4), artists[0].ID)
	require.Equal(t, "Unresolved Two", artists[0].Name)
	require.NotNil(t, artists[0].MbzID)
	require.Equal(t, "11111111-1111-1111-1111-111111111111", artists[0].MbzID.String())
	require.Equal(t, int64(2), artists[0].ListenCount)
	require.Equal(t, int32(5), artists[1].ID)

	all, err := s.ArtistsPendingResolution(ctx, 0)
	require.NoError(t, err)
	require.Len(t, all, 3)
	require.Equal(t, int32(1), all[0].ID)
	require.Zero(t, all[0].ListenCount)
	require.Equal(t, int32(4), all[1].ID)
	require.Equal(t, int32(5), all[2].ID)
}

func TestCountArtistsPendingResolution(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	addTestArtist(t, s, 1, "No Id", nil, nil)
	addTestArtist(t, s, 2, "Resolved", "GB", "MusicBrainz")
	addTestArtist(t, s, 3, "Needs Review", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'no_country' WHERE id = 3`))
	addTestArtist(t, s, 4, "Pending", nil, nil)
	addTestArtist(t, s, 5, "Pending Two", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = '11111111-1111-1111-1111-111111111111' WHERE id = 4`))
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = '22222222-2222-2222-2222-222222222222' WHERE id = 5`))

	count, err := s.CountArtistsPendingResolution(ctx)
	require.NoError(t, err)
	require.Equal(t, int64(3), count)
}

func TestArtistsPendingResolutionLimit(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()
	for i := 1; i <= 55; i++ {
		addTestArtist(t, s, int32(i), fmt.Sprintf("Artist %d", i), nil, nil)
	}

	artists, err := s.ArtistsPendingResolution(ctx, 0)
	require.NoError(t, err)
	require.Len(t, artists, 50)
	require.Equal(t, int32(1), artists[0].ID)
	require.Equal(t, int32(50), artists[len(artists)-1].ID)
}

func TestGetArtistCountryCounts(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()

	addTestArtist(t, s, 1, "Gamma", "GB", "MusicBrainz")
	addTestTrack(t, s, 101, 1)
	addTestListen(t, s, 101, 100)
	addTestListen(t, s, 101, 101)
	addTestListen(t, s, 101, 102)
	addTestArtist(t, s, 2, "Delta", "GB", "MusicBrainz")
	addTestTrack(t, s, 102, 2)
	addTestListen(t, s, 102, 100)
	addTestArtist(t, s, 3, "Epsilon", "US", "Search")
	addTestTrack(t, s, 103, 3)
	addTestListen(t, s, 103, 100)
	addTestArtist(t, s, 4, "Zeta", "FR", "MusicBrainz")
	addTestTrack(t, s, 104, 4)
	addTestListen(t, s, 104, 100)
	addTestArtist(t, s, 5, "Eta", nil, nil)
	addTestTrack(t, s, 105, 5)
	addTestListen(t, s, 105, 100)
	addTestArtist(t, s, 6, "Theta", nil, "MusicBrainz")
	addTestTrack(t, s, 106, 6)
	addTestListen(t, s, 106, 100)
	addTestArtist(t, s, 7, "Various Artists", "GB", "MusicBrainz")
	addTestTrack(t, s, 107, 7)
	addTestListen(t, s, 107, 100)
	addTestArtist(t, s, 8, "various artists", nil, nil)
	addTestTrack(t, s, 108, 8)
	addTestListen(t, s, 108, 100)
	addTestArtist(t, s, 9, "No Listens", "GB", "MusicBrainz")
	addTestArtist(t, s, 10, "Also No Listens", nil, nil)

	counts, unknown, err := s.GetArtistCountryCounts(ctx, db.Timeframe{Period: db.PeriodAllTime})
	require.NoError(t, err)
	require.Equal(t, []db.ArtistCountryCount{
		{Country: "GB", ArtistCount: 2},
		{Country: "FR", ArtistCount: 1},
		{Country: "US", ArtistCount: 1},
	}, counts)
	require.Equal(t, int64(2), unknown)
}

func TestGetArtistCountryCountsEmpty(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()

	counts, unknown, err := s.GetArtistCountryCounts(ctx, db.Timeframe{Period: db.PeriodAllTime})
	require.NoError(t, err)
	require.NotNil(t, counts)
	require.Empty(t, counts)
	require.Zero(t, unknown)
}

func TestGetArtistsByCountryPaginated(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()

	addTestArtist(t, s, 1, "Alpha", "GB", "MusicBrainz")
	addTestTrack(t, s, 201, 1)
	addTestListen(t, s, 201, 100)
	addTestListen(t, s, 201, 101)
	addTestListen(t, s, 201, 102)
	addTestArtist(t, s, 2, "Beta", "GB", "MusicBrainz")
	addTestTrack(t, s, 202, 2)
	addTestListen(t, s, 202, 100)
	addTestListen(t, s, 202, 101)
	addTestArtist(t, s, 3, "Alphabet", "GB", "MusicBrainz")
	addTestTrack(t, s, 203, 3)
	addTestListen(t, s, 203, 100)
	addTestArtist(t, s, 4, "Alpha US", "US", "MusicBrainz")
	addTestTrack(t, s, 204, 4)
	for i := 0; i < 5; i++ {
		addTestListen(t, s, 204, int64(100+i))
	}
	addTestArtist(t, s, 5, "Gamma", nil, nil)
	addTestTrack(t, s, 205, 5)
	for i := 0; i < 4; i++ {
		addTestListen(t, s, 205, int64(100+i))
	}
	addTestArtist(t, s, 6, "Various Artists", "GB", "MusicBrainz")
	addTestTrack(t, s, 206, 6)
	for i := 0; i < 10; i++ {
		addTestListen(t, s, 206, int64(100+i))
	}
	addTestArtist(t, s, 7, "No Listens", "GB", "MusicBrainz")

	allTime := db.Timeframe{Period: db.PeriodAllTime}

	resp, err := s.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 0, Page: 1, Timeframe: allTime},
		Country:      "GB",
	})
	require.NoError(t, err)
	require.Equal(t, int32(20), resp.ItemsPerPage)
	require.Equal(t, int64(3), resp.TotalCount)
	require.False(t, resp.HasNextPage)
	require.Equal(t, int32(1), resp.CurrentPage)
	require.Len(t, resp.Items, 3)
	require.Equal(t, "Alpha", resp.Items[0].Item.Name)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, int64(3), resp.Items[0].Item.ListenCount)
	require.Equal(t, "Beta", resp.Items[1].Item.Name)
	require.Equal(t, int64(2), resp.Items[1].Rank)
	require.Equal(t, "Alphabet", resp.Items[2].Item.Name)
	require.Equal(t, int64(3), resp.Items[2].Rank)

	resp, err = s.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 0, Page: 1, Timeframe: allTime},
		Country:      "GB",
		Query:        "ALP",
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), resp.TotalCount)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Alpha", resp.Items[0].Item.Name)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, "Alphabet", resp.Items[1].Item.Name)
	require.Equal(t, int64(3), resp.Items[1].Rank, "rank must be computed before Query filter")

	resp, err = s.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 1, Page: 2, Timeframe: allTime},
		Country:      "GB",
	})
	require.NoError(t, err)
	require.Equal(t, int64(3), resp.TotalCount)
	require.Equal(t, int32(1), resp.ItemsPerPage)
	require.Equal(t, int32(2), resp.CurrentPage)
	require.True(t, resp.HasNextPage)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Beta", resp.Items[0].Item.Name)
	require.Equal(t, int64(2), resp.Items[0].Rank)

	resp, err = s.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 0, Page: 1, Timeframe: allTime},
		Country:      db.ArtistCountryUnknown,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), resp.TotalCount)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Gamma", resp.Items[0].Item.Name)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, int64(4), resp.Items[0].Item.ListenCount)
}

func TestArtistListFiltersCaseInsensitive(t *testing.T) {
	allTime := db.Timeframe{Period: db.PeriodAllTime}

	t.Run("artists by country", func(t *testing.T) {
		s := newArtistCountryTestDB(t)
		ctx := context.Background()

		addTestArtist(t, s, 1, "пошлая луна", "GB", "MusicBrainz")
		addTestTrack(t, s, 101, 1)
		addTestListen(t, s, 101, 100)
		addTestArtist(t, s, 2, "ГРОМ", "GB", "MusicBrainz")
		addTestTrack(t, s, 102, 2)
		addTestListen(t, s, 102, 100)
		addTestArtist(t, s, 3, "ALPHA", "GB", "MusicBrainz")
		addTestTrack(t, s, 103, 3)
		addTestListen(t, s, 103, 100)
		addTestArtist(t, s, 4, "Другой", "GB", "MusicBrainz")
		addTestTrack(t, s, 104, 4)
		addTestListen(t, s, 104, 100)

		for _, tc := range []struct {
			query    string
			wantName string
		}{
			{"ПОШЛАЯ", "пошлая луна"},
			{"пошлая", "пошлая луна"},
			{"ПОШЛ", "пошлая луна"},
			{"гром", "ГРОМ"},
			{"ГРОМ", "ГРОМ"},
			{"alpha", "ALPHA"},
			{"ALPHA", "ALPHA"},
			{"alp", "ALPHA"},
		} {
			t.Run(tc.query, func(t *testing.T) {
				resp, err := s.GetArtistsByCountryPaginated(ctx, db.GetArtistsByCountryOpts{
					GetItemsOpts: db.GetItemsOpts{Limit: 0, Page: 1, Timeframe: allTime},
					Country:      "GB",
					Query:        tc.query,
				})
				require.NoError(t, err)
				require.Len(t, resp.Items, 1)
				assert.Equal(t, tc.wantName, resp.Items[0].Item.Name)
				assert.Equal(t, int64(1), resp.TotalCount)
			})
		}
	})

	t.Run("unresolved artists", func(t *testing.T) {
		s := newArtistCountryTestDB(t)
		ctx := context.Background()

		addTestArtist(t, s, 1, "пошлая ночь", nil, nil)
		addTestArtist(t, s, 2, "ГРОМ", nil, nil)
		addTestArtist(t, s, 3, "ALPHA", nil, nil)
		addTestArtist(t, s, 4, "Другой", nil, nil)

		for _, tc := range []struct {
			query    string
			wantName string
		}{
			{"ПОШЛАЯ", "пошлая ночь"},
			{"пошлая", "пошлая ночь"},
			{"ПОШЛ", "пошлая ночь"},
			{"гром", "ГРОМ"},
			{"ГРОМ", "ГРОМ"},
			{"alpha", "ALPHA"},
			{"ALPHA", "ALPHA"},
			{"alp", "ALPHA"},
		} {
			t.Run(tc.query, func(t *testing.T) {
				resp, err := s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
					GetItemsOpts: db.GetItemsOpts{Page: 1},
					Query:        tc.query,
				})
				require.NoError(t, err)
				require.Len(t, resp.Items, 1)
				assert.Equal(t, tc.wantName, resp.Items[0].Item.Name)
				assert.Equal(t, int64(1), resp.TotalCount)
			})
		}
	})
}

func TestGetUnresolvedArtistsPaginated(t *testing.T) {
	s := newArtistCountryTestDB(t)
	ctx := context.Background()

	addTestArtist(t, s, 1, "Resolved", "US", "MusicBrainz")
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = '11111111-1111-1111-1111-111111111111' WHERE id = 1`))
	addTestTrack(t, s, 101, 1)
	for i := 0; i < 4; i++ {
		addTestListen(t, s, 101, int64(100+i))
	}

	addTestArtist(t, s, 2, "Needs Country", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET musicbrainz_id = '22222222-2222-2222-2222-222222222222', resolution_status = 'needs_review', resolution_reason = 'no_country' WHERE id = 2`))
	addTestTrack(t, s, 102, 2)
	for i := 0; i < 3; i++ {
		addTestListen(t, s, 102, int64(100+i))
	}

	addTestArtist(t, s, 3, "Not Found", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'not_found' WHERE id = 3`))
	require.NoError(t, s.Exec(`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (3, 'NF Alias', 'User', 0)`))
	addTestTrack(t, s, 103, 3)
	for i := 0; i < 5; i++ {
		addTestListen(t, s, 103, int64(100+i))
	}

	addTestArtist(t, s, 4, "Ambiguous", nil, nil)
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'needs_review', resolution_reason = 'ambiguous' WHERE id = 4`))
	addTestTrack(t, s, 104, 4)
	for i := 0; i < 5; i++ {
		addTestListen(t, s, 104, int64(100+i))
	}

	addTestArtist(t, s, 5, "Legacy No MBID", "FR", "Search")
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'pending' WHERE id = 5`))
	addTestTrack(t, s, 105, 5)
	addTestListen(t, s, 105, 100)
	addTestListen(t, s, 105, 101)

	addTestArtist(t, s, 6, "Pending With Country", "DE", "Search")
	require.NoError(t, s.Exec(`UPDATE artists SET resolution_status = 'pending' WHERE id = 6`))
	addTestTrack(t, s, 106, 6)
	addTestListen(t, s, 106, 100)

	addTestArtist(t, s, 7, "Various Artists", nil, nil)
	addTestTrack(t, s, 107, 7)
	for i := 0; i < 100; i++ {
		addTestListen(t, s, 107, int64(100+i))
	}

	addTestArtist(t, s, 8, "No Listens", nil, nil)

	resp, err := s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Page: 1},
	})
	require.NoError(t, err)
	require.Equal(t, int32(20), resp.ItemsPerPage)
	require.Equal(t, int64(6), resp.TotalCount)
	require.False(t, resp.HasNextPage)
	require.Equal(t, int32(1), resp.CurrentPage)
	require.Len(t, resp.Items, 6)
	require.Equal(t, []string{"Not Found", "Ambiguous", "Needs Country", "Legacy No MBID", "Pending With Country", "No Listens"},
		[]string{
			resp.Items[0].Item.Name,
			resp.Items[1].Item.Name,
			resp.Items[2].Item.Name,
			resp.Items[3].Item.Name,
			resp.Items[4].Item.Name,
			resp.Items[5].Item.Name,
		})
	require.Equal(t, int64(5), resp.Items[0].Item.ListenCount)
	require.Equal(t, int64(1), resp.Items[0].Rank)
	require.Equal(t, int64(1), resp.Items[1].Rank)
	require.Equal(t, int64(3), resp.Items[2].Rank)
	require.Equal(t, int64(4), resp.Items[3].Rank)
	require.Equal(t, int64(5), resp.Items[4].Rank)
	require.Equal(t, int64(6), resp.Items[5].Rank)
	require.Equal(t, "Not Found", resp.Items[0].Item.Name)
	require.Nil(t, resp.Items[0].Item.MbzID)
	require.Empty(t, resp.Items[0].Item.Country)
	require.Equal(t, models.ArtistResolutionNeedsReview, resp.Items[0].Item.Status)
	require.NotNil(t, resp.Items[0].Item.Reason)
	require.Equal(t, models.ArtistResolutionReasonNotFound, *resp.Items[0].Item.Reason)
	require.ElementsMatch(t, []string{"Not Found", "NF Alias"}, resp.Items[0].Item.Aliases)
	require.Equal(t, "FR", resp.Items[3].Item.Country)
	require.Equal(t, models.ArtistResolutionPending, resp.Items[3].Item.Status)
	require.Nil(t, resp.Items[3].Item.MbzID)

	resp, err = s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 2, Page: 2},
	})
	require.NoError(t, err)
	require.Equal(t, int64(6), resp.TotalCount)
	require.Equal(t, int32(2), resp.CurrentPage)
	require.Equal(t, int32(2), resp.ItemsPerPage)
	require.True(t, resp.HasNextPage)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Needs Country", resp.Items[0].Item.Name)
	require.Equal(t, "Legacy No MBID", resp.Items[1].Item.Name)
	require.Equal(t, "22222222-2222-2222-2222-222222222222", resp.Items[0].Item.MbzID.String())

	resp, err = s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 2, Page: 3},
	})
	require.NoError(t, err)
	require.False(t, resp.HasNextPage)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Pending With Country", resp.Items[0].Item.Name)
	require.Equal(t, "No Listens", resp.Items[1].Item.Name)

	resp, err = s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 10, Page: 1},
		Reason:       models.ArtistResolutionReasonNotFound,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), resp.TotalCount)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Not Found", resp.Items[0].Item.Name)

	resp, err = s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 10, Page: 1},
		Query:        "COUNTRY",
	})
	require.NoError(t, err)
	require.Equal(t, int64(2), resp.TotalCount)
	require.Len(t, resp.Items, 2)
	require.Equal(t, "Needs Country", resp.Items[0].Item.Name)
	require.Equal(t, "Pending With Country", resp.Items[1].Item.Name)

	resp, err = s.GetUnresolvedArtistsPaginated(ctx, db.GetUnresolvedArtistsOpts{
		GetItemsOpts: db.GetItemsOpts{Limit: 10, Page: 1},
		Query:        "country",
		Reason:       models.ArtistResolutionReasonNoCountry,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), resp.TotalCount)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "Needs Country", resp.Items[0].Item.Name)
}
