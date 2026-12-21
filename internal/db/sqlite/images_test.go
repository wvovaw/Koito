package sqlite

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/db"
)

func newImagesTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func TestGetUserUploadedImageIDsNoDeadlockOnSingleConn(t *testing.T) {
	s := newImagesTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	artistUpload := uuid.New()
	releaseUpload := uuid.New()
	require.NoError(t, s.Exec(`
		INSERT INTO artists(id, image, image_source) VALUES
		(1, ?, 'User Upload'),
		(2, ?, 'Spotify'),
		(3, NULL, 'User Upload')`, artistUpload.String(), uuid.New().String()))
	require.NoError(t, s.Exec(`
		INSERT INTO releases(id, image, image_source) VALUES
		(1, ?, 'User Upload'),
		(2, ?, 'MusicBrainz'),
		(3, NULL, 'User Upload')`, releaseUpload.String(), uuid.New().String()))

	got, err := s.GetUserUploadedImageIDs(ctx)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{artistUpload, releaseUpload}, got)
}

func TestGetUserUploadedImageIDsEmpty(t *testing.T) {
	s := newImagesTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	got, err := s.GetUserUploadedImageIDs(ctx)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Empty(t, got)
}

func TestGetUserUploadedImageIDsErrors(t *testing.T) {
	s := newImagesTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	t.Run("canceled context", func(t *testing.T) {
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := s.GetUserUploadedImageIDs(canceled)
		require.Error(t, err)
		assert.True(t, errors.Is(err, context.Canceled))
	})

	t.Run("invalid uuid", func(t *testing.T) {
		require.NoError(t, s.Exec(`
			INSERT INTO artists(id, image, image_source) VALUES (10, 'not-a-uuid', 'User Upload')`))
		_, err := s.GetUserUploadedImageIDs(ctx)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "uuid.Parse")
	})
}

func TestGetImageSource(t *testing.T) {
	s := newImagesTestDB(t)
	ctx := context.Background()

	_, err := s.GetImageSource(ctx, uuid.New())
	require.ErrorIs(t, err, db.ErrNotFound)

	image := uuid.New()
	require.NoError(t, s.Exec(
		`INSERT INTO artists(id, image, image_source) VALUES (1, ?, 'Spotify')`, image.String()))
	src, err := s.GetImageSource(ctx, image)
	require.NoError(t, err)
	require.Equal(t, "Spotify", src)
}

func TestGetImageSourceReleaseNullAndError(t *testing.T) {
	s := newImagesTestDB(t)
	ctx := context.Background()

	image := uuid.New()
	require.NoError(t, s.Exec(
		`INSERT INTO releases(id, image, image_source) VALUES (1, ?, 'MusicBrainz')`, image.String()))
	src, err := s.GetImageSource(ctx, image)
	require.NoError(t, err)
	assert.Equal(t, "MusicBrainz", src)

	nullSource := uuid.New()
	require.NoError(t, s.Exec(
		`INSERT INTO releases(id, image, image_source) VALUES (2, ?, NULL)`, nullSource.String()))
	src, err = s.GetImageSource(ctx, nullSource)
	require.NoError(t, err)
	assert.Empty(t, src)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.GetImageSource(canceled, image)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GetImageSource")
	assert.NotErrorIs(t, err, db.ErrNotFound)
}

func TestImageHasAssociation(t *testing.T) {
	t.Run("artist and release associations", func(t *testing.T) {
		s := newImagesTestDB(t)
		ctx := context.Background()

		artistImage := uuid.New()
		releaseImage := uuid.New()
		require.NoError(t, s.Exec(
			`INSERT INTO artists(id, image, image_source) VALUES (1, ?, 'Spotify')`, artistImage.String()))
		require.NoError(t, s.Exec(
			`INSERT INTO releases(id, image, image_source) VALUES (1, ?, 'MusicBrainz')`, releaseImage.String()))

		ok, err := s.ImageHasAssociation(ctx, artistImage)
		require.NoError(t, err)
		assert.True(t, ok)

		ok, err = s.ImageHasAssociation(ctx, releaseImage)
		require.NoError(t, err)
		assert.True(t, ok)

		ok, err = s.ImageHasAssociation(ctx, uuid.New())
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("canceled context", func(t *testing.T) {
		s := newImagesTestDB(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := s.ImageHasAssociation(ctx, uuid.New())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ImageHasAssociation")
	})
}

func TestImagesWithAssociations(t *testing.T) {
	t.Run("empty input", func(t *testing.T) {
		s := newImagesTestDB(t)
		got, err := s.ImagesWithAssociations(context.Background(), nil)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Empty(t, got)
	})

	t.Run("returns only associated unique images", func(t *testing.T) {
		s := newImagesTestDB(t)
		ctx := context.Background()
		artistImage := uuid.New()
		releaseImage := uuid.New()
		missing := uuid.New()
		require.NoError(t, s.Exec(
			`INSERT INTO artists(id, image, image_source) VALUES (1, ?, 'Spotify')`, artistImage.String()))
		require.NoError(t, s.Exec(
			`INSERT INTO releases(id, image, image_source) VALUES (1, ?, 'MusicBrainz')`, releaseImage.String()))

		got, err := s.ImagesWithAssociations(ctx, []uuid.UUID{artistImage, releaseImage, missing, artistImage, releaseImage})
		require.NoError(t, err)
		assert.Equal(t, map[uuid.UUID]bool{artistImage: true, releaseImage: true}, got)
	})

	t.Run("canceled context", func(t *testing.T) {
		s := newImagesTestDB(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := s.ImagesWithAssociations(ctx, []uuid.UUID{uuid.New()})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ImagesWithAssociations")
	})
}

func TestGetUserUploadedImageIDsReleases(t *testing.T) {
	t.Run("release upload only", func(t *testing.T) {
		s := newImagesTestDB(t)
		releaseUpload := uuid.New()
		require.NoError(t, s.Exec(
			`INSERT INTO releases(id, image, image_source) VALUES (1, ?, 'User Upload')`, releaseUpload.String()))
		got, err := s.GetUserUploadedImageIDs(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{releaseUpload}, got)
	})

	t.Run("invalid release uuid", func(t *testing.T) {
		s := newImagesTestDB(t)
		require.NoError(t, s.Exec(
			`INSERT INTO releases(id, image, image_source) VALUES (1, 'not-a-uuid', 'User Upload')`))
		_, err := s.GetUserUploadedImageIDs(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "uuid.Parse")
	})
}

func TestArtistsWithoutImagesBackfill(t *testing.T) {
	s := newImagesTestDB(t)
	ctx := context.Background()

	for i := int32(1); i <= 25; i++ {
		require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (?)`, i))
		require.NoError(t, s.Exec(
			`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (?, ?, 'test', 1)`,
			i, fmt.Sprintf("Artist %d", i)))
	}
	require.NoError(t, s.Exec(
		`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (1, 'Alias 1', 'test', 0)`))
	require.NoError(t, s.Exec(
		`INSERT INTO artists(id, image, image_source) VALUES (26, ?, 'Spotify')`, uuid.New().String()))
	require.NoError(t, s.Exec(
		`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (26, 'Has Image', 'test', 1)`))

	first, err := s.ArtistsWithoutImages(ctx, 0)
	require.NoError(t, err)
	require.Len(t, first, 20)
	for i, artist := range first {
		assert.Equal(t, int32(i+1), artist.ID)
	}
	assert.ElementsMatch(t, []string{"Artist 1", "Alias 1"}, first[0].Aliases)

	second, err := s.ArtistsWithoutImages(ctx, 20)
	require.NoError(t, err)
	require.Len(t, second, 5)
	for i, artist := range second {
		assert.Equal(t, int32(i+21), artist.ID)
	}

	none, err := s.ArtistsWithoutImages(ctx, 25)
	require.NoError(t, err)
	assert.Empty(t, none)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.ArtistsWithoutImages(canceled, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ArtistsWithoutImages")
}

func TestAlbumsWithoutImagesBackfill(t *testing.T) {
	s := newImagesTestDB(t)
	ctx := context.Background()

	for i := int32(1); i <= 25; i++ {
		require.NoError(t, s.Exec(`INSERT INTO releases(id) VALUES (?)`, i))
		require.NoError(t, s.Exec(
			`INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES (?, ?, 'test', 1)`,
			i, fmt.Sprintf("Album %d", i)))
	}
	require.NoError(t, s.Exec(
		`INSERT INTO releases(id, image, image_source) VALUES (26, ?, 'MusicBrainz')`, uuid.New().String()))
	require.NoError(t, s.Exec(
		`INSERT INTO release_aliases(release_id, alias, source, is_primary) VALUES (26, 'Has Image', 'test', 1)`))
	require.NoError(t, s.Exec(`INSERT INTO artists(id) VALUES (1)`))
	require.NoError(t, s.Exec(
		`INSERT INTO artist_aliases(artist_id, alias, source, is_primary) VALUES (1, 'Artist 1', 'test', 1)`))
	require.NoError(t, s.Exec(`INSERT INTO artist_releases(artist_id, release_id, is_primary) VALUES (1, 1, 1)`))

	first, err := s.AlbumsWithoutImages(ctx, 0)
	require.NoError(t, err)
	require.Len(t, first, 20)
	for i, album := range first {
		assert.Equal(t, int32(i+1), album.ID)
		assert.Equal(t, fmt.Sprintf("Album %d", i+1), album.Title)
	}
	require.Len(t, first[0].Artists, 1)
	assert.Equal(t, "Artist 1", first[0].Artists[0].Name)

	second, err := s.AlbumsWithoutImages(ctx, 20)
	require.NoError(t, err)
	require.Len(t, second, 5)
	for i, album := range second {
		assert.Equal(t, int32(i+21), album.ID)
	}

	none, err := s.AlbumsWithoutImages(ctx, 25)
	require.NoError(t, err)
	assert.Empty(t, none)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.AlbumsWithoutImages(canceled, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "AlbumsWithoutImages")
}
