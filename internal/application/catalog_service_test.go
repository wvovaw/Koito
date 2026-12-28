package application_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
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

type fakeCache struct {
	values       map[string]any
	expirations  map[string]time.Duration
	deleted      []string
	deletedCount int
}

func newFakeCache() *fakeCache {
	return &fakeCache{
		values:      map[string]any{},
		expirations: map[string]time.Duration{},
	}
}

func (c *fakeCache) Get(key string) (any, bool) {
	v, ok := c.values[key]
	return v, ok
}

func (c *fakeCache) Set(key string, value any, expiration ...time.Duration) {
	c.values[key] = value
	if len(expiration) > 0 {
		c.expirations[key] = expiration[0]
	} else {
		delete(c.expirations, key)
	}
}

func (c *fakeCache) DeletePrefix(prefix string) {
	c.deleted = append(c.deleted, prefix)
	c.deletedCount++
	for key := range c.values {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.values, key)
		}
	}
}

type fakeMusicBrainz struct {
	getArtistFn      func(context.Context, uuid.UUID) (*ports.MusicBrainzArtist, error)
	searchArtistsFn  func(context.Context, string) ([]*ports.MusicBrainzArtist, error)
	getTrackFn       func(context.Context, uuid.UUID) (*ports.MusicBrainzTrack, error)
	getReleaseFn     func(context.Context, uuid.UUID) (*ports.MusicBrainzRelease, error)
	getReleaseTitles func(context.Context, uuid.UUID) ([]string, error)
	getReleaseGroup  func(context.Context, uuid.UUID) (*ports.MusicBrainzReleaseGroup, error)

	getArtistCalls     int
	getTrackCalls      int
	searchArtistsCalls int
}

func (m *fakeMusicBrainz) GetArtist(ctx context.Context, id uuid.UUID) (*ports.MusicBrainzArtist, error) {
	m.getArtistCalls++
	if m.getArtistFn == nil {
		return nil, errors.New("get artist not configured")
	}
	return m.getArtistFn(ctx, id)
}

func (m *fakeMusicBrainz) SearchArtists(ctx context.Context, name string) ([]*ports.MusicBrainzArtist, error) {
	m.searchArtistsCalls++
	if m.searchArtistsFn == nil {
		return nil, errors.New("search artists not configured")
	}
	return m.searchArtistsFn(ctx, name)
}

func (m *fakeMusicBrainz) GetReleaseTitles(ctx context.Context, id uuid.UUID) ([]string, error) {
	if m.getReleaseTitles == nil {
		return nil, errors.New("get release titles not configured")
	}
	return m.getReleaseTitles(ctx, id)
}

func (m *fakeMusicBrainz) GetTrack(ctx context.Context, id uuid.UUID) (*ports.MusicBrainzTrack, error) {
	m.getTrackCalls++
	if m.getTrackFn == nil {
		return nil, errors.New("get track not configured")
	}
	return m.getTrackFn(ctx, id)
}

func (m *fakeMusicBrainz) GetReleaseGroup(ctx context.Context, id uuid.UUID) (*ports.MusicBrainzReleaseGroup, error) {
	if m.getReleaseGroup == nil {
		return nil, errors.New("get release group not configured")
	}
	return m.getReleaseGroup(ctx, id)
}

func (m *fakeMusicBrainz) GetRelease(ctx context.Context, id uuid.UUID) (*ports.MusicBrainzRelease, error) {
	if m.getReleaseFn == nil {
		return nil, errors.New("get release not configured")
	}
	return m.getReleaseFn(ctx, id)
}

func (m *fakeMusicBrainz) Shutdown() {}

type fakeImageCache struct {
	downloads []struct {
		id  uuid.UUID
		url string
	}
	err error
}

func (c *fakeImageCache) DownloadImage(_ context.Context, imgid uuid.UUID, url string) error {
	c.downloads = append(c.downloads, struct {
		id  uuid.UUID
		url string
	}{imgid, url})
	return c.err
}

func (c *fakeImageCache) SaveImage(uuid.UUID, io.Reader) error { return nil }

func (c *fakeImageCache) GetImage(uuid.UUID, string) (*ports.ImageInfo, error) {
	return nil, errors.New("not implemented")
}

func (c *fakeImageCache) DeleteImage(uuid.UUID) error { return nil }

func (c *fakeImageCache) Dir() string { return "" }

func (c *fakeImageCache) BuildImagePath(uuid.UUID, ports.ImageSize) string { return "" }

func (c *fakeImageCache) ForEachCachedImageID(func(uuid.UUID)) error { return nil }

func (c *fakeImageCache) ParseImageSize(string) (ports.ImageSize, error) {
	return "", errors.New("not implemented")
}

type fakeCatalogRepository struct {
	ports.CatalogRepository

	calls map[string]int
	errs  map[string]error

	nextID  int32
	artists map[int32]*models.Artist
	albums  map[int32]*models.Album
	tracks  map[int32]*models.Track

	redirect         *models.TrackRedirect
	redirectList     []*models.TrackRedirect
	countryArtists   []*models.Artist
	candidateArtists []*models.Artist
	savedListens     []db.SaveListenOpts
	savedArtists     []db.SaveArtistOpts
	savedAlbums      []db.SaveAlbumOpts
	savedTracks      []db.SaveTrackOpts
	updateArtists    []db.UpdateArtistOpts
	updateAlbums     []db.UpdateAlbumOpts
	updateTracks     []db.UpdateTrackOpts
	swapTracks       []db.SwapTrackTitleArtistOpts
	albumArtists     map[int32][]int32
	artistAliases    []string
	albumAliases     []string
	trackAliases     []string
	artistMBIDAdds   []db.UpdateArtistOpts
	redirectUpdates  []struct {
		id      int32
		enabled bool
	}
	redirectDeletes []int32
	deletedListens  []struct {
		userID  int32
		trackID int32
		id      int32
	}
	mergeTrackConflicts int64
}

func newFakeCatalogRepository() *fakeCatalogRepository {
	return &fakeCatalogRepository{
		calls:        map[string]int{},
		errs:         map[string]error{},
		nextID:       1,
		artists:      map[int32]*models.Artist{},
		albums:       map[int32]*models.Album{},
		tracks:       map[int32]*models.Track{},
		albumArtists: map[int32][]int32{},
	}
}

func (r *fakeCatalogRepository) record(name string) error {
	if r.calls == nil {
		r.calls = map[string]int{}
	}
	r.calls[name]++
	return r.errs[name]
}

func (r *fakeCatalogRepository) newID() int32 {
	id := r.nextID
	r.nextID++
	return id
}

func (r *fakeCatalogRepository) SaveArtist(_ context.Context, opts db.SaveArtistOpts) (*models.Artist, error) {
	if err := r.record("SaveArtist"); err != nil {
		return nil, err
	}
	r.savedArtists = append(r.savedArtists, opts)
	id := r.newID()
	artist := &models.Artist{ID: id, Name: opts.Name, Aliases: opts.Aliases}
	if opts.MusicBrainzID != uuid.Nil {
		mbid := opts.MusicBrainzID
		artist.MbzID = &mbid
	}
	r.artists[id] = artist
	return artist, nil
}

func (r *fakeCatalogRepository) GetArtist(_ context.Context, opts db.GetArtistOpts) (*models.Artist, error) {
	if err := r.record("GetArtist"); err != nil {
		return nil, err
	}
	for _, a := range r.artists {
		if opts.MusicBrainzID != uuid.Nil && a.MbzID != nil && *a.MbzID == opts.MusicBrainzID {
			return a, nil
		}
		if opts.Name != "" {
			if a.Name == opts.Name {
				return a, nil
			}
			for _, alias := range a.Aliases {
				if alias == opts.Name {
					return a, nil
				}
			}
		}
	}
	return nil, db.ErrNotFound
}

func (r *fakeCatalogRepository) UpdateArtist(_ context.Context, opts db.UpdateArtistOpts) error {
	if err := r.record("UpdateArtist"); err != nil {
		return err
	}
	r.updateArtists = append(r.updateArtists, opts)
	if opts.MusicBrainzID != uuid.Nil {
		r.artistMBIDAdds = append(r.artistMBIDAdds, opts)
	}
	if a, ok := r.artists[opts.ID]; ok && opts.MusicBrainzID != uuid.Nil {
		mbid := opts.MusicBrainzID
		a.MbzID = &mbid
	}
	return nil
}

func (r *fakeCatalogRepository) SaveArtistAliases(_ context.Context, _ int32, aliases []string, _ string) error {
	if err := r.record("SaveArtistAliases"); err != nil {
		return err
	}
	r.artistAliases = append(r.artistAliases, aliases...)
	return nil
}

func (r *fakeCatalogRepository) DeleteArtist(_ context.Context, id int32) error {
	if err := r.record("DeleteArtist"); err != nil {
		return err
	}
	delete(r.artists, id)
	return nil
}

func (r *fakeCatalogRepository) DeleteArtistAlias(_ context.Context, _ int32, _ string) error {
	return r.record("DeleteArtistAlias")
}

func (r *fakeCatalogRepository) SetPrimaryArtistAlias(_ context.Context, _ int32, _ string) error {
	return r.record("SetPrimaryArtistAlias")
}

func (r *fakeCatalogRepository) SetPrimaryAlbumArtist(_ context.Context, _ int32, _ int32, _ bool) error {
	return r.record("SetPrimaryAlbumArtist")
}

func (r *fakeCatalogRepository) SetPrimaryTrackArtist(_ context.Context, _ int32, _ int32, _ bool) error {
	return r.record("SetPrimaryTrackArtist")
}

func (r *fakeCatalogRepository) MergeArtists(_ context.Context, _, _ int32, _, _ bool) error {
	return r.record("MergeArtists")
}

func (r *fakeCatalogRepository) GetAlbum(_ context.Context, opts db.GetAlbumOpts) (*models.Album, error) {
	if err := r.record("GetAlbum"); err != nil {
		return nil, err
	}
	for _, a := range r.albums {
		if opts.MusicBrainzID != uuid.Nil && a.MbzID != nil && *a.MbzID == opts.MusicBrainzID {
			return a, nil
		}
		if opts.ID != 0 && a.ID == opts.ID {
			return a, nil
		}
		if opts.Title != "" && a.Title == opts.Title {
			if opts.ArtistID == 0 {
				return a, nil
			}
			for _, artistID := range r.albumArtists[a.ID] {
				if artistID == opts.ArtistID {
					return a, nil
				}
			}
		}
	}
	return nil, db.ErrNotFound
}

func (r *fakeCatalogRepository) GetAlbumWithNoMbzIDByTitles(_ context.Context, _ int32, _ []string) (*models.Album, error) {
	if err := r.record("GetAlbumWithNoMbzIDByTitles"); err != nil {
		return nil, err
	}
	return nil, db.ErrNotFound
}

func (r *fakeCatalogRepository) SaveAlbum(_ context.Context, opts db.SaveAlbumOpts) (*models.Album, error) {
	if err := r.record("SaveAlbum"); err != nil {
		return nil, err
	}
	r.savedAlbums = append(r.savedAlbums, opts)
	id := r.newID()
	album := &models.Album{ID: id, Title: opts.Title, VariousArtists: opts.VariousArtists}
	if opts.MusicBrainzID != uuid.Nil {
		mbid := opts.MusicBrainzID
		album.MbzID = &mbid
	}
	r.albums[id] = album
	r.albumArtists[id] = append(r.albumArtists[id], opts.ArtistIDs...)
	return album, nil
}

func (r *fakeCatalogRepository) UpdateAlbum(_ context.Context, opts db.UpdateAlbumOpts) error {
	if err := r.record("UpdateAlbum"); err != nil {
		return err
	}
	r.updateAlbums = append(r.updateAlbums, opts)
	if a, ok := r.albums[opts.ID]; ok {
		if opts.MusicBrainzID != uuid.Nil {
			mbid := opts.MusicBrainzID
			a.MbzID = &mbid
		}
		if opts.VariousArtistsUpdate {
			a.VariousArtists = opts.VariousArtistsValue
		}
	}
	return nil
}

func (r *fakeCatalogRepository) SaveAlbumAliases(_ context.Context, _ int32, aliases []string, _ string) error {
	if err := r.record("SaveAlbumAliases"); err != nil {
		return err
	}
	r.albumAliases = append(r.albumAliases, aliases...)
	return nil
}

func (r *fakeCatalogRepository) AddArtistsToAlbum(_ context.Context, opts db.AddArtistsToAlbumOpts) error {
	if err := r.record("AddArtistsToAlbum"); err != nil {
		return err
	}
	r.albumArtists[opts.AlbumID] = append(r.albumArtists[opts.AlbumID], opts.ArtistIDs...)
	return nil
}

func (r *fakeCatalogRepository) DeleteAlbum(_ context.Context, id int32) error {
	if err := r.record("DeleteAlbum"); err != nil {
		return err
	}
	delete(r.albums, id)
	return nil
}

func (r *fakeCatalogRepository) DeleteAlbumAlias(_ context.Context, _ int32, _ string) error {
	return r.record("DeleteAlbumAlias")
}

func (r *fakeCatalogRepository) SetPrimaryAlbumAlias(_ context.Context, _ int32, _ string) error {
	return r.record("SetPrimaryAlbumAlias")
}

func (r *fakeCatalogRepository) MergeAlbums(_ context.Context, _, _ int32, _ bool) error {
	return r.record("MergeAlbums")
}

func (r *fakeCatalogRepository) GetTrack(_ context.Context, opts db.GetTrackOpts) (*models.Track, error) {
	if err := r.record("GetTrack"); err != nil {
		return nil, err
	}
	for _, t := range r.tracks {
		if opts.ID != 0 && t.ID == opts.ID {
			return t, nil
		}
		if opts.MusicBrainzID != uuid.Nil && t.MbzID != nil && *t.MbzID == opts.MusicBrainzID {
			return t, nil
		}
		if opts.Title != "" && t.Title == opts.Title {
			if opts.ReleaseID == 0 || t.AlbumID == opts.ReleaseID {
				return t, nil
			}
		}
	}
	return nil, db.ErrNotFound
}

func (r *fakeCatalogRepository) SaveTrack(_ context.Context, opts db.SaveTrackOpts) (*models.Track, error) {
	if err := r.record("SaveTrack"); err != nil {
		return nil, err
	}
	r.savedTracks = append(r.savedTracks, opts)
	id := r.newID()
	track := &models.Track{ID: id, Title: opts.Title, AlbumID: opts.AlbumID, Duration: opts.Duration}
	if opts.RecordingMbzID != uuid.Nil {
		mbid := opts.RecordingMbzID
		track.MbzID = &mbid
	}
	r.tracks[id] = track
	return track, nil
}

func (r *fakeCatalogRepository) UpdateTrack(_ context.Context, opts db.UpdateTrackOpts) error {
	if err := r.record("UpdateTrack"); err != nil {
		return err
	}
	r.updateTracks = append(r.updateTracks, opts)
	if t, ok := r.tracks[opts.ID]; ok {
		if opts.MusicBrainzID != uuid.Nil {
			mbid := opts.MusicBrainzID
			t.MbzID = &mbid
		}
		if opts.Duration != 0 {
			t.Duration = opts.Duration
		}
	}
	return nil
}

func (r *fakeCatalogRepository) SwapTrackTitleArtist(_ context.Context, opts db.SwapTrackTitleArtistOpts) error {
	if err := r.record("SwapTrackTitleArtist"); err != nil {
		return err
	}
	r.swapTracks = append(r.swapTracks, opts)
	return nil
}

func (r *fakeCatalogRepository) SaveTrackAliases(_ context.Context, _ int32, aliases []string, _ string) error {
	if err := r.record("SaveTrackAliases"); err != nil {
		return err
	}
	r.trackAliases = append(r.trackAliases, aliases...)
	return nil
}

func (r *fakeCatalogRepository) DeleteTrackAlias(_ context.Context, _ int32, _ string) error {
	return r.record("DeleteTrackAlias")
}

func (r *fakeCatalogRepository) SetPrimaryTrackAlias(_ context.Context, _ int32, _ string) error {
	return r.record("SetPrimaryTrackAlias")
}

func (r *fakeCatalogRepository) DeleteTrack(_ context.Context, id int32) error {
	if err := r.record("DeleteTrack"); err != nil {
		return err
	}
	delete(r.tracks, id)
	return nil
}

func (r *fakeCatalogRepository) MergeTracks(_ context.Context, _, _ int32, _ bool) (int64, error) {
	if err := r.record("MergeTracks"); err != nil {
		return 0, err
	}
	return r.mergeTrackConflicts, nil
}

func (r *fakeCatalogRepository) GetTracksWithNoDurationButHaveMbzID(_ context.Context, from int32) ([]*models.Track, error) {
	if err := r.record("GetTracksWithNoDurationButHaveMbzID"); err != nil {
		return nil, err
	}
	var out []*models.Track
	for _, track := range r.tracks {
		if track.ID > from && track.Duration == 0 && track.MbzID != nil && *track.MbzID != uuid.Nil {
			out = append(out, track)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeCatalogRepository) ArtistsPendingResolution(_ context.Context, from int32) ([]*models.Artist, error) {
	if err := r.record("ArtistsPendingResolution"); err != nil {
		return nil, err
	}
	var out []*models.Artist
	for _, artist := range r.countryArtists {
		if artist.ID > from {
			out = append(out, artist)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeCatalogRepository) ArtistsMissingResolutionCandidates(_ context.Context, from int32) ([]*models.Artist, error) {
	if err := r.record("ArtistsMissingResolutionCandidates"); err != nil {
		return nil, err
	}
	var out []*models.Artist
	for _, artist := range r.candidateArtists {
		if artist.ID > from {
			out = append(out, artist)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *fakeCatalogRepository) SaveListen(_ context.Context, opts db.SaveListenOpts) error {
	if err := r.record("SaveListen"); err != nil {
		return err
	}
	r.savedListens = append(r.savedListens, opts)
	return nil
}

func (r *fakeCatalogRepository) DeleteListen(_ context.Context, userID int32, trackID int32, _ time.Time) error {
	if err := r.record("DeleteListen"); err != nil {
		return err
	}
	r.deletedListens = append(r.deletedListens, struct {
		userID  int32
		trackID int32
		id      int32
	}{userID: userID, trackID: trackID})
	return nil
}

func (r *fakeCatalogRepository) DeleteListenByID(_ context.Context, userID int32, id int32) error {
	if err := r.record("DeleteListenByID"); err != nil {
		return err
	}
	r.deletedListens = append(r.deletedListens, struct {
		userID  int32
		trackID int32
		id      int32
	}{userID: userID, id: id})
	return nil
}

func (r *fakeCatalogRepository) PurgeAllData(_ context.Context) error {
	return r.record("PurgeAllData")
}

func (r *fakeCatalogRepository) FindTrackRedirect(_ context.Context, _ db.FindTrackRedirectOpts) (*models.TrackRedirect, error) {
	if err := r.record("FindTrackRedirect"); err != nil {
		return nil, err
	}
	if r.redirect != nil {
		return r.redirect, nil
	}
	return nil, db.ErrNotFound
}

func (r *fakeCatalogRepository) ListTrackRedirects(_ context.Context) ([]*models.TrackRedirect, error) {
	if err := r.record("ListTrackRedirects"); err != nil {
		return nil, err
	}
	return r.redirectList, nil
}

func (r *fakeCatalogRepository) SetTrackRedirectEnabled(_ context.Context, id int32, enabled bool) error {
	if err := r.record("SetTrackRedirectEnabled"); err != nil {
		return err
	}
	r.redirectUpdates = append(r.redirectUpdates, struct {
		id      int32
		enabled bool
	}{id: id, enabled: enabled})
	return nil
}

func (r *fakeCatalogRepository) DeleteTrackRedirect(_ context.Context, id int32) error {
	if err := r.record("DeleteTrackRedirect"); err != nil {
		return err
	}
	r.redirectDeletes = append(r.redirectDeletes, id)
	return nil
}

func TestCatalogServiceSubmitListenCreatesCatalogAndInvalidatesCache(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	cache.values["stats_saved"] = "stale"
	cache.values["unrelated"] = "keep"
	musicBrainz := &fakeMusicBrainz{}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: musicBrainz,
		Cache:       cache,
	})

	listenedAt := time.Unix(1700000000, 500_000_000)
	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:       "New Artist",
		TrackTitle:   "New Track",
		ReleaseTitle: "New Album",
		Duration:     180,
		Time:         listenedAt,
		UserID:       1,
		Client:       "web",
	})
	require.NoError(t, err)

	require.Equal(t, 1, repo.calls["SaveArtist"])
	require.Equal(t, 1, repo.calls["SaveAlbum"])
	require.Equal(t, 1, repo.calls["AddArtistsToAlbum"])
	require.Equal(t, 1, repo.calls["SaveTrack"])
	require.Equal(t, 1, repo.calls["SaveListen"])
	require.Len(t, repo.savedListens, 1)
	track, ok := repo.tracks[repo.savedListens[0].TrackID]
	require.True(t, ok)
	assert.Equal(t, "New Track", track.Title)
	assert.Equal(t, "web", repo.savedListens[0].Client)
	assert.Equal(t, int32(1), repo.savedListens[0].UserID)
	assert.Equal(t, listenedAt.Truncate(time.Second), repo.savedListens[0].Time)
	assert.Equal(t, 0, musicBrainz.getTrackCalls)
	assert.Equal(t, 1, cache.deletedCount)
	assert.Equal(t, []string{application.StatsCacheKeyPrefix}, cache.deleted)
	_, statsCached := cache.Get("stats_saved")
	assert.False(t, statsCached)
	_, unrelatedCached := cache.Get("unrelated")
	assert.True(t, unrelatedCached)
}

func TestCatalogServiceSubmitListenMatchesExistingCatalog(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: &fakeMusicBrainz{},
		Cache:       cache,
	})
	ctx := context.Background()
	opts := application.SubmitListenOpts{
		Artist:       "Same Artist",
		TrackTitle:   "Same Track",
		ReleaseTitle: "Same Album",
		Duration:     200,
		Time:         time.Unix(1700000000, 0),
		UserID:       1,
	}
	require.NoError(t, svc.SubmitListen(ctx, opts))

	opts.Time = opts.Time.Add(time.Minute)
	require.NoError(t, svc.SubmitListen(ctx, opts))

	assert.Equal(t, 1, repo.calls["SaveArtist"])
	assert.Equal(t, 1, repo.calls["SaveAlbum"])
	assert.Equal(t, 1, repo.calls["SaveTrack"])
	assert.Equal(t, 2, repo.calls["SaveListen"])
	require.Len(t, repo.savedListens, 2)
	assert.Equal(t, repo.savedListens[0].TrackID, repo.savedListens[1].TrackID)
	assert.Equal(t, 2, cache.deletedCount)
}

func TestCatalogServiceSubmitListenUsesImagePorts(t *testing.T) {
	repo := newFakeCatalogRepository()
	provider := &fakePortImageProvider{
		artistURL: "https://images.example/artist.jpg",
		albumURL:  "https://images.example/album.jpg",
	}
	imageCache := &fakeImageCache{}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		MusicBrainz:   &fakeMusicBrainz{},
		ImageProvider: provider,
		ImageCache:    imageCache,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:       "Image Artist",
		TrackTitle:   "Image Track",
		ReleaseTitle: "Image Album",
		Duration:     100,
		Time:         time.Unix(1700000000, 0),
		UserID:       1,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, provider.artistCalls)
	assert.Equal(t, 1, provider.albumCalls)
	require.Len(t, imageCache.downloads, 2)
	assert.Equal(t, provider.artistURL, imageCache.downloads[0].url)
	assert.Equal(t, provider.albumURL, imageCache.downloads[1].url)
	assert.NotEqual(t, uuid.Nil, imageCache.downloads[0].id)
	require.Len(t, repo.savedArtists, 1)
	assert.NotEqual(t, uuid.Nil, repo.savedArtists[0].Image)
	assert.Equal(t, provider.artistURL, repo.savedArtists[0].ImageSrc)
}

func TestCatalogServiceSubmitListenAppliesRedirect(t *testing.T) {
	repo := newFakeCatalogRepository()
	repo.redirect = &models.TrackRedirect{ID: 1, TargetTrackID: 7}
	repo.tracks[7] = &models.Track{ID: 7, Title: "Target Track", Duration: 100}
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: &fakeMusicBrainz{},
		Cache:       cache,
	})
	ctx := context.Background()

	err := svc.SubmitListen(ctx, application.SubmitListenOpts{
		Artist:       "Old Artist",
		TrackTitle:   "Old Track",
		ReleaseTitle: "Old Album",
		Time:         time.Unix(1700000000, 0),
		UserID:       5,
		IsNowPlaying: true,
	})
	require.NoError(t, err)

	assert.Zero(t, repo.calls["SaveArtist"])
	assert.Zero(t, repo.calls["SaveAlbum"])
	assert.Zero(t, repo.calls["SaveTrack"])
	require.Len(t, repo.savedListens, 1)
	assert.Equal(t, int32(7), repo.savedListens[0].TrackID)
	value, ok := cache.Get("1")
	require.True(t, ok)
	assert.Equal(t, int32(7), value)
	assert.Equal(t, 100*time.Second, cache.expirations["1"])
	assert.Equal(t, 1, cache.deletedCount)

	err = svc.SubmitListen(ctx, application.SubmitListenOpts{
		Artist:         "Old Artist",
		TrackTitle:     "Old Track",
		Time:           time.Unix(1700000001, 0),
		UserID:         5,
		IsNowPlaying:   true,
		SkipSaveListen: true,
	})
	require.NoError(t, err)
	assert.Len(t, repo.savedListens, 1)
	assert.Equal(t, 1, cache.deletedCount)
}

func TestCatalogServiceSubmitListenUpdatesNowPlayingFromNormalFlow(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: &fakeMusicBrainz{},
		Cache:       cache,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:         "Now Artist",
		TrackTitle:     "Now Track",
		ReleaseTitle:   "Now Album",
		Duration:       180,
		Time:           time.Unix(1700000000, 0),
		UserID:         1,
		IsNowPlaying:   true,
		SkipSaveListen: true,
	})
	require.NoError(t, err)
	assert.Zero(t, repo.calls["SaveListen"])
	require.Len(t, repo.tracks, 1)
	var trackID int32
	for id := range repo.tracks {
		trackID = id
	}
	value, ok := cache.Get("1")
	require.True(t, ok)
	assert.Equal(t, trackID, value)
	assert.Equal(t, 180*time.Second, cache.expirations["1"])
	assert.Zero(t, cache.deletedCount)
}

func TestCatalogServiceSubmitListenValidationAndSaveError(t *testing.T) {
	ctx := context.Background()

	t.Run("missing artist", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		cache := newFakeCache()
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, MusicBrainz: &fakeMusicBrainz{}, Cache: cache})
		err := svc.SubmitListen(ctx, application.SubmitListenOpts{TrackTitle: "Track", Time: time.Now(), UserID: 1})
		require.Error(t, err)
		assert.Empty(t, repo.calls)
		assert.Zero(t, cache.deletedCount)
	})

	t.Run("missing track title", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, MusicBrainz: &fakeMusicBrainz{}})
		err := svc.SubmitListen(ctx, application.SubmitListenOpts{Artist: "Artist", Time: time.Now(), UserID: 1})
		require.Error(t, err)
		assert.Empty(t, repo.calls)
	})

	t.Run("save listen error is propagated without invalidation", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		wantErr := errors.New("save failed")
		repo.errs["SaveListen"] = wantErr
		cache := newFakeCache()
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, MusicBrainz: &fakeMusicBrainz{}, Cache: cache})
		err := svc.SubmitListen(ctx, application.SubmitListenOpts{
			Artist:       "Error Artist",
			TrackTitle:   "Error Track",
			ReleaseTitle: "Error Album",
			Duration:     10,
			Time:         time.Unix(1700000000, 0),
			UserID:       1,
		})
		require.ErrorIs(t, err, wantErr)
		assert.Zero(t, cache.deletedCount)
	})
}

func TestCatalogServiceSubmitListenBackfillsDurationFromMusicBrainz(t *testing.T) {
	repo := newFakeCatalogRepository()
	mbid := uuid.New()
	repo.nextID = 10
	repo.artists[1] = &models.Artist{ID: 1, Name: "Artist"}
	repo.albums[2] = &models.Album{ID: 2, Title: "Album"}
	repo.albumArtists[2] = []int32{1}
	repo.tracks[3] = &models.Track{ID: 3, Title: "Track", AlbumID: 2, Duration: 0, MbzID: &mbid}
	musicBrainz := &fakeMusicBrainz{
		getTrackFn: func(_ context.Context, id uuid.UUID) (*ports.MusicBrainzTrack, error) {
			require.Equal(t, mbid, id)
			return &ports.MusicBrainzTrack{Title: "Track", LengthMs: 191000}, nil
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: musicBrainz,
	})

	err := svc.SubmitListen(context.Background(), application.SubmitListenOpts{
		Artist:       "Artist",
		TrackTitle:   "Track",
		ReleaseTitle: "Album",
		Time:         time.Unix(1700000000, 0),
		UserID:       1,
	})
	require.NoError(t, err)
	assert.Equal(t, 1, musicBrainz.getTrackCalls)
	require.NotEmpty(t, repo.updateTracks)
	assert.Equal(t, int32(3), repo.updateTracks[0].ID)
	assert.Equal(t, int32(191), repo.updateTracks[0].Duration)
	require.Len(t, repo.savedListens, 1)
	assert.Equal(t, int32(3), repo.savedListens[0].TrackID)
}

func TestCatalogServiceMutationsInvalidateCacheAndPropagateErrors(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		call     string
		failure  string
		mutation func(*application.CatalogService) error
	}{
		{
			name:    "merge artists",
			call:    "MergeArtists",
			failure: "MergeArtists",
			mutation: func(svc *application.CatalogService) error {
				return svc.MergeArtists(ctx, 1, 2, true, false)
			},
		},
		{
			name:    "merge albums",
			call:    "MergeAlbums",
			failure: "MergeAlbums",
			mutation: func(svc *application.CatalogService) error {
				return svc.MergeAlbums(ctx, 1, 2, true)
			},
		},
		{
			name:    "merge tracks",
			call:    "MergeTracks",
			failure: "MergeTracks",
			mutation: func(svc *application.CatalogService) error {
				_, err := svc.MergeTracks(ctx, 1, 2, true)
				return err
			},
		},
		{
			name:    "swap track title artist",
			call:    "SwapTrackTitleArtist",
			failure: "SwapTrackTitleArtist",
			mutation: func(svc *application.CatalogService) error {
				return svc.SwapTrackTitleArtist(ctx, 1, true)
			},
		},
		{
			name:    "delete listen",
			call:    "DeleteListen",
			failure: "DeleteListen",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteListen(ctx, 1, 2, time.Unix(1000, 0))
			},
		},
		{
			name:    "delete listen by id",
			call:    "DeleteListenByID",
			failure: "DeleteListenByID",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteListenByID(ctx, 1, 2)
			},
		},
		{
			name:    "purge all data",
			call:    "PurgeAllData",
			failure: "PurgeAllData",
			mutation: func(svc *application.CatalogService) error {
				return svc.PurgeAllData(ctx)
			},
		},
		{
			name:    "delete artist",
			call:    "DeleteArtist",
			failure: "DeleteArtist",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteArtist(ctx, 1)
			},
		},
		{
			name:    "delete album",
			call:    "DeleteAlbum",
			failure: "DeleteAlbum",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteAlbum(ctx, 1)
			},
		},
		{
			name:    "delete track",
			call:    "DeleteTrack",
			failure: "DeleteTrack",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteTrack(ctx, 1)
			},
		},
		{
			name:    "create artist alias",
			call:    "SaveArtistAliases",
			failure: "SaveArtistAliases",
			mutation: func(svc *application.CatalogService) error {
				return svc.CreateArtistAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "delete artist alias",
			call:    "DeleteArtistAlias",
			failure: "DeleteArtistAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteArtistAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "set primary artist alias",
			call:    "SetPrimaryArtistAlias",
			failure: "SetPrimaryArtistAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetPrimaryArtistAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "create album alias",
			call:    "SaveAlbumAliases",
			failure: "SaveAlbumAliases",
			mutation: func(svc *application.CatalogService) error {
				return svc.CreateAlbumAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "delete album alias",
			call:    "DeleteAlbumAlias",
			failure: "DeleteAlbumAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteAlbumAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "set primary album alias",
			call:    "SetPrimaryAlbumAlias",
			failure: "SetPrimaryAlbumAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetPrimaryAlbumAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "set primary album artist",
			call:    "SetPrimaryAlbumArtist",
			failure: "SetPrimaryAlbumArtist",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetPrimaryAlbumArtist(ctx, 1, 2, true)
			},
		},
		{
			name:    "create track alias",
			call:    "SaveTrackAliases",
			failure: "SaveTrackAliases",
			mutation: func(svc *application.CatalogService) error {
				return svc.CreateTrackAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "delete track alias",
			call:    "DeleteTrackAlias",
			failure: "DeleteTrackAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteTrackAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "set primary track alias",
			call:    "SetPrimaryTrackAlias",
			failure: "SetPrimaryTrackAlias",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetPrimaryTrackAlias(ctx, 1, "Alias")
			},
		},
		{
			name:    "set primary track artist",
			call:    "SetPrimaryTrackArtist",
			failure: "SetPrimaryTrackArtist",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetPrimaryTrackArtist(ctx, 1, 2, true)
			},
		},
		{
			name:    "add track artists",
			call:    "UpdateTrack",
			failure: "UpdateTrack",
			mutation: func(svc *application.CatalogService) error {
				return svc.AddTrackArtists(ctx, 1, []int32{2, 3})
			},
		},
		{
			name:    "remove track artist",
			call:    "UpdateTrack",
			failure: "UpdateTrack",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteTrackArtist(ctx, 1, 2)
			},
		},
		{
			name:    "update artist",
			call:    "UpdateArtist",
			failure: "UpdateArtist",
			mutation: func(svc *application.CatalogService) error {
				return svc.UpdateArtist(ctx, 1, uuid.New())
			},
		},
		{
			name:    "update album",
			call:    "UpdateAlbum",
			failure: "UpdateAlbum",
			mutation: func(svc *application.CatalogService) error {
				return svc.UpdateAlbum(ctx, 1, uuid.New(), nil)
			},
		},
		{
			name:    "update track",
			call:    "UpdateTrack",
			failure: "UpdateTrack",
			mutation: func(svc *application.CatalogService) error {
				return svc.UpdateTrack(ctx, 1, uuid.New())
			},
		},
		{
			name:    "enable redirect",
			call:    "SetTrackRedirectEnabled",
			failure: "SetTrackRedirectEnabled",
			mutation: func(svc *application.CatalogService) error {
				return svc.SetTrackRedirectEnabled(ctx, 1, false)
			},
		},
		{
			name:    "delete redirect",
			call:    "DeleteTrackRedirect",
			failure: "DeleteTrackRedirect",
			mutation: func(svc *application.CatalogService) error {
				return svc.DeleteTrackRedirect(ctx, 1)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeCatalogRepository()
			cache := newFakeCache()
			svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

			require.NoError(t, tc.mutation(svc))
			assert.Greater(t, repo.calls[tc.call], 0)
			assert.Equal(t, 1, cache.deletedCount)

			failingRepo := newFakeCatalogRepository()
			sentinel := fmt.Errorf("failed %s", tc.call)
			failingRepo.errs[tc.failure] = sentinel
			failingCache := newFakeCache()
			failingSvc := application.NewCatalogService(application.CatalogDeps{Repository: failingRepo, Cache: failingCache})
			err := tc.mutation(failingSvc)
			require.ErrorIs(t, err, sentinel)
			assert.Zero(t, failingCache.deletedCount)
		})
	}
}

func TestCatalogServiceUpdateAlbumVariousArtists(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

	enabled := true
	require.NoError(t, svc.UpdateAlbum(context.Background(), 5, uuid.Nil, &enabled))
	require.Len(t, repo.updateAlbums, 1)
	assert.Equal(t, db.UpdateAlbumOpts{ID: 5, VariousArtistsUpdate: true, VariousArtistsValue: true}, repo.updateAlbums[0])
	assert.Equal(t, 1, cache.deletedCount)

	disabled := false
	require.NoError(t, svc.UpdateAlbum(context.Background(), 5, uuid.Nil, &disabled))
	require.Len(t, repo.updateAlbums, 2)
	assert.True(t, repo.updateAlbums[1].VariousArtistsUpdate)
	assert.False(t, repo.updateAlbums[1].VariousArtistsValue)
	assert.Equal(t, 2, cache.deletedCount)
}

func TestCatalogServiceAssociateValidation(t *testing.T) {
	ctx := context.Background()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  newFakeCatalogRepository(),
		MusicBrainz: &fakeMusicBrainz{},
	})

	t.Run("track requires title, artists and album", func(t *testing.T) {
		_, err := svc.AssociateTrack(ctx, application.AssociateTrackOpts{ArtistIDs: []int32{1}, AlbumID: 1})
		require.ErrorContains(t, err, "TrackName")
		_, err = svc.AssociateTrack(ctx, application.AssociateTrackOpts{TrackName: "T", AlbumID: 1})
		require.ErrorContains(t, err, "at least one artist id")
		_, err = svc.AssociateTrack(ctx, application.AssociateTrackOpts{TrackName: "T", ArtistIDs: []int32{1}})
		require.ErrorContains(t, err, "release group id")
	})

	t.Run("album requires track name", func(t *testing.T) {
		_, err := svc.AssociateAlbum(ctx, application.AssociateAlbumOpts{Artists: []*models.Artist{{ID: 1}}})
		require.ErrorContains(t, err, "TrackName")
	})

	t.Run("track repository errors propagate", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		wantErr := errors.New("track lookup failed")
		repo.errs["GetTrack"] = wantErr
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo})
		_, err := svc.AssociateTrack(ctx, application.AssociateTrackOpts{TrackName: "T", ArtistIDs: []int32{1}, AlbumID: 1})
		require.ErrorIs(t, err, wantErr)

		mbid := uuid.New()
		_, err = svc.AssociateTrack(ctx, application.AssociateTrackOpts{TrackName: "T", ArtistIDs: []int32{1}, AlbumID: 1, TrackMbzID: mbid})
		require.ErrorIs(t, err, wantErr)

		repo = newFakeCatalogRepository()
		repo.errs["SaveTrack"] = wantErr
		svc = application.NewCatalogService(application.CatalogDeps{Repository: repo})
		_, err = svc.AssociateTrack(ctx, application.AssociateTrackOpts{TrackName: "T", ArtistIDs: []int32{1}, AlbumID: 1})
		require.ErrorIs(t, err, wantErr)
	})
}

func TestCatalogServiceAssociateArtistsMBIDMappingFallback(t *testing.T) {
	ctx := context.Background()
	mbid := uuid.New()

	t.Run("existing artist by name gets missing mbid and update error propagates", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		repo.artists[1] = &models.Artist{ID: 1, Name: "Artist Alias"}
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo})

		got, err := svc.AssociateArtists(ctx, application.AssociateArtistsOpts{
			ArtistMbidMap: []application.ArtistMbidMap{{Artist: "Artist Alias", Mbid: mbid}},
		})
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, int32(1), got[0].ID)
		require.NotNil(t, got[0].MbzID)
		assert.Equal(t, mbid, *got[0].MbzID)
		assert.NotEmpty(t, repo.updateArtists)

		errRepo := newFakeCatalogRepository()
		errRepo.artists[1] = &models.Artist{ID: 1, Name: "Artist Alias"}
		sentinel := errors.New("update failed")
		errRepo.errs["UpdateArtist"] = sentinel
		_, err = application.NewCatalogService(application.CatalogDeps{Repository: errRepo}).AssociateArtists(ctx, application.AssociateArtistsOpts{
			ArtistMbidMap: []application.ArtistMbidMap{{Artist: "Artist Alias", Mbid: mbid}},
		})
		require.ErrorIs(t, err, sentinel)
	})

	t.Run("repository lookup error propagates", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		sentinel := errors.New("lookup failed")
		repo.errs["GetArtist"] = sentinel
		_, err := application.NewCatalogService(application.CatalogDeps{Repository: repo}).AssociateArtists(ctx, application.AssociateArtistsOpts{
			ArtistMbidMap: []application.ArtistMbidMap{{Artist: "Artist Alias", Mbid: mbid}},
		})
		require.ErrorIs(t, err, sentinel)
	})
}

func TestCatalogServiceMergeArtistsRejectsSelfMerge(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

	err := svc.MergeArtists(context.Background(), 3, 3, false, false)
	require.ErrorIs(t, err, application.ErrInvalidInput)
	assert.Contains(t, err.Error(), "source and target artists must differ")
	assert.Zero(t, repo.calls["MergeArtists"])
	assert.Zero(t, cache.deletedCount)
}

func TestCatalogServiceMergeTracksReturnsConflictCount(t *testing.T) {
	repo := newFakeCatalogRepository()
	repo.mergeTrackConflicts = 3
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

	conflicts, err := svc.MergeTracks(context.Background(), 1, 2, false)
	require.NoError(t, err)
	assert.Equal(t, int64(3), conflicts)
	assert.Equal(t, 1, cache.deletedCount)
}

func TestCatalogServiceSwapTrackTitleArtistForwardsOptions(t *testing.T) {
	repo := newFakeCatalogRepository()
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

	require.NoError(t, svc.SwapTrackTitleArtist(context.Background(), 7, false))

	require.Len(t, repo.swapTracks, 1)
	assert.Equal(t, db.SwapTrackTitleArtistOpts{ID: 7, ClearMBID: false}, repo.swapTracks[0])
	assert.Equal(t, 1, cache.deletedCount)
}

func TestCatalogServiceTrackRedirects(t *testing.T) {
	ctx := context.Background()
	repo := newFakeCatalogRepository()
	repo.redirectList = []*models.TrackRedirect{{ID: 1, Enabled: true}}
	cache := newFakeCache()
	svc := application.NewCatalogService(application.CatalogDeps{Repository: repo, Cache: cache})

	redirects, err := svc.ListTrackRedirects(ctx)
	require.NoError(t, err)
	assert.Equal(t, repo.redirectList, redirects)
	assert.Zero(t, cache.deletedCount)

	require.NoError(t, svc.SetTrackRedirectEnabled(ctx, 1, false))
	require.Len(t, repo.redirectUpdates, 1)
	assert.Equal(t, int32(1), repo.redirectUpdates[0].id)
	assert.False(t, repo.redirectUpdates[0].enabled)
	assert.Equal(t, 1, cache.deletedCount)

	require.NoError(t, svc.DeleteTrackRedirect(ctx, 2))
	assert.Equal(t, []int32{2}, repo.redirectDeletes)
	assert.Equal(t, 2, cache.deletedCount)

	t.Run("not found error is preserved", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		repo.errs["SetTrackRedirectEnabled"] = fmt.Errorf("SetTrackRedirectEnabled: %w", db.ErrNotFound)
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo})
		err := svc.SetTrackRedirectEnabled(ctx, 1, true)
		require.ErrorIs(t, err, application.ErrNotFound)
	})

	t.Run("list error is propagated", func(t *testing.T) {
		repo := newFakeCatalogRepository()
		wantErr := errors.New("list failed")
		repo.errs["ListTrackRedirects"] = wantErr
		svc := application.NewCatalogService(application.CatalogDeps{Repository: repo})
		_, err := svc.ListTrackRedirects(ctx)
		require.ErrorIs(t, err, wantErr)
	})
}

func TestCatalogServiceBackfillArtistResolutionUsesPortsAndState(t *testing.T) {
	mbid := uuid.New()
	repo := newFakeCatalogRepository()
	repo.countryArtists = []*models.Artist{{ID: 1, Name: "Artist A", MbzID: &mbid}}
	state := application.NewArtistResolutionBackfillState()
	runningDuringCall := false
	musicBrainz := &fakeMusicBrainz{
		getArtistFn: func(_ context.Context, id uuid.UUID) (*ports.MusicBrainzArtist, error) {
			require.Equal(t, mbid, id)
			runningDuringCall = state.Running()
			return &ports.MusicBrainzArtist{
				Name: "Artist A",
				Area: ports.MusicBrainzArea{Iso3166_1Codes: []string{"jp"}},
			}, nil
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		MusicBrainz:   musicBrainz,
		BackfillState: state,
	})

	require.NoError(t, svc.BackfillArtistResolution(context.Background()))
	assert.True(t, runningDuringCall)
	assert.False(t, state.Running())
	require.Len(t, repo.updateArtists, 1)
	assert.Equal(t, int32(1), repo.updateArtists[0].ID)
	assert.Equal(t, "JP", repo.updateArtists[0].Country.Country)
	assert.Equal(t, db.InformationSourceMusicBrainz, repo.updateArtists[0].Country.Source)
	assert.Equal(t, models.ArtistResolutionResolved, repo.updateArtists[0].Resolution.Status)
	assert.Nil(t, repo.updateArtists[0].Resolution.Reason)
	assert.Equal(t, 2, repo.calls["ArtistsPendingResolution"])
}

func TestCatalogServiceBackfillArtistResolutionResetsStateOnError(t *testing.T) {
	repo := newFakeCatalogRepository()
	wantErr := errors.New("database unavailable")
	repo.errs["ArtistsPendingResolution"] = wantErr
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		MusicBrainz:   &fakeMusicBrainz{},
		BackfillState: state,
	})

	err := svc.BackfillArtistResolution(context.Background())
	require.ErrorIs(t, err, wantErr)
	assert.False(t, state.Running())
}

func TestCatalogServiceBackfillArtistResolutionResetsStateOnEarlyReturn(t *testing.T) {
	repo := newFakeCatalogRepository()
	state := application.NewArtistResolutionBackfillState()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:    repo,
		BackfillState: state,
	})

	err := svc.BackfillArtistResolution(context.Background())
	require.ErrorContains(t, err, "musicbrainz caller not configured")
	assert.False(t, state.Running())

	svc.MusicBrainz = &fakeMusicBrainz{}
	require.NoError(t, svc.BackfillArtistResolution(context.Background()))
	assert.False(t, state.Running())
	assert.NotZero(t, repo.calls["ArtistsPendingResolution"])
}

func TestCatalogServiceBackfillTrackDurationsUsesPorts(t *testing.T) {
	mbid := uuid.New()
	repo := newFakeCatalogRepository()
	repo.nextID = 10
	repo.tracks[1] = &models.Track{ID: 1, Title: "Track", MbzID: &mbid, Duration: 0}
	musicBrainz := &fakeMusicBrainz{
		getTrackFn: func(_ context.Context, id uuid.UUID) (*ports.MusicBrainzTrack, error) {
			require.Equal(t, mbid, id)
			return &ports.MusicBrainzTrack{Title: "Track", LengthMs: 191000}, nil
		},
	}
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: musicBrainz,
	})

	require.NoError(t, svc.BackfillTrackDurationsFromMusicBrainz(context.Background()))
	assert.Equal(t, 1, musicBrainz.getTrackCalls)
	require.Len(t, repo.updateTracks, 1)
	assert.Equal(t, int32(1), repo.updateTracks[0].ID)
	assert.Equal(t, int32(191), repo.updateTracks[0].Duration)
}

func TestCatalogServiceBackfillCancelledContextIsNoOp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	repo := newFakeCatalogRepository()
	svc := application.NewCatalogService(application.CatalogDeps{
		Repository:  repo,
		MusicBrainz: &fakeMusicBrainz{},
	})
	require.NoError(t, svc.BackfillArtistResolution(ctx))
	assert.Zero(t, repo.calls["ArtistsPendingResolution"])
}
