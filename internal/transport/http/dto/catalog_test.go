package dto_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/models"
	"github.com/gabehf/koito/internal/transport/http/dto"
)

func TestMapArtist(t *testing.T) {
	mbid := uuid.MustParse("11111111-1111-1111-1111-111111111111")

	t.Run("full model", func(t *testing.T) {
		reason := models.ArtistResolutionReasonNoCountry
		src := &models.Artist{
			ID:           7,
			MbzID:        &mbid,
			Name:         "Artist",
			Aliases:      []string{"A1", "A2"},
			Image:        models.ImageList{XS: "/xs", Small: "/s", Medium: "/m", Large: "/l", XL: "/xl"},
			ListenCount:  10,
			TimeListened: 20,
			FirstListen:  30,
			IsPrimary:    true,
			AllTimeRank:  2,
			ArtistCountry: models.ArtistCountry{
				Country: "US",
			},
			ArtistResolution: models.ArtistResolution{
				Status: models.ArtistResolutionNeedsReview,
				Reason: &reason,
			},
		}

		got := dto.MapArtist(src)

		assert.Equal(t, int32(7), got.ID)
		require.NotNil(t, got.MbzID)
		assert.Equal(t, mbid, *got.MbzID)
		assert.NotSame(t, src.MbzID, got.MbzID)
		assert.Equal(t, "Artist", got.Name)
		assert.Equal(t, []string{"A1", "A2"}, got.Aliases)
		assert.Equal(t, dto.ImageList{XS: "/xs", Small: "/s", Medium: "/m", Large: "/l", XL: "/xl"}, got.Image)
		assert.Equal(t, int64(10), got.ListenCount)
		assert.Equal(t, int64(20), got.TimeListened)
		assert.Equal(t, int64(30), got.FirstListen)
		assert.True(t, got.IsPrimary)
		assert.Equal(t, int64(2), got.AllTimeRank)
		assert.Equal(t, "US", got.Country)
		assert.Equal(t, models.ArtistResolutionNeedsReview, got.Status)
		require.NotNil(t, got.Reason)
		assert.Equal(t, reason, *got.Reason)
		assert.NotSame(t, src.Reason, got.Reason)
	})

	t.Run("nil aliases become empty array and nullable mbid", func(t *testing.T) {
		got := dto.MapArtist(&models.Artist{ID: 1, Name: "No aliases"})
		assert.NotNil(t, got.Aliases)
		assert.Empty(t, got.Aliases)
		assert.Nil(t, got.MbzID)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		assert.Equal(t, []any{}, raw["aliases"])
		assert.Nil(t, raw["musicbrainz_id"])
		assert.NotContains(t, raw, "is_primary")
	})

	t.Run("nil model", func(t *testing.T) {
		got := dto.MapArtist(nil)
		assert.NotNil(t, got.Aliases)
		assert.Empty(t, got.Aliases)
	})

	t.Run("slice mapping", func(t *testing.T) {
		got := dto.MapArtists(nil)
		assert.NotNil(t, got)
		assert.Empty(t, got)

		got = dto.MapArtists([]*models.Artist{nil, {ID: 2, Name: "Two"}})
		require.Len(t, got, 2)
		assert.Equal(t, int32(2), got[1].ID)
	})
}

func TestMapArtistResolutionCandidates(t *testing.T) {
	mbid := uuid.MustParse("c7bee23e-f9bb-4dee-b1e3-5d49f81cde11")
	fetchedAt := time.Unix(1760000000, 0).UTC()

	t.Run("full snapshot", func(t *testing.T) {
		got := dto.MapArtistResolutionCandidates([]models.ArtistResolutionCandidate{{
			MbzID:          mbid,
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
			Aliases:        []string{"Моторама"},
			Position:       3,
		}}, &fetchedAt)

		require.NotNil(t, got.FetchedAt)
		assert.Equal(t, int64(1760000000), *got.FetchedAt)
		require.Len(t, got.Candidates, 1)
		candidate := got.Candidates[0]
		assert.Equal(t, mbid, candidate.MbzID)
		assert.Equal(t, "Motorama", candidate.Name)
		require.NotNil(t, candidate.Disambiguation)
		assert.Equal(t, "Russian band", *candidate.Disambiguation)
		require.NotNil(t, candidate.Country)
		assert.Equal(t, "RU", *candidate.Country)
		require.NotNil(t, candidate.Area)
		assert.Equal(t, "Russia", *candidate.Area)
		require.NotNil(t, candidate.Type)
		assert.Equal(t, "Group", *candidate.Type)
		require.NotNil(t, candidate.Gender)
		assert.Equal(t, "Male", *candidate.Gender)
		require.NotNil(t, candidate.BeginDate)
		assert.Equal(t, "2006", *candidate.BeginDate)
		require.NotNil(t, candidate.EndDate)
		assert.Equal(t, "2020", *candidate.EndDate)
		assert.True(t, candidate.Ended)
		assert.Equal(t, int32(100), candidate.Score)
		assert.Equal(t, []string{"Моторама"}, candidate.Aliases)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		assert.Equal(t, float64(1760000000), raw["fetched_at"])
		candidates, ok := raw["candidates"].([]any)
		require.True(t, ok)
		require.Len(t, candidates, 1)
		rawCandidate := candidates[0].(map[string]any)
		assert.Equal(t, "c7bee23e-f9bb-4dee-b1e3-5d49f81cde11", rawCandidate["musicbrainz_id"])
		assert.NotContains(t, rawCandidate, "position")
	})

	t.Run("empty snapshot and nullable fields", func(t *testing.T) {
		got := dto.MapArtistResolutionCandidates(nil, nil)
		assert.Nil(t, got.FetchedAt)
		assert.NotNil(t, got.Candidates)
		assert.Empty(t, got.Candidates)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		assert.JSONEq(t, `{"candidates":[],"fetched_at":null}`, string(body))

		got = dto.MapArtistResolutionCandidates([]models.ArtistResolutionCandidate{{
			MbzID: mbid,
			Name:  "Motorama",
		}}, &fetchedAt)
		require.Len(t, got.Candidates, 1)
		assert.Nil(t, got.Candidates[0].Disambiguation)
		assert.Nil(t, got.Candidates[0].Country)
		assert.Nil(t, got.Candidates[0].Area)
		assert.Nil(t, got.Candidates[0].Type)
		assert.Nil(t, got.Candidates[0].Gender)
		assert.Nil(t, got.Candidates[0].BeginDate)
		assert.Nil(t, got.Candidates[0].EndDate)
		assert.NotNil(t, got.Candidates[0].Aliases)
		assert.Empty(t, got.Candidates[0].Aliases)

		body, err = json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		candidate := raw["candidates"].([]any)[0].(map[string]any)
		assert.Nil(t, candidate["disambiguation"])
		assert.Nil(t, candidate["country"])
		assert.Nil(t, candidate["area"])
		assert.Nil(t, candidate["type"])
		assert.Nil(t, candidate["gender"])
		assert.Nil(t, candidate["begin_date"])
		assert.Nil(t, candidate["end_date"])
		assert.Equal(t, []any{}, candidate["aliases"])
	})
}

func TestMapAlbum(t *testing.T) {
	t.Run("maps artists and nullable fields", func(t *testing.T) {
		src := &models.Album{
			ID:             3,
			Title:          "Album",
			Image:          models.ImageList{Medium: "/m"},
			Artists:        []models.SimpleArtist{{ID: 1, Name: "Artist"}},
			VariousArtists: true,
			ListenCount:    4,
			TimeListened:   5,
			FirstListen:    6,
			AllTimeRank:    7,
		}

		got := dto.MapAlbum(src)

		assert.Equal(t, int32(3), got.ID)
		assert.Nil(t, got.MbzID)
		assert.Equal(t, "Album", got.Title)
		assert.Equal(t, "/m", got.Image.Medium)
		assert.Equal(t, []dto.SimpleArtist{{ID: 1, Name: "Artist"}}, got.Artists)
		assert.True(t, got.VariousArtists)
		assert.Equal(t, int64(4), got.ListenCount)
		assert.Equal(t, int64(5), got.TimeListened)
		assert.Equal(t, int64(6), got.FirstListen)
		assert.Equal(t, int64(7), got.AllTimeRank)
	})

	t.Run("nil artists become empty array", func(t *testing.T) {
		got := dto.MapAlbum(&models.Album{ID: 1})
		assert.NotNil(t, got.Artists)
		assert.Empty(t, got.Artists)

		body, err := json.Marshal(got)
		require.NoError(t, err)
		var raw map[string]any
		require.NoError(t, json.Unmarshal(body, &raw))
		assert.Equal(t, []any{}, raw["artists"])
	})

	t.Run("slice mapping", func(t *testing.T) {
		got := dto.MapAlbums(nil)
		assert.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestMapTrack(t *testing.T) {
	mbid := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	src := &models.Track{
		ID:           5,
		Title:        "Track",
		Artists:      []models.SimpleArtist{{ID: 1, Name: "Artist"}},
		MbzID:        &mbid,
		ListenCount:  11,
		Duration:     180,
		Image:        models.ImageList{Large: "/l"},
		AlbumID:      3,
		TimeListened: 12,
		FirstListen:  13,
		AllTimeRank:  14,
	}

	got := dto.MapTrack(src)

	assert.Equal(t, int32(5), got.ID)
	assert.Equal(t, "Track", got.Title)
	assert.Equal(t, []dto.SimpleArtist{{ID: 1, Name: "Artist"}}, got.Artists)
	require.NotNil(t, got.MbzID)
	assert.Equal(t, mbid, *got.MbzID)
	assert.NotSame(t, src.MbzID, got.MbzID)
	assert.Equal(t, int64(11), got.ListenCount)
	assert.Equal(t, int32(180), got.Duration)
	assert.Equal(t, "/l", got.Image.Large)
	assert.Equal(t, int32(3), got.AlbumID)
	assert.Equal(t, int64(12), got.TimeListened)
	assert.Equal(t, int64(13), got.FirstListen)
	assert.Equal(t, int64(14), got.AllTimeRank)

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.Equal(t, "22222222-2222-2222-2222-222222222222", raw["musicbrainz_id"])

	empty := dto.MapTrack(&models.Track{ID: 6})
	assert.NotNil(t, empty.Artists)
	assert.Empty(t, empty.Artists)

	slice := dto.MapTracks(nil)
	assert.NotNil(t, slice)
	assert.Empty(t, slice)
}

func TestMapSimpleTrackAndAlias(t *testing.T) {
	track := dto.MapSimpleTrack(models.SimpleTrack{
		ID:      1,
		Title:   "Track",
		Artists: nil,
		Image:   models.ImageList{XS: "/xs"},
	})
	assert.NotNil(t, track.Artists)
	assert.Empty(t, track.Artists)
	assert.Equal(t, "/xs", track.Image.XS)

	alias := dto.MapAlias(models.Alias{ID: 0, Alias: "A", Source: "User", Primary: true})
	body, err := json.Marshal(alias)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.NotContains(t, raw, "id")
	assert.Equal(t, true, raw["is_primary"])

	aliases := dto.MapAliases(nil)
	assert.NotNil(t, aliases)
	assert.Empty(t, aliases)
}

func TestMapTrackRedirect(t *testing.T) {
	created := time.Unix(1700000000, 0).UTC()
	got := dto.MapTrackRedirect(&models.TrackRedirect{
		ID:            1,
		SourceArtist:  "Source Artist",
		SourceTitle:   "Source Title",
		TargetTrackID: 2,
		TargetTitle:   "Target Title",
		TargetArtist:  "Target Artist",
		TargetImage:   models.ImageList{Medium: "/m"},
		Origin:        "Import",
		Enabled:       true,
		CreatedAt:     created,
	})
	assert.Equal(t, "Source Artist", got.SourceArtist)
	assert.Empty(t, got.SourceAlbum)
	assert.Equal(t, int32(2), got.TargetTrackID)
	assert.Equal(t, "/m", got.TargetImage.Medium)
	assert.True(t, got.Enabled)
	assert.True(t, created.Equal(got.CreatedAt))

	body, err := json.Marshal(got)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(body, &raw))
	assert.NotContains(t, raw, "source_album")

	redirects := dto.MapTrackRedirects(nil)
	assert.NotNil(t, redirects)
	assert.Empty(t, redirects)
}
