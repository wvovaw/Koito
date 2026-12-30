package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/models"
)

type ArtistRepository interface {
	GetArtist(ctx context.Context, opts db.GetArtistOpts) (*models.Artist, error)
	GetArtistsForAlbum(ctx context.Context, id int32) ([]*models.Artist, error)
	GetArtistsForTrack(ctx context.Context, id int32) ([]*models.Artist, error)
	GetTopArtistsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
	GetAllArtistAliases(ctx context.Context, id int32) ([]models.Alias, error)
	SaveArtist(ctx context.Context, opts db.SaveArtistOpts) (*models.Artist, error)
	SaveArtistAliases(ctx context.Context, id int32, aliases []string, source string) error
	UpdateArtist(ctx context.Context, opts db.UpdateArtistOpts) error
	SetPrimaryArtistAlias(ctx context.Context, id int32, alias string) error
	SetPrimaryAlbumArtist(ctx context.Context, id int32, artistId int32, value bool) error
	SetPrimaryTrackArtist(ctx context.Context, id int32, artistId int32, value bool) error
	DeleteArtist(ctx context.Context, id int32) error
	DeleteArtistAlias(ctx context.Context, id int32, alias string) error
	MergeArtists(ctx context.Context, fromId, toId int32, replaceImage, transferMbid bool) error
	MergeArtistsWithAlbumMerges(ctx context.Context, fromId, toId int32, replaceImage, transferMbid bool, selections []db.AlbumMergeSelection) (db.ArtistMergeResult, error)
	SearchArtists(ctx context.Context, q string) ([]*models.Artist, error)
	CountArtists(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewArtists(ctx context.Context, timeframe db.Timeframe) (int64, error)
	ArtistsWithoutImages(ctx context.Context, from int32) ([]*models.Artist, error)
	ArtistsPendingResolution(ctx context.Context, from int32) ([]*models.Artist, error)
	ArtistsMissingResolutionCandidates(ctx context.Context, from int32) ([]*models.Artist, error)
	GetArtistResolutionCandidates(ctx context.Context, artistID int32) ([]models.ArtistResolutionCandidate, *time.Time, error)
	CountArtistsPendingResolution(ctx context.Context) (int64, error)
	GetArtistCountryCounts(ctx context.Context, timeframe db.Timeframe) (counts []db.ArtistCountryCount, unknown int64, err error)
	GetArtistsByCountryPaginated(ctx context.Context, opts db.GetArtistsByCountryOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
	GetUnresolvedArtistsPaginated(ctx context.Context, opts db.GetUnresolvedArtistsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
}

type AlbumRepository interface {
	GetAlbum(ctx context.Context, opts db.GetAlbumOpts) (*models.Album, error)
	GetAlbumWithNoMbzIDByTitles(ctx context.Context, artistId int32, titles []string) (*models.Album, error)
	GetTopAlbumsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error)
	GetAllAlbumAliases(ctx context.Context, id int32) ([]models.Alias, error)
	SaveAlbum(ctx context.Context, opts db.SaveAlbumOpts) (*models.Album, error)
	SaveAlbumAliases(ctx context.Context, id int32, aliases []string, source string) error
	UpdateAlbum(ctx context.Context, opts db.UpdateAlbumOpts) error
	SetPrimaryAlbumAlias(ctx context.Context, id int32, alias string) error
	AddArtistsToAlbum(ctx context.Context, opts db.AddArtistsToAlbumOpts) error
	DeleteAlbum(ctx context.Context, id int32) error
	DeleteAlbumAlias(ctx context.Context, id int32, alias string) error
	MergeAlbums(ctx context.Context, fromId, toId int32, replaceImage bool) error
	MergeAlbumsWithResult(ctx context.Context, fromId, toId int32, replaceImage bool) (db.ReleaseMergeResult, error)
	SearchAlbums(ctx context.Context, q string) ([]*models.Album, error)
	CountAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error)
	AlbumsWithoutImages(ctx context.Context, from int32) ([]*models.Album, error)
}

type TrackRepository interface {
	GetTrack(ctx context.Context, opts db.GetTrackOpts) (*models.Track, error)
	GetTracksWithNoDurationButHaveMbzID(ctx context.Context, from int32) ([]*models.Track, error)
	GetTopTracksPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error)
	GetAllTrackAliases(ctx context.Context, id int32) ([]models.Alias, error)
	SaveTrack(ctx context.Context, opts db.SaveTrackOpts) (*models.Track, error)
	SaveTrackAliases(ctx context.Context, id int32, aliases []string, source string) error
	UpdateTrack(ctx context.Context, opts db.UpdateTrackOpts) error
	SetPrimaryTrackAlias(ctx context.Context, id int32, alias string) error
	DeleteTrack(ctx context.Context, id int32) error
	DeleteTrackAlias(ctx context.Context, id int32, alias string) error
	MergeTracks(ctx context.Context, fromId, toId int32, createRedirect bool) (int64, error)
	SearchTracks(ctx context.Context, q string) ([]*models.Track, error)
	CountTracks(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewTracks(ctx context.Context, timeframe db.Timeframe) (int64, error)
}

type TrackRedirectRepository interface {
	FindTrackRedirect(ctx context.Context, opts db.FindTrackRedirectOpts) (*models.TrackRedirect, error)
	ListTrackRedirects(ctx context.Context) ([]*models.TrackRedirect, error)
	SetTrackRedirectEnabled(ctx context.Context, id int32, enabled bool) error
	DeleteTrackRedirect(ctx context.Context, id int32) error
}

type ListenRepository interface {
	GetListensPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error)
	GetListenActivity(ctx context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error)
	GetInterest(ctx context.Context, opts db.GetInterestOpts) ([]db.InterestBucket, error)
	SaveListen(ctx context.Context, opts db.SaveListenOpts) error
	DeleteListen(ctx context.Context, userID int32, trackId int32, listenedAt time.Time) error
	DeleteListenByID(ctx context.Context, userID int32, id int32) error
	CountListens(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountListensToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error)
	CountTimeListened(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountTimeListenedToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error)
	GetArtistStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	GetAlbumStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	GetTrackStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	GetFirstListenUnix(ctx context.Context) (int64, error)
	GetActiveDays(ctx context.Context, tz *time.Location) (int, error)
	GetListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error)
	GetLongestListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error)
}

type UserRepository interface {
	GetUserBySession(ctx context.Context, sessionId uuid.UUID) (*models.User, error)
	GetUserByUsername(ctx context.Context, username string) (*models.User, error)
	GetUserByApiKey(ctx context.Context, keyHash string) (*models.User, error)
	GetApiKeysByUserID(ctx context.Context, id int32) ([]models.ApiKey, error)
	SaveApiKey(ctx context.Context, opts db.SaveApiKeyOpts) (*models.ApiKey, error)
	SaveSession(ctx context.Context, userId int32, expiresAt time.Time, persistent bool) (*models.Session, error)
	UpdateUser(ctx context.Context, opts db.UpdateUserOpts) error
	UpdateApiKeyLabel(ctx context.Context, opts db.UpdateApiKeyLabelOpts) error
	RefreshSession(ctx context.Context, sessionId uuid.UUID, expiresAt time.Time) error
	DeleteSession(ctx context.Context, sessionId uuid.UUID) error
	DeleteApiKey(ctx context.Context, userID, id int32) error
}

type ImageRepository interface {
	GetArtist(ctx context.Context, opts db.GetArtistOpts) (*models.Artist, error)
	GetAlbum(ctx context.Context, opts db.GetAlbumOpts) (*models.Album, error)
	UpdateArtist(ctx context.Context, opts db.UpdateArtistOpts) error
	UpdateAlbum(ctx context.Context, opts db.UpdateAlbumOpts) error
	GetAllArtistAliases(ctx context.Context, id int32) ([]models.Alias, error)
	ArtistsWithoutImages(ctx context.Context, from int32) ([]*models.Artist, error)
	AlbumsWithoutImages(ctx context.Context, from int32) ([]*models.Album, error)
	ImageHasAssociation(ctx context.Context, image uuid.UUID) (bool, error)
	ImagesWithAssociations(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	GetImageSource(ctx context.Context, image uuid.UUID) (string, error)
	GetUserUploadedImageIDs(ctx context.Context) ([]uuid.UUID, error)
}

type ExportRepository interface {
	GetExportPage(ctx context.Context, opts db.GetExportPageOpts) ([]*db.ExportItem, error)
}

type DataRepository interface {
	PurgeAllData(ctx context.Context) error
}

type AlbumMergeRepository interface {
	ListAlbumMergeData(ctx context.Context, opts db.AlbumMergeDataOpts) ([]*db.AlbumMergeData, error)
}

type CatalogRepository interface {
	ArtistRepository
	AlbumRepository
	TrackRepository
	TrackRedirectRepository
	ListenRepository
	AlbumMergeRepository
	DataRepository
}

type StatsRepository interface {
	CountListens(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountListensToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error)
	CountTimeListened(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountTimeListenedToItem(ctx context.Context, opts db.TimeListenedOpts) (int64, error)
	GetArtistStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	GetAlbumStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	GetTrackStats(ctx context.Context, timeframe db.Timeframe, ids []int32) (map[int32]db.ItemStats, error)
	CountTracks(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewTracks(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewAlbums(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountArtists(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountNewArtists(ctx context.Context, timeframe db.Timeframe) (int64, error)
	CountArtistsPendingResolution(ctx context.Context) (int64, error)
	GetActiveDays(ctx context.Context, tz *time.Location) (int, error)
	GetListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error)
	GetLongestListenStreak(ctx context.Context, opts db.ListenActivityOpts) (int, error)
	GetListenActivity(ctx context.Context, opts db.ListenActivityOpts) ([]db.ListenActivityItem, error)
	GetFirstListenUnix(ctx context.Context) (int64, error)
	GetListensPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[*models.Listen], error)
	GetInterest(ctx context.Context, opts db.GetInterestOpts) ([]db.InterestBucket, error)
	GetArtist(ctx context.Context, opts db.GetArtistOpts) (*models.Artist, error)
	GetArtistsForAlbum(ctx context.Context, id int32) ([]*models.Artist, error)
	GetArtistsForTrack(ctx context.Context, id int32) ([]*models.Artist, error)
	GetTopArtistsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
	GetAllArtistAliases(ctx context.Context, id int32) ([]models.Alias, error)
	GetArtistCountryCounts(ctx context.Context, timeframe db.Timeframe) (counts []db.ArtistCountryCount, unknown int64, err error)
	GetArtistsByCountryPaginated(ctx context.Context, opts db.GetArtistsByCountryOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
	GetUnresolvedArtistsPaginated(ctx context.Context, opts db.GetUnresolvedArtistsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Artist]], error)
	GetArtistResolutionCandidates(ctx context.Context, artistID int32) ([]models.ArtistResolutionCandidate, *time.Time, error)
	GetAlbum(ctx context.Context, opts db.GetAlbumOpts) (*models.Album, error)
	GetTopAlbumsPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Album]], error)
	GetAllAlbumAliases(ctx context.Context, id int32) ([]models.Alias, error)
	GetTrack(ctx context.Context, opts db.GetTrackOpts) (*models.Track, error)
	GetTopTracksPaginated(ctx context.Context, opts db.GetItemsOpts) (*db.PaginatedResponse[db.RankedItem[*models.Track]], error)
	GetAllTrackAliases(ctx context.Context, id int32) ([]models.Alias, error)
	SearchArtists(ctx context.Context, q string) ([]*models.Artist, error)
	SearchAlbums(ctx context.Context, q string) ([]*models.Album, error)
	SearchTracks(ctx context.Context, q string) ([]*models.Track, error)
}

type AuthRepository = UserRepository

type ImportExportRepository interface {
	GetArtist(ctx context.Context, opts db.GetArtistOpts) (*models.Artist, error)
	GetAlbum(ctx context.Context, opts db.GetAlbumOpts) (*models.Album, error)
	GetTrack(ctx context.Context, opts db.GetTrackOpts) (*models.Track, error)
	SaveArtist(ctx context.Context, opts db.SaveArtistOpts) (*models.Artist, error)
	SaveAlbum(ctx context.Context, opts db.SaveAlbumOpts) (*models.Album, error)
	SaveTrack(ctx context.Context, opts db.SaveTrackOpts) (*models.Track, error)
	SaveListen(ctx context.Context, opts db.SaveListenOpts) error
	GetExportPage(ctx context.Context, opts db.GetExportPageOpts) ([]*db.ExportItem, error)
}

type Repositories struct {
	Artists   ArtistRepository
	Albums    AlbumRepository
	Tracks    TrackRepository
	Redirects TrackRedirectRepository
	Listens   ListenRepository
	Users     UserRepository
	Images    ImageRepository
	Exports   ExportRepository
	Data      DataRepository
}
