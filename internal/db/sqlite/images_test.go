package sqlite

import (
	"context"
	"errors"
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
