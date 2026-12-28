package db

import (
	"time"

	"github.com/google/uuid"

	"github.com/gabehf/koito/internal/models"
)

type GetAlbumOpts struct {
	ID            int32
	MusicBrainzID uuid.UUID
	ArtistID      int32
	Title         string
	Titles        []string
	Image         uuid.UUID
}

type GetArtistOpts struct {
	ID            int32
	MusicBrainzID uuid.UUID
	Name          string
	Image         uuid.UUID
}

type GetTrackOpts struct {
	ID            int32
	MusicBrainzID uuid.UUID
	Title         string
	ReleaseID     int32
	ArtistIDs     []int32
}

type SaveTrackOpts struct {
	Title          string
	AlbumID        int32
	ArtistIDs      []int32
	RecordingMbzID uuid.UUID
	Duration       int32
	Aliases        []string
	AliasSource    string
}

type SaveAlbumOpts struct {
	Title          string
	MusicBrainzID  uuid.UUID
	Type           string
	ArtistIDs      []int32
	VariousArtists bool
	Image          uuid.UUID
	ImageSrc       string
	Aliases        []string
}

type SaveArtistOpts struct {
	Name          string
	MusicBrainzID uuid.UUID
	Aliases       []string
	Image         uuid.UUID
	ImageSrc      string
	Country       models.ArtistCountry
	Resolution    models.ArtistResolution
}

type UpdateApiKeyLabelOpts struct {
	UserID int32
	ID     int32
	Label  string
}

type SaveUserOpts struct {
	Username string
	Password string
	Role     models.UserRole
}

type SaveApiKeyOpts struct {
	Key    string
	UserID int32
	Label  string
}

type SaveListenOpts struct {
	TrackID int32
	Time    time.Time
	UserID  int32
	Client  string
}

type FindTrackRedirectOpts struct {
	ArtistNames []string
	Title       string
	Album       string
}

type UpdateTrackOpts struct {
	ID            int32
	MusicBrainzID uuid.UUID
	Duration      int32
	AddArtists    []int32
	RemoveArtists []int32
}

type SwapTrackTitleArtistOpts struct {
	ID        int32
	ClearMBID bool
}

type ResolutionCandidatesUpdate struct {
	Candidates []models.ArtistResolutionCandidate
	FetchedAt  time.Time
	Clear      bool
}

type UpdateArtistOpts struct {
	ID                   int32
	MusicBrainzID        uuid.UUID
	Image                uuid.UUID
	ImageSrc             string
	Country              models.ArtistCountry
	Resolution           models.ArtistResolution
	ResolutionCandidates *ResolutionCandidatesUpdate
}

type GetArtistsByCountryOpts struct {
	GetItemsOpts
	Country string
	Query   string
}

type GetUnresolvedArtistsOpts struct {
	GetItemsOpts
	Query  string
	Reason models.ArtistResolutionReason
}

type UpdateAlbumOpts struct {
	ID                   int32
	MusicBrainzID        uuid.UUID
	Image                uuid.UUID
	ImageSrc             string
	VariousArtistsUpdate bool
	VariousArtistsValue  bool
}

type UpdateUserOpts struct {
	ID       int32
	Username string
	Password string
}

type AddArtistsToAlbumOpts struct {
	AlbumID   int32
	ArtistIDs []int32
}

type AddArtistsToTrackOpts struct {
	TrackID   int32
	ArtistIDs []int32
}

type GetItemsOpts struct {
	Limit     int
	Page      int
	Timeframe Timeframe

	ArtistID int
	AlbumID  int

	TrackID int
}

type ListenActivityOpts struct {
	Step     StepInterval
	Range    int
	Month    int
	Year     int
	Timezone *time.Location
	AlbumID  int32
	ArtistID int32
	TrackID  int32
}

type TimeListenedOpts struct {
	Timeframe Timeframe
	AlbumID   int32
	ArtistID  int32
	TrackID   int32
}

type GetExportPageOpts struct {
	UserID     int32
	ListenedAt time.Time
	TrackID    int32
	Limit      int32
}

type GetInterestOpts struct {
	Buckets  int
	AlbumID  int32
	ArtistID int32
	TrackID  int32
}
