package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
)

func newTxTestDB(t *testing.T) *Sqlite {
	t.Helper()
	s, err := NewInMemory()
	require.NoError(t, err)
	t.Cleanup(func() { s.Close(context.Background()) })
	return s
}

func countArtistsNamed(t *testing.T, s *Sqlite, name string) int {
	t.Helper()
	count, err := s.Count(`SELECT COUNT(*) FROM artists_with_name WHERE name = ?`, name)
	require.NoError(t, err)
	return count
}

func TestWithinTxCommit(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()

	err := s.WithinTx(ctx, func(ctx context.Context) error {
		artist, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Tx Artist"})
		if err != nil {
			return err
		}
		found, err := s.SearchArtists(ctx, "Tx Artist")
		if err != nil {
			return err
		}
		if len(found) != 1 || found[0].ID != artist.ID {
			return errors.New("uncommitted write not visible inside transaction")
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, countArtistsNamed(t, s, "Tx Artist"))
}

func TestWithinTxRollback(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()
	wantErr := errors.New("boom")

	err := s.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Rolled Back"}); err != nil {
			return err
		}
		return wantErr
	})
	require.ErrorIs(t, err, wantErr)
	assert.Zero(t, countArtistsNamed(t, s, "Rolled Back"))
}

func TestWithinTxPanicRollsBack(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()

	assert.PanicsWithValue(t, "boom", func() {
		_ = s.WithinTx(ctx, func(ctx context.Context) error {
			_, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Panic Artist"})
			require.NoError(t, err)
			panic("boom")
		})
	})
	assert.Zero(t, countArtistsNamed(t, s, "Panic Artist"))
}

func TestWithinTxNestedSavepointRollback(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()
	innerErr := errors.New("inner failed")

	err := s.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Outer First"}); err != nil {
			return err
		}
		err := s.WithinTx(ctx, func(ctx context.Context) error {
			if _, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Inner Rolled Back"}); err != nil {
				return err
			}
			return innerErr
		})
		if !errors.Is(err, innerErr) {
			return err
		}
		_, err = s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Outer Last"})
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, countArtistsNamed(t, s, "Outer First"))
	assert.Zero(t, countArtistsNamed(t, s, "Inner Rolled Back"))
	assert.Equal(t, 1, countArtistsNamed(t, s, "Outer Last"))
}

func TestWithinTxMethodSavepointRollback(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()

	err := s.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Outer"}); err != nil {
			return err
		}
		_, err := s.SaveArtist(ctx, db.SaveArtistOpts{Name: "Broken", Aliases: []string{"Valid", "   "}})
		if err == nil {
			return errors.New("expected SaveArtist error")
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, countArtistsNamed(t, s, "Outer"))
	assert.Zero(t, countArtistsNamed(t, s, "Broken"))
	count, err := s.Count(`SELECT COUNT(*) FROM artist_aliases`)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestUnitOfWorkCommitAndRollback(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()
	uow := s.UnitOfWork()

	err := uow.WithinTx(ctx, func(ctx context.Context, repos ports.Repositories) error {
		if repos.Artists == nil || repos.Albums == nil || repos.Tracks == nil ||
			repos.Redirects == nil || repos.Listens == nil || repos.Users == nil ||
			repos.Images == nil || repos.Exports == nil || repos.Data == nil {
			return errors.New("repositories not populated")
		}
		_, err := repos.Artists.SaveArtist(ctx, db.SaveArtistOpts{Name: "UoW Committed"})
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, countArtistsNamed(t, s, "UoW Committed"))

	wantErr := errors.New("rollback uow")
	err = uow.WithinTx(ctx, func(ctx context.Context, repos ports.Repositories) error {
		if _, err := repos.Artists.SaveArtist(ctx, db.SaveArtistOpts{Name: "UoW Rolled Back"}); err != nil {
			return err
		}
		return wantErr
	})
	require.ErrorIs(t, err, wantErr)
	assert.Zero(t, countArtistsNamed(t, s, "UoW Rolled Back"))
}

func TestRepositoriesOutsideTxUsePool(t *testing.T) {
	s := newTxTestDB(t)
	ctx := context.Background()

	_, err := s.Repositories().Artists.SaveArtist(ctx, db.SaveArtistOpts{Name: "Pool Artist"})
	require.NoError(t, err)
	assert.Equal(t, 1, countArtistsNamed(t, s, "Pool Artist"))
}
