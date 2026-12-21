package application_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/application"
	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type imageTestCtxKey struct{}

type fakeImageServiceRepo struct {
	ports.ImageRepository

	mu sync.Mutex

	artist         *models.Artist
	artistErr      error
	album          *models.Album
	albumErr       error
	updateErr      error
	updateArtistFn func(db.UpdateArtistOpts) error
	updateAlbumFn  func(db.UpdateAlbumOpts) error
	updateArts     []db.UpdateArtistOpts
	updateAlbs     []db.UpdateAlbumOpts

	imageSources   map[uuid.UUID]string
	imageSourceErr error

	associations         map[uuid.UUID]bool
	associationErr       error
	associationCalls     map[uuid.UUID]int
	imagesWithAssocCalls int

	uploadedIDs []uuid.UUID
	uploadedErr error

	artistsWithoutFn    func(from int32) ([]*models.Artist, error)
	artistsWithoutCtxFn func(context.Context, int32) ([]*models.Artist, error)
	albumsWithoutFn     func(from int32) ([]*models.Album, error)
	albumsWithoutCtxFn  func(context.Context, int32) ([]*models.Album, error)
	artistsFromCalls    []int32
	albumsFromCalls     []int32
}

func (r *fakeImageServiceRepo) GetArtist(context.Context, db.GetArtistOpts) (*models.Artist, error) {
	return r.artist, r.artistErr
}

func (r *fakeImageServiceRepo) GetAlbum(context.Context, db.GetAlbumOpts) (*models.Album, error) {
	return r.album, r.albumErr
}

func (r *fakeImageServiceRepo) UpdateArtist(_ context.Context, opts db.UpdateArtistOpts) error {
	r.mu.Lock()
	r.updateArts = append(r.updateArts, opts)
	fn := r.updateArtistFn
	err := r.updateErr
	r.mu.Unlock()
	if fn != nil {
		return fn(opts)
	}
	return err
}

func (r *fakeImageServiceRepo) UpdateAlbum(_ context.Context, opts db.UpdateAlbumOpts) error {
	r.mu.Lock()
	r.updateAlbs = append(r.updateAlbs, opts)
	fn := r.updateAlbumFn
	err := r.updateErr
	r.mu.Unlock()
	if fn != nil {
		return fn(opts)
	}
	return err
}

func (r *fakeImageServiceRepo) GetImageSource(_ context.Context, image uuid.UUID) (string, error) {
	if r.imageSourceErr != nil {
		return "", r.imageSourceErr
	}
	src, ok := r.imageSources[image]
	if !ok {
		return "", db.ErrNotFound
	}
	return src, nil
}

func (r *fakeImageServiceRepo) ImageHasAssociation(_ context.Context, image uuid.UUID) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.associationCalls == nil {
		r.associationCalls = map[uuid.UUID]int{}
	}
	r.associationCalls[image]++
	if r.associationErr != nil {
		return false, r.associationErr
	}
	return r.associations[image], nil
}

func (r *fakeImageServiceRepo) ImagesWithAssociations(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.imagesWithAssocCalls++
	if r.associationCalls == nil {
		r.associationCalls = map[uuid.UUID]int{}
	}
	for _, id := range ids {
		r.associationCalls[id]++
	}
	if r.associationErr != nil {
		return nil, r.associationErr
	}
	out := make(map[uuid.UUID]bool)
	for _, id := range ids {
		if r.associations[id] {
			out[id] = true
		}
	}
	return out, nil
}

func (r *fakeImageServiceRepo) GetUserUploadedImageIDs(context.Context) ([]uuid.UUID, error) {
	return r.uploadedIDs, r.uploadedErr
}

func (r *fakeImageServiceRepo) ArtistsWithoutImages(ctx context.Context, from int32) ([]*models.Artist, error) {
	r.mu.Lock()
	r.artistsFromCalls = append(r.artistsFromCalls, from)
	ctxFn := r.artistsWithoutCtxFn
	r.mu.Unlock()
	if ctxFn != nil {
		return ctxFn(ctx, from)
	}
	if r.artistsWithoutFn == nil {
		return nil, nil
	}
	return r.artistsWithoutFn(from)
}

func (r *fakeImageServiceRepo) AlbumsWithoutImages(ctx context.Context, from int32) ([]*models.Album, error) {
	r.mu.Lock()
	r.albumsFromCalls = append(r.albumsFromCalls, from)
	ctxFn := r.albumsWithoutCtxFn
	r.mu.Unlock()
	if ctxFn != nil {
		return ctxFn(ctx, from)
	}
	if r.albumsWithoutFn == nil {
		return nil, nil
	}
	return r.albumsWithoutFn(from)
}

type fakeImageServiceProvider struct {
	ports.ImageProvider

	validateErr error
	validateFn  func(context.Context, string) error

	artistURL   string
	albumURL    string
	artistErr   error
	albumErr    error
	artistCalls int
	albumCalls  int
	lastArtist  ports.ArtistImageOpts
	lastAlbum   ports.AlbumImageOpts
	artistOpts  []ports.ArtistImageOpts
	albumOpts   []ports.AlbumImageOpts
	artistFn    func(context.Context, ports.ArtistImageOpts) (string, error)
	albumFn     func(context.Context, ports.AlbumImageOpts) (string, error)
}

func (p *fakeImageServiceProvider) GetArtistImage(ctx context.Context, opts ports.ArtistImageOpts) (string, error) {
	p.artistCalls++
	p.lastArtist = opts
	p.artistOpts = append(p.artistOpts, opts)
	if p.artistFn != nil {
		return p.artistFn(ctx, opts)
	}
	return p.artistURL, p.artistErr
}

func (p *fakeImageServiceProvider) GetAlbumImage(ctx context.Context, opts ports.AlbumImageOpts) (string, error) {
	p.albumCalls++
	p.lastAlbum = opts
	p.albumOpts = append(p.albumOpts, opts)
	if p.albumFn != nil {
		return p.albumFn(ctx, opts)
	}
	return p.albumURL, p.albumErr
}

func (p *fakeImageServiceProvider) ValidateImageURL(ctx context.Context, url string) error {
	if p.validateFn != nil {
		return p.validateFn(ctx, url)
	}
	return p.validateErr
}

func (p *fakeImageServiceProvider) Shutdown() {}

type fakeImageServiceCache struct {
	ports.ImageCache

	mu sync.Mutex

	downloadCalls []struct {
		id  uuid.UUID
		url string
	}
	downloadFn  func(context.Context, uuid.UUID, string) error
	downloadErr error

	saveCalls int
	saveErr   error
	savedIDs  []uuid.UUID
	savedData [][]byte

	getImageFn func(uuid.UUID, string) (*ports.ImageInfo, error)
	getCalls   int

	deleteCalls []uuid.UUID
	deleteErr   error

	dir             string
	buildImagePath  func(uuid.UUID, ports.ImageSize) string
	foreachIDs      []uuid.UUID
	foreachErr      error
	parsedImageSize ports.ImageSize
	parseSizeErr    error
}

func (c *fakeImageServiceCache) DownloadImage(ctx context.Context, imgid uuid.UUID, url string) error {
	c.mu.Lock()
	c.downloadCalls = append(c.downloadCalls, struct {
		id  uuid.UUID
		url string
	}{imgid, url})
	fn := c.downloadFn
	err := c.downloadErr
	c.mu.Unlock()
	if fn != nil {
		return fn(ctx, imgid, url)
	}
	return err
}

func (c *fakeImageServiceCache) SaveImage(imgid uuid.UUID, image io.Reader) error {
	data, _ := io.ReadAll(image)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.saveCalls++
	c.savedIDs = append(c.savedIDs, imgid)
	c.savedData = append(c.savedData, data)
	return c.saveErr
}

func (c *fakeImageServiceCache) GetImage(imgid uuid.UUID, image string) (*ports.ImageInfo, error) {
	c.mu.Lock()
	c.getCalls++
	fn := c.getImageFn
	c.mu.Unlock()
	if fn != nil {
		return fn(imgid, image)
	}
	return nil, fs.ErrNotExist
}

func (c *fakeImageServiceCache) DeleteImage(imgid uuid.UUID) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.deleteCalls = append(c.deleteCalls, imgid)
	return c.deleteErr
}

func (c *fakeImageServiceCache) Dir() string {
	return c.dir
}

func (c *fakeImageServiceCache) BuildImagePath(imageid uuid.UUID, size ports.ImageSize) string {
	if c.buildImagePath != nil {
		return c.buildImagePath(imageid, size)
	}
	return filepath.Join(c.dir, "cache", imageid.String()[:2], imageid.String(), string(size)+".webp")
}

func (c *fakeImageServiceCache) ForEachCachedImageID(foreach func(imageID uuid.UUID)) error {
	if c.foreachErr != nil {
		return c.foreachErr
	}
	for _, id := range c.foreachIDs {
		foreach(id)
	}
	return nil
}

func (c *fakeImageServiceCache) ParseImageSize(s string) (ports.ImageSize, error) {
	if c.parseSizeErr != nil {
		return "", c.parseSizeErr
	}
	if c.parsedImageSize != "" {
		return c.parsedImageSize, nil
	}
	return ports.ImageSizeSmall, nil
}

func (c *fakeImageServiceCache) downloadCallCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.downloadCalls)
}

func newImageService(repo *fakeImageServiceRepo, provider ports.ImageProvider, cache *fakeImageServiceCache) *application.ImageService {
	return application.NewImageService(application.ImageDeps{
		Repository:    repo,
		ImageProvider: provider,
		ImageCache:    cache,
	})
}

func imageError(t *testing.T, err error) *application.ImageError {
	t.Helper()
	var imageErr *application.ImageError
	require.ErrorAs(t, err, &imageErr)
	return imageErr
}

func TestReplaceArtistImageURLSuccess(t *testing.T) {
	oldID := uuid.New()
	repo := &fakeImageServiceRepo{
		artist: &models.Artist{ID: 7, Image: models.ImageList{Small: "/image/" + oldID.String() + "/128x128.webp"}},
	}
	provider := &fakeImageServiceProvider{}
	cache := &fakeImageServiceCache{}
	svc := newImageService(repo, provider, cache)

	const url = "https://images.example/artist.jpg"
	res, err := svc.ReplaceArtistImage(context.Background(), 7, application.ImageInput{URL: url})
	require.NoError(t, err)
	require.NotEqual(t, uuid.Nil, res.ID)
	assert.Equal(t, url, res.Source)

	require.Len(t, repo.updateArts, 1)
	assert.Equal(t, db.UpdateArtistOpts{ID: 7, Image: res.ID, ImageSrc: url}, repo.updateArts[0])
	require.Len(t, cache.downloadCalls, 1)
	assert.Equal(t, res.ID, cache.downloadCalls[0].id)
	assert.Equal(t, url, cache.downloadCalls[0].url)
	assert.Equal(t, []uuid.UUID{oldID}, cache.deleteCalls)
}

func TestReplaceImageInputErrors(t *testing.T) {
	t.Run("invalid url", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		provider := &fakeImageServiceProvider{validateErr: errors.New("bad")}
		cache := &fakeImageServiceCache{downloadErr: errors.New("must not download")}
		_, err := newImageService(repo, provider, cache).ReplaceArtistImage(context.Background(), 1, application.ImageInput{URL: "https://bad"})
		require.Error(t, err)
		assert.Equal(t, "url is invalid or not an image file", imageError(t, err).Message)
		assert.False(t, imageError(t, err).Internal)
		assert.Empty(t, repo.updateArts)
		assert.Empty(t, cache.downloadCalls)
	})

	t.Run("download error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		cache := &fakeImageServiceCache{downloadErr: errors.New("download failed")}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).ReplaceArtistImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		assert.Equal(t, "failed to cache image", imageError(t, err).Message)
		assert.False(t, imageError(t, err).Internal)
		assert.Empty(t, repo.updateArts)
	})

	t.Run("target not found", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artistErr: db.ErrNotFound}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		assert.Equal(t, "artist with specified id could not be found", imageError(t, err).Message)
		assert.False(t, imageError(t, err).Internal)

		albumRepo := &fakeImageServiceRepo{albumErr: db.ErrNotFound}
		_, err = newImageService(albumRepo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceAlbumImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		assert.Equal(t, "album with specified id could not be found", imageError(t, err).Message)
	})

	t.Run("missing file", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{})
		require.Error(t, err)
		assert.Equal(t, "invalid file", imageError(t, err).Message)
	})

	t.Run("read error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{File: errReadSeeker{}})
		require.Error(t, err)
		assert.Equal(t, "could not read file", imageError(t, err).Message)
	})

	t.Run("seek error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		input := &seekFailReadSeeker{Reader: bytes.NewReader([]byte("\x89PNG\r\n\x1a\n"))}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{File: input})
		require.Error(t, err)
		assert.Equal(t, "could not seek file", imageError(t, err).Message)
	})
}

type errReadSeeker struct{}

func (errReadSeeker) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errReadSeeker) Seek(int64, int) (int64, error) {
	return 0, nil
}

type seekFailReadSeeker struct {
	io.Reader
}

func (*seekFailReadSeeker) Seek(int64, int) (int64, error) {
	return 0, errors.New("seek failed")
}

func TestImageServicePropagatesContextToProviderAndCache(t *testing.T) {
	ctx := context.WithValue(context.Background(), imageTestCtxKey{}, "marker")

	t.Run("replace url", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 7}}
		var validatedURL string
		provider := &fakeImageServiceProvider{validateFn: func(gotCtx context.Context, url string) error {
			assert.Equal(t, "marker", gotCtx.Value(imageTestCtxKey{}))
			validatedURL = url
			return nil
		}}
		cache := &fakeImageServiceCache{downloadFn: func(gotCtx context.Context, _ uuid.UUID, url string) error {
			assert.Equal(t, "marker", gotCtx.Value(imageTestCtxKey{}))
			assert.Equal(t, "https://images.example/artist.jpg", url)
			return nil
		}}
		_, err := newImageService(repo, provider, cache).
			ReplaceArtistImage(ctx, 7, application.ImageInput{URL: "https://images.example/artist.jpg"})
		require.NoError(t, err)
		assert.Equal(t, "https://images.example/artist.jpg", validatedURL)
	})

	t.Run("get image redownload", func(t *testing.T) {
		id := uuid.New()
		info := &ports.ImageInfo{Path: "/tmp/img.webp", Mime: "image/webp"}
		downloaded := false
		repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
		cache := &fakeImageServiceCache{
			getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
				if !downloaded {
					return nil, fs.ErrNotExist
				}
				return info, nil
			},
			downloadFn: func(gotCtx context.Context, gotID uuid.UUID, url string) error {
				assert.Equal(t, "marker", gotCtx.Value(imageTestCtxKey{}))
				assert.Equal(t, id, gotID)
				assert.Equal(t, "https://images.example/source.jpg", url)
				downloaded = true
				return nil
			},
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(ctx, id, "128x128.webp")
		require.NoError(t, err)
		assert.Equal(t, 1, cache.downloadCallCount())
	})
}

func TestReplaceImageUploadValidation(t *testing.T) {
	t.Run("non image rejected", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		cache := &fakeImageServiceCache{}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{File: bytes.NewReader([]byte("not an image"))})
		require.Error(t, err)
		assert.Equal(t, "only image uploads are allowed", imageError(t, err).Message)
		assert.Equal(t, 0, cache.saveCalls)
		assert.Empty(t, repo.updateArts)
	})

	t.Run("save error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{artist: &models.Artist{ID: 1}}
		cache := &fakeImageServiceCache{saveErr: errors.New("save failed")}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{File: bytes.NewReader([]byte("\x89PNG\r\n\x1a\n"))})
		require.Error(t, err)
		assert.Equal(t, "could not save file", imageError(t, err).Message)
		assert.Empty(t, repo.updateArts)
	})
}

func TestReplaceAlbumImageUploadSuccess(t *testing.T) {
	oldID := uuid.New()
	repo := &fakeImageServiceRepo{
		album: &models.Album{ID: 9, Image: models.ImageList{Small: "/image/" + oldID.String() + "/128x128.webp"}},
	}
	cache := &fakeImageServiceCache{}
	payload := []byte("\x89PNG\r\n\x1a\npayload")
	res, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
		ReplaceAlbumImage(context.Background(), 9, application.ImageInput{File: bytes.NewReader(payload)})
	require.NoError(t, err)
	assert.Equal(t, application.ImageSourceUserUpload, res.Source)
	require.Len(t, repo.updateAlbs, 1)
	assert.Equal(t, db.UpdateAlbumOpts{ID: 9, Image: res.ID, ImageSrc: application.ImageSourceUserUpload}, repo.updateAlbs[0])
	require.Equal(t, 1, cache.saveCalls)
	assert.Equal(t, res.ID, cache.savedIDs[0])
	assert.Equal(t, payload, cache.savedData[0], "upload must be saved from the beginning after content detection")
	assert.Equal(t, []uuid.UUID{oldID}, cache.deleteCalls)
}

func TestReplaceImageStoreAndDeleteErrors(t *testing.T) {
	t.Run("artist update error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{
			artist:    &models.Artist{ID: 1},
			updateErr: errors.New("db down"),
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		imageErr := imageError(t, err)
		assert.Equal(t, "artist image could not be updated", imageErr.Message)
		assert.True(t, imageErr.Internal)
	})

	t.Run("album update error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{
			album:     &models.Album{ID: 1},
			updateErr: errors.New("db down"),
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).
			ReplaceAlbumImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		imageErr := imageError(t, err)
		assert.Equal(t, "album image could not be updated", imageErr.Message)
		assert.True(t, imageErr.Internal)
	})

	t.Run("delete old image error", func(t *testing.T) {
		oldID := uuid.New()
		repo := &fakeImageServiceRepo{
			artist: &models.Artist{ID: 1, Image: models.ImageList{Small: "/image/" + oldID.String() + "/128x128.webp"}},
		}
		cache := &fakeImageServiceCache{deleteErr: errors.New("delete failed")}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			ReplaceArtistImage(context.Background(), 1, application.ImageInput{URL: "https://good"})
		require.Error(t, err)
		imageErr := imageError(t, err)
		assert.Equal(t, "could not delete old image file", imageErr.Message)
		assert.True(t, imageErr.Internal)
	})
}

func TestGetImageCacheHit(t *testing.T) {
	info := &ports.ImageInfo{Path: "/tmp/img.webp", Mime: "image/webp"}
	repo := &fakeImageServiceRepo{imageSourceErr: errors.New("must not be called")}
	cache := &fakeImageServiceCache{
		getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) { return info, nil },
	}
	res, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
		GetImage(context.Background(), uuid.New(), "128x128.webp")
	require.NoError(t, err)
	assert.Same(t, info, res.Image)
	assert.Nil(t, res.DefaultSVG)
	assert.Equal(t, 0, cache.downloadCallCount())
}

func TestGetImageCacheMissRedownloadsAndRetries(t *testing.T) {
	id := uuid.New()
	const src = "https://images.example/source.jpg"
	info := &ports.ImageInfo{Path: "/tmp/img.webp", Mime: "image/webp"}
	var downloaded bool
	repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: src}}
	cache := &fakeImageServiceCache{
		getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
			if !downloaded {
				return nil, fs.ErrNotExist
			}
			return info, nil
		},
		downloadFn: func(_ context.Context, gotID uuid.UUID, gotURL string) error {
			assert.Equal(t, id, gotID)
			assert.Equal(t, src, gotURL)
			downloaded = true
			return nil
		},
	}
	res, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
		GetImage(context.Background(), id, "128x128.webp")
	require.NoError(t, err)
	assert.Same(t, info, res.Image)
	assert.Equal(t, 1, cache.downloadCallCount())
	assert.Equal(t, 2, cache.getCalls)
}

func TestGetImageErrors(t *testing.T) {
	id := uuid.New()

	t.Run("source not found", func(t *testing.T) {
		repo := &fakeImageServiceRepo{}
		cache := &fakeImageServiceCache{}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "128x128.webp")
		require.ErrorIs(t, err, application.ErrNotFound)
	})

	t.Run("source store error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSourceErr: errors.New("db down")}
		cache := &fakeImageServiceCache{}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "128x128.webp")
		require.Error(t, err)
		require.False(t, errors.Is(err, application.ErrNotFound))
	})

	t.Run("cache error is not redownloaded", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSourceErr: errors.New("must not be called")}
		cache := &fakeImageServiceCache{
			getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
				return nil, errors.New("cache broken")
			},
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "128x128.webp")
		require.Error(t, err)
		assert.Equal(t, 0, cache.downloadCallCount())
	})

	t.Run("retry get image error", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
		var gets int
		cache := &fakeImageServiceCache{
			getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
				gets++
				if gets == 1 {
					return nil, fs.ErrNotExist
				}
				return nil, errors.New("still missing")
			},
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "128x128.webp")
		require.Error(t, err)
		assert.Equal(t, 1, cache.downloadCallCount())
	})
}

func TestGetImageDownloadErrorServesDefaultSVG(t *testing.T) {
	id := uuid.New()

	t.Run("fallback svg", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
		cache := &fakeImageServiceCache{
			downloadErr:     errors.New("download failed"),
			parsedImageSize: ports.ImageSizeSmall,
		}
		res, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "128x128.webp")
		require.NoError(t, err)
		assert.Nil(t, res.Image)
		require.NotNil(t, res.DefaultSVG)
		assert.Contains(t, string(res.DefaultSVG), `<svg`)
		assert.Contains(t, string(res.DefaultSVG), `width="128"`)
		assert.Equal(t, 1, cache.getCalls)
	})

	t.Run("invalid filename size is not found", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
		cache := &fakeImageServiceCache{
			downloadErr:  errors.New("download failed"),
			parseSizeErr: errors.New("bad size"),
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "bogus.webp")
		require.ErrorIs(t, err, application.ErrNotFound)
	})

	t.Run("invalid filename size skips cache lookup", func(t *testing.T) {
		repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
		cache := &fakeImageServiceCache{
			parseSizeErr: errors.New("bad size"),
			getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
				t.Fatal("cache must not be queried for an invalid size")
				return nil, nil
			},
		}
		_, err := newImageService(repo, &fakeImageServiceProvider{}, cache).
			GetImage(context.Background(), id, "bogus.webp")
		require.ErrorIs(t, err, application.ErrNotFound)
		assert.Equal(t, 0, cache.getCalls)
		assert.Equal(t, 0, cache.downloadCallCount())
	})
}

func TestGetImageCoalescesConcurrentRedownloads(t *testing.T) {
	id := uuid.New()
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	downloaded := false
	info := &ports.ImageInfo{Path: "/tmp/img.webp", Mime: "image/webp"}

	repo := &fakeImageServiceRepo{imageSources: map[uuid.UUID]string{id: "https://images.example/source.jpg"}}
	cache := &fakeImageServiceCache{
		getImageFn: func(uuid.UUID, string) (*ports.ImageInfo, error) {
			mu.Lock()
			ok := downloaded
			mu.Unlock()
			if !ok {
				return nil, fs.ErrNotExist
			}
			return info, nil
		},
		downloadFn: func(context.Context, uuid.UUID, string) error {
			once.Do(func() { entered <- struct{}{} })
			<-release
			mu.Lock()
			downloaded = true
			mu.Unlock()
			return nil
		},
	}
	svc := newImageService(repo, &fakeImageServiceProvider{}, cache)

	const n = 4
	type result struct {
		res *application.ImageServeResult
		err error
	}
	results := make(chan result, n)
	for range n {
		go func() {
			res, err := svc.GetImage(context.Background(), id, "128x128.webp")
			results <- result{res: res, err: err}
		}()
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("download did not start")
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	for range n {
		got := <-results
		require.NoError(t, got.err)
		require.NotNil(t, got.res.Image)
	}
	assert.Equal(t, 1, cache.downloadCallCount(), "concurrent misses for the same image must share one download")
}

func TestPruneOrphanedImages(t *testing.T) {
	t.Run("deletes only unassociated images", func(t *testing.T) {
		associated := uuid.New()
		orphan := uuid.New()
		repo := &fakeImageServiceRepo{
			associations: map[uuid.UUID]bool{associated: true, orphan: false},
		}
		cache := &fakeImageServiceCache{foreachIDs: []uuid.UUID{associated, orphan, associated}}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).PruneOrphanedImages(context.Background()))
		assert.Equal(t, []uuid.UUID{orphan}, cache.deleteCalls)
		assert.Equal(t, 1, repo.associationCalls[associated], "associations are memoized")
		assert.Equal(t, 1, repo.associationCalls[orphan])
	})

	t.Run("association error propagated without deleting", func(t *testing.T) {
		id := uuid.New()
		repo := &fakeImageServiceRepo{associationErr: errors.New("db down")}
		cache := &fakeImageServiceCache{foreachIDs: []uuid.UUID{id}}
		err := newImageService(repo, &fakeImageServiceProvider{}, cache).PruneOrphanedImages(context.Background())
		require.ErrorContains(t, err, "PruneOrphanedImages:")
		require.ErrorContains(t, err, "db down")
		assert.Empty(t, cache.deleteCalls)
	})

	t.Run("foreach error propagated", func(t *testing.T) {
		cache := &fakeImageServiceCache{foreachErr: errors.New("read dir failed")}
		err := newImageService(&fakeImageServiceRepo{}, &fakeImageServiceProvider{}, cache).PruneOrphanedImages(context.Background())
		require.ErrorContains(t, err, "PruneOrphanedImages:")
		require.ErrorContains(t, err, "read dir failed")
	})

	t.Run("empty cache skips association lookup", func(t *testing.T) {
		repo := &fakeImageServiceRepo{associationErr: errors.New("must not be called")}
		cache := &fakeImageServiceCache{}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).PruneOrphanedImages(context.Background()))
		assert.Equal(t, 0, repo.imagesWithAssocCalls)
		assert.Empty(t, cache.deleteCalls)
	})

	t.Run("delete errors do not stop remaining prunes", func(t *testing.T) {
		first := uuid.New()
		second := uuid.New()
		repo := &fakeImageServiceRepo{
			associations: map[uuid.UUID]bool{first: false, second: false},
		}
		cache := &fakeImageServiceCache{
			foreachIDs: []uuid.UUID{first, second},
			deleteErr:  errors.New("remove failed"),
		}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).PruneOrphanedImages(context.Background()))
		assert.Equal(t, []uuid.UUID{first, second}, cache.deleteCalls)
	})
}

func TestFetchMissingArtistImages(t *testing.T) {
	t.Run("updates missing artist image", func(t *testing.T) {
		var calls int
		repo := &fakeImageServiceRepo{
			artistsWithoutFn: func(from int32) ([]*models.Artist, error) {
				calls++
				if calls == 1 {
					return []*models.Artist{{ID: 3, Name: "Artist", Aliases: []string{"Alias One", "Alias Two"}}}, nil
				}
				return nil, nil
			},
		}
		provider := &fakeImageServiceProvider{artistURL: "https://images.example/artist.jpg"}
		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingArtistImages(context.Background()))
		assert.Equal(t, 1, provider.artistCalls)
		assert.Equal(t, []string{"Alias One", "Alias Two"}, provider.lastArtist.Aliases)
		require.Len(t, repo.updateArts, 1)
		assert.Equal(t, int32(3), repo.updateArts[0].ID)
		assert.Equal(t, provider.artistURL, repo.updateArts[0].ImageSrc)
		assert.NotEqual(t, uuid.Nil, repo.updateArts[0].Image)
	})

	t.Run("missing aliases fall back to artist name and provider error skips update", func(t *testing.T) {
		var calls int
		repo := &fakeImageServiceRepo{
			artistsWithoutFn: func(from int32) ([]*models.Artist, error) {
				calls++
				if calls == 1 {
					return []*models.Artist{{ID: 4, Name: "Fallback Artist"}}, nil
				}
				return nil, nil
			},
		}
		provider := &fakeImageServiceProvider{artistErr: errors.New("provider failed")}
		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingArtistImages(context.Background()))
		assert.Equal(t, []string{"Fallback Artist"}, provider.lastArtist.Aliases)
		assert.Empty(t, repo.updateArts)
	})

	t.Run("empty provider url skips update", func(t *testing.T) {
		var calls int
		repo := &fakeImageServiceRepo{
			artistsWithoutFn: func(from int32) ([]*models.Artist, error) {
				calls++
				if calls == 1 {
					return []*models.Artist{{ID: 5, Name: "Empty"}}, nil
				}
				return nil, nil
			},
		}
		provider := &fakeImageServiceProvider{}
		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingArtistImages(context.Background()))
		assert.Empty(t, repo.updateArts)
	})

	t.Run("store error propagated", func(t *testing.T) {
		repo := &fakeImageServiceRepo{
			artistsWithoutFn: func(int32) ([]*models.Artist, error) { return nil, errors.New("db down") },
		}
		err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).FetchMissingArtistImages(context.Background())
		require.ErrorContains(t, err, "FetchMissingArtistImages:")
	})

	t.Run("nil provider is safe", func(t *testing.T) {
		repo := &fakeImageServiceRepo{
			artistsWithoutFn: func(int32) ([]*models.Artist, error) {
				t.Fatal("repository must not be called")
				return nil, nil
			},
		}
		require.NoError(t, newImageService(repo, nil, &fakeImageServiceCache{}).FetchMissingArtistImages(context.Background()))
	})

	t.Run("iterates batches and continues after failures", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), imageTestCtxKey{}, "marker")
		repo := &fakeImageServiceRepo{
			artistsWithoutCtxFn: func(gotCtx context.Context, from int32) ([]*models.Artist, error) {
				assert.Equal(t, "marker", gotCtx.Value(imageTestCtxKey{}))
				switch from {
				case 0:
					return []*models.Artist{
						{ID: 10, Name: "A10", Aliases: []string{"Alias10"}},
						{ID: 20, Name: "A20"},
					}, nil
				case 20:
					return []*models.Artist{
						{ID: 30, Name: "A30", Aliases: []string{"Alias30"}},
						{ID: 35, Name: "A35"},
					}, nil
				case 35:
					return []*models.Artist{{ID: 40, Name: "A40", Aliases: []string{"Alias40"}}}, nil
				default:
					return nil, nil
				}
			},
		}
		repo.updateArtistFn = func(opts db.UpdateArtistOpts) error {
			if opts.ID == 30 {
				return errors.New("update failed")
			}
			return nil
		}
		provider := &fakeImageServiceProvider{
			artistFn: func(gotCtx context.Context, opts ports.ArtistImageOpts) (string, error) {
				assert.Equal(t, "marker", gotCtx.Value(imageTestCtxKey{}))
				switch opts.Aliases[0] {
				case "Alias10":
					return "https://images.example/10.jpg", nil
				case "A20":
					return "", errors.New("provider failed")
				case "Alias30":
					return "https://images.example/30.jpg", nil
				case "A35":
					return "", nil
				case "Alias40":
					return "https://images.example/40.jpg", nil
				default:
					return "", errors.New("unexpected alias")
				}
			},
		}

		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingArtistImages(ctx))
		assert.Equal(t, []int32{0, 20, 35, 40}, repo.artistsFromCalls)
		assert.Equal(t, 5, provider.artistCalls)
		assert.Equal(t, []string{"Alias10"}, provider.artistOpts[0].Aliases)
		assert.Equal(t, []string{"A20"}, provider.artistOpts[1].Aliases, "missing aliases fall back to the artist name")
		assert.Equal(t, []string{"Alias30"}, provider.artistOpts[2].Aliases)
		assert.Equal(t, []string{"A35"}, provider.artistOpts[3].Aliases)
		assert.Equal(t, []string{"Alias40"}, provider.artistOpts[4].Aliases)
		require.Len(t, repo.updateArts, 3)
		assert.Equal(t, []int32{10, 30, 40}, []int32{repo.updateArts[0].ID, repo.updateArts[1].ID, repo.updateArts[2].ID})
		assert.Equal(t, "https://images.example/10.jpg", repo.updateArts[0].ImageSrc)
		assert.Equal(t, "https://images.example/30.jpg", repo.updateArts[1].ImageSrc)
		assert.Equal(t, "https://images.example/40.jpg", repo.updateArts[2].ImageSrc)
		for _, update := range repo.updateArts {
			assert.NotEqual(t, uuid.Nil, update.Image)
		}
	})

	t.Run("context cancellation is propagated", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		repo := &fakeImageServiceRepo{
			artistsWithoutCtxFn: func(gotCtx context.Context, _ int32) ([]*models.Artist, error) {
				require.ErrorIs(t, gotCtx.Err(), context.Canceled)
				return nil, gotCtx.Err()
			},
		}
		provider := &fakeImageServiceProvider{
			artistFn: func(context.Context, ports.ArtistImageOpts) (string, error) {
				t.Fatal("provider must not be called")
				return "", nil
			},
		}
		err := newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingArtistImages(ctx)
		require.ErrorIs(t, err, context.Canceled)
		assert.ErrorContains(t, err, "FetchMissingArtistImages:")
	})
}

func TestFetchMissingAlbumImages(t *testing.T) {
	t.Run("updates missing album image", func(t *testing.T) {
		mbid := uuid.New()
		var calls int
		repo := &fakeImageServiceRepo{
			albumsWithoutFn: func(from int32) ([]*models.Album, error) {
				calls++
				if calls == 1 {
					return []*models.Album{{
						ID:      8,
						Title:   "Album",
						MbzID:   &mbid,
						Artists: []models.SimpleArtist{{Name: "Artist A"}, {Name: "Artist B"}},
					}}, nil
				}
				return nil, nil
			},
		}
		provider := &fakeImageServiceProvider{albumURL: "https://images.example/album.jpg"}
		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingAlbumImages(context.Background()))
		assert.Equal(t, 1, provider.albumCalls)
		assert.Equal(t, []string{"Artist A", "Artist B"}, provider.lastAlbum.Artists)
		assert.Equal(t, "Album", provider.lastAlbum.Album)
		assert.Equal(t, &mbid, provider.lastAlbum.ReleaseMbzID)
		require.Len(t, repo.updateAlbs, 1)
		assert.Equal(t, int32(8), repo.updateAlbs[0].ID)
		assert.Equal(t, provider.albumURL, repo.updateAlbs[0].ImageSrc)
	})

	t.Run("provider error skips update", func(t *testing.T) {
		var calls int
		repo := &fakeImageServiceRepo{
			albumsWithoutFn: func(int32) ([]*models.Album, error) {
				calls++
				if calls == 1 {
					return []*models.Album{{ID: 9, Title: "Album"}}, nil
				}
				return nil, nil
			},
		}
		provider := &fakeImageServiceProvider{albumErr: errors.New("provider failed")}
		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingAlbumImages(context.Background()))
		assert.Empty(t, repo.updateAlbs)
	})

	t.Run("store error propagated", func(t *testing.T) {
		repo := &fakeImageServiceRepo{
			albumsWithoutFn: func(int32) ([]*models.Album, error) { return nil, errors.New("db down") },
		}
		err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).FetchMissingAlbumImages(context.Background())
		require.ErrorContains(t, err, "FetchMissingAlbumImages:")
	})

	t.Run("nil provider is safe", func(t *testing.T) {
		require.NoError(t, newImageService(&fakeImageServiceRepo{}, nil, &fakeImageServiceCache{}).FetchMissingAlbumImages(context.Background()))
	})

	t.Run("iterates batches and continues after failures", func(t *testing.T) {
		mbid7, mbid8, mbid10 := uuid.New(), uuid.New(), uuid.New()
		repo := &fakeImageServiceRepo{
			albumsWithoutCtxFn: func(_ context.Context, from int32) ([]*models.Album, error) {
				switch from {
				case 0:
					return []*models.Album{
						{ID: 7, Title: "Album 7", MbzID: &mbid7, Artists: []models.SimpleArtist{{Name: "Artist 7"}}},
						{ID: 8, Title: "Album 8", MbzID: &mbid8, Artists: []models.SimpleArtist{{Name: "Artist 8a"}, {Name: "Artist 8b"}}},
					}, nil
				case 8:
					return []*models.Album{
						{ID: 9, Title: "Album 9"},
						{ID: 10, Title: "Album 10", MbzID: &mbid10, Artists: []models.SimpleArtist{{Name: "Artist 10"}}},
					}, nil
				default:
					return nil, nil
				}
			},
		}
		repo.updateAlbumFn = func(opts db.UpdateAlbumOpts) error {
			if opts.ID == 9 {
				return errors.New("update failed")
			}
			return nil
		}
		provider := &fakeImageServiceProvider{
			albumFn: func(_ context.Context, opts ports.AlbumImageOpts) (string, error) {
				switch opts.Album {
				case "Album 7":
					return "", errors.New("provider failed")
				case "Album 8":
					return "https://images.example/8.jpg", nil
				case "Album 9":
					return "https://images.example/9.jpg", nil
				case "Album 10":
					return "", nil
				default:
					return "", errors.New("unexpected album")
				}
			},
		}

		require.NoError(t, newImageService(repo, provider, &fakeImageServiceCache{}).FetchMissingAlbumImages(context.Background()))
		assert.Equal(t, []int32{0, 8, 10}, repo.albumsFromCalls)
		assert.Equal(t, 4, provider.albumCalls)
		require.Len(t, provider.albumOpts, 4)
		assert.Equal(t, []string{"Artist 7"}, provider.albumOpts[0].Artists)
		assert.Equal(t, &mbid7, provider.albumOpts[0].ReleaseMbzID)
		assert.Equal(t, []string{"Artist 8a", "Artist 8b"}, provider.albumOpts[1].Artists)
		assert.Equal(t, &mbid8, provider.albumOpts[1].ReleaseMbzID)
		assert.Empty(t, provider.albumOpts[2].Artists)
		assert.Nil(t, provider.albumOpts[2].ReleaseMbzID)
		assert.Equal(t, "Album 10", provider.albumOpts[3].Album)
		assert.Equal(t, &mbid10, provider.albumOpts[3].ReleaseMbzID)
		require.Len(t, repo.updateAlbs, 2)
		assert.Equal(t, int32(8), repo.updateAlbs[0].ID)
		assert.Equal(t, "https://images.example/8.jpg", repo.updateAlbs[0].ImageSrc)
		assert.NotEqual(t, uuid.Nil, repo.updateAlbs[0].Image)
		assert.Equal(t, int32(9), repo.updateAlbs[1].ID)
		assert.Equal(t, "https://images.example/9.jpg", repo.updateAlbs[1].ImageSrc)
	})

	t.Run("context cancellation is propagated", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		repo := &fakeImageServiceRepo{
			albumsWithoutCtxFn: func(gotCtx context.Context, _ int32) ([]*models.Album, error) {
				require.ErrorIs(t, gotCtx.Err(), context.Canceled)
				return nil, gotCtx.Err()
			},
		}
		err := newImageService(repo, &fakeImageServiceProvider{}, &fakeImageServiceCache{}).FetchMissingAlbumImages(ctx)
		require.ErrorIs(t, err, context.Canceled)
		assert.ErrorContains(t, err, "FetchMissingAlbumImages:")
	})
}

func TestMigrateImageCache(t *testing.T) {
	t.Run("no legacy directory is no-op", func(t *testing.T) {
		repo := &fakeImageServiceRepo{uploadedErr: errors.New("must not be called")}
		cache := &fakeImageServiceCache{dir: t.TempDir()}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).MigrateImageCache(context.Background()))
	})

	t.Run("migrates uploaded images and removes legacy files", func(t *testing.T) {
		dir := t.TempDir()
		uploadedID := uuid.New()
		otherID := uuid.New()

		mustWrite := func(path, content string) {
			t.Helper()
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
			require.NoError(t, os.WriteFile(path, []byte(content), 0644))
		}
		mustWrite(filepath.Join(dir, "large", uploadedID.String()), "uploaded")
		mustWrite(filepath.Join(dir, "medium", uploadedID.String()), "duplicate")
		mustWrite(filepath.Join(dir, "large", otherID.String()), "stale")
		mustWrite(filepath.Join(dir, "small", "default_img"), "default")
		mustWrite(filepath.Join(dir, "small", "not-a-uuid"), "junk")

		repo := &fakeImageServiceRepo{uploadedIDs: []uuid.UUID{uploadedID}}
		cache := &fakeImageServiceCache{dir: dir}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).MigrateImageCache(context.Background()))

		dest := cache.BuildImagePath(uploadedID, ports.ImageSizeSource)
		data, err := os.ReadFile(dest)
		require.NoError(t, err)
		assert.Equal(t, "uploaded", string(data))
		assert.NoFileExists(t, filepath.Join(dir, "large", uploadedID.String()))
		assert.NoFileExists(t, filepath.Join(dir, "large", otherID.String()))
		assert.NoFileExists(t, filepath.Join(dir, "medium", uploadedID.String()))
		assert.NoFileExists(t, filepath.Join(dir, "small", "default_img"))
		for _, legacyDir := range []string{"full", "large", "medium", "small"} {
			assert.NoDirExists(t, filepath.Join(dir, legacyDir))
		}
	})

	t.Run("uploaded ids error propagated", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "large"), 0755))
		repo := &fakeImageServiceRepo{uploadedErr: errors.New("db down")}
		cache := &fakeImageServiceCache{dir: dir}
		err := newImageService(repo, &fakeImageServiceProvider{}, cache).MigrateImageCache(context.Background())
		require.ErrorContains(t, err, "MigrateImageCache:")
		require.ErrorContains(t, err, "db down")
	})

	t.Run("migrates uploaded image from full directory", func(t *testing.T) {
		dir := t.TempDir()
		uploadedID := uuid.New()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "large"), 0755))
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "full"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "full", uploadedID.String()), []byte("full-upload"), 0644))

		repo := &fakeImageServiceRepo{uploadedIDs: []uuid.UUID{uploadedID}}
		cache := &fakeImageServiceCache{dir: dir}
		require.NoError(t, newImageService(repo, &fakeImageServiceProvider{}, cache).MigrateImageCache(context.Background()))

		data, err := os.ReadFile(cache.BuildImagePath(uploadedID, ports.ImageSizeSource))
		require.NoError(t, err)
		assert.Equal(t, "full-upload", string(data))
		assert.NoFileExists(t, filepath.Join(dir, "full", uploadedID.String()))
		assert.NoDirExists(t, filepath.Join(dir, "full"))
		assert.NoDirExists(t, filepath.Join(dir, "large"))
	})

	t.Run("read directory error propagated", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "large"), 0755))
		// A regular file where a legacy directory is expected triggers a non-NotExist ReadDir error.
		require.NoError(t, os.WriteFile(filepath.Join(dir, "full"), []byte("not a dir"), 0644))

		cache := &fakeImageServiceCache{dir: dir}
		err := newImageService(&fakeImageServiceRepo{}, &fakeImageServiceProvider{}, cache).MigrateImageCache(context.Background())
		require.Error(t, err)
		assert.ErrorContains(t, err, "MigrateImageCache:")
		assert.ErrorContains(t, err, "failed to read directory")
		assert.ErrorContains(t, err, filepath.Join(dir, "full"))
	})
}
