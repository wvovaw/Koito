package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/lithammer/fuzzysearch/fuzzy"

	"github.com/gabehf/koito/internal/models"
)

func fuzzyScore(query, target string) float64 {
	foldedQuery := foldSearchText(query)
	foldedTarget := foldSearchText(target)
	if foldedQuery == foldedTarget {
		return 1.0
	}
	if foldedQuery == "" {
		return 0
	}
	rank := fuzzy.RankMatchNormalized(foldedQuery, foldedTarget)
	if rank < 0 {
		return 0
	}
	score := 1 - float64(rank)/float64(utf8.RuneCountInString(foldedTarget)+1)
	if score < 0 {
		return 0
	}
	return score
}

func sliceTopN[T any](candidates []T, scoreOf func(T) float64, n int) []T {
	sort.Slice(candidates, func(i, j int) bool {
		return scoreOf(candidates[i]) > scoreOf(candidates[j])
	})
	if len(candidates) > n {
		return candidates[:n]
	}
	return candidates
}

func (s *Sqlite) SearchArtists(ctx context.Context, q string) (out []*models.Artist, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT DISTINCT a.id, awn.name, a.musicbrainz_id, a.image
		FROM artist_aliases aa
		JOIN artists_with_name awn ON aa.artist_id = awn.id
		JOIN artists a ON a.id = awn.id
		WHERE INSTR(unicode_fold(aa.alias), ?) > 0
		LIMIT 50`,
		foldSearchText(q),
	)
	if err != nil {
		return nil, fmt.Errorf("SearchArtists: %w", err)
	}
	defer closeRows(&err, rows, "SearchArtists")

	type candidate struct {
		artist *models.Artist
		score  float64
	}
	seen := map[int32]float64{}
	var candidates []candidate

	for rows.Next() {
		var a models.Artist
		var mbzID, image sql.NullString
		if err := rows.Scan(&a.ID, &a.Name, &mbzID, &image); err != nil {
			return nil, fmt.Errorf("SearchArtists: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		score := fuzzyScore(q, a.Name)
		if prev, ok := seen[a.ID]; !ok || score > prev {
			seen[a.ID] = score
			candidates = append(candidates, candidate{&a, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("SearchArtists: rows: %w", err)
	}

	top := sliceTopN(candidates, func(c candidate) float64 { return c.score }, 8)
	out = make([]*models.Artist, len(top))
	for i, c := range top {
		out[i] = c.artist
	}
	return out, nil
}

func (s *Sqlite) SearchAlbums(ctx context.Context, q string) (out []*models.Album, err error) {
	rows, err := s.conn(ctx).QueryContext(ctx, `
		SELECT DISTINCT r.id, r.title, r.musicbrainz_id, r.image, r.various_artists
		FROM release_aliases ra
		JOIN releases_with_title r ON ra.release_id = r.id
		WHERE INSTR(unicode_fold(ra.alias), ?) > 0
		LIMIT 50`,
		foldSearchText(q),
	)
	if err != nil {
		return nil, fmt.Errorf("SearchAlbums: %w", err)
	}
	defer closeRows(&err, rows, "SearchAlbums")

	type candidate struct {
		album *models.Album
		score float64
	}
	seen := map[int32]float64{}
	var candidates []candidate

	for rows.Next() {
		var a models.Album
		var mbzID, image sql.NullString
		var variousArtists int
		if err := rows.Scan(&a.ID, &a.Title, &mbzID, &image, &variousArtists); err != nil {
			return nil, fmt.Errorf("SearchAlbums: scan: %w", err)
		}
		a.MbzID = parseNullableUUID(mbzID)
		a.Image = models.BuildImageList(parseNullableUUID(image))
		a.VariousArtists = variousArtists == 1
		score := fuzzyScore(q, a.Title)
		if prev, ok := seen[a.ID]; !ok || score > prev {
			seen[a.ID] = score
			candidates = append(candidates, candidate{&a, score})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("SearchAlbums: rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("SearchAlbums: close rows: %w", err)
	}

	top := sliceTopN(candidates, func(c candidate) float64 { return c.score }, 8)
	releaseIDs := make([]int32, 0, len(top))
	for _, c := range top {
		releaseIDs = append(releaseIDs, c.album.ID)
	}
	artistsByRelease, err := s.artistsForReleases(ctx, releaseIDs)
	if err != nil {
		return nil, err
	}
	out = make([]*models.Album, 0, len(top))
	for _, c := range top {
		c.album.Artists = artistsByRelease[c.album.ID]
		out = append(out, c.album)
	}
	return out, nil
}
