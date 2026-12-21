package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"github.com/gabehf/koito/internal/application/ports"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/utils"
)

const ImageSourceUserUpload = "User Upload"

// ImageError carries a user-facing message and whether the failure is internal.
type ImageError struct {
	Message  string
	Internal bool
}

func (e *ImageError) Error() string {
	return e.Message
}

func imageInputError(message string) error {
	return &ImageError{Message: message}
}

func imageInternalError(message string) error {
	return &ImageError{Message: message, Internal: true}
}

type ImageDeps struct {
	Repository    ports.ImageRepository
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Clock         ports.Clock
	TxManager     ports.TxManager
}

type ImageService struct {
	Repository    ports.ImageRepository
	ImageProvider ports.ImageProvider
	ImageCache    ports.ImageCache
	Clock         ports.Clock
	TxManager     ports.TxManager
	downloadGroup singleflight.Group
}

func NewImageService(deps ImageDeps) *ImageService {
	return &ImageService{
		Repository:    deps.Repository,
		ImageProvider: deps.ImageProvider,
		ImageCache:    deps.ImageCache,
		Clock:         deps.Clock,
		TxManager:     deps.TxManager,
	}
}

type ImageInput struct {
	URL  string
	File io.ReadSeeker
}

type ImageReplaceResult struct {
	ID     uuid.UUID
	Source string
}

type ImageServeResult struct {
	Image      *ports.ImageInfo
	DefaultSVG []byte
}

// ReplaceArtistImage replaces the artist's image from a URL or uploaded file.
func (s *ImageService) ReplaceArtistImage(ctx context.Context, artistID int32, input ImageInput) (*ImageReplaceResult, error) {
	artist, err := s.Repository.GetArtist(ctx, db.GetArtistOpts{ID: artistID})
	if err != nil || artist == nil {
		return nil, imageInputError("artist with specified id could not be found")
	}
	return s.replaceImage(
		ctx,
		input,
		func(id uuid.UUID, src string) error {
			return s.Repository.UpdateArtist(ctx, db.UpdateArtistOpts{
				ID:       artistID,
				Image:    id,
				ImageSrc: src,
			})
		},
		artist.Image.Small,
		"artist image could not be updated",
	)
}

// ReplaceAlbumImage replaces the album's image from a URL or uploaded file.
func (s *ImageService) ReplaceAlbumImage(ctx context.Context, albumID int32, input ImageInput) (*ImageReplaceResult, error) {
	album, err := s.Repository.GetAlbum(ctx, db.GetAlbumOpts{ID: albumID})
	if err != nil || album == nil {
		return nil, imageInputError("album with specified id could not be found")
	}
	return s.replaceImage(
		ctx,
		input,
		func(id uuid.UUID, src string) error {
			return s.Repository.UpdateAlbum(ctx, db.UpdateAlbumOpts{
				ID:       albumID,
				Image:    id,
				ImageSrc: src,
			})
		},
		album.Image.Small,
		"album image could not be updated",
	)
}

func (s *ImageService) replaceImage(
	ctx context.Context,
	input ImageInput,
	update func(id uuid.UUID, src string) error,
	oldImageLink string,
	updateErrorMessage string,
) (*ImageReplaceResult, error) {
	id, src, err := s.resolveImage(ctx, input)
	if err != nil {
		return nil, err
	}
	if err := update(id, src); err != nil {
		return nil, imageInternalError(updateErrorMessage)
	}
	if oldImageLink != "" {
		if oldID := parseOldImage(oldImageLink); oldID != nil {
			if err := s.ImageCache.DeleteImage(*oldID); err != nil {
				return nil, imageInternalError("could not delete old image file")
			}
		}
	}
	return &ImageReplaceResult{ID: id, Source: src}, nil
}

func (s *ImageService) resolveImage(ctx context.Context, input ImageInput) (uuid.UUID, string, error) {
	id := uuid.New()
	if input.URL != "" {
		if s.ImageProvider == nil || s.ImageProvider.ValidateImageURL(ctx, input.URL) != nil {
			return uuid.UUID{}, "", imageInputError("url is invalid or not an image file")
		}
		if err := s.ImageCache.DownloadImage(ctx, id, input.URL); err != nil {
			return uuid.UUID{}, "", imageInputError("failed to cache image")
		}
		return id, input.URL, nil
	}
	if input.File == nil {
		return uuid.UUID{}, "", imageInputError("invalid file")
	}
	buf := make([]byte, 512)
	if _, err := input.File.Read(buf); err != nil {
		return uuid.UUID{}, "", imageInputError("could not read file")
	}
	if !strings.HasPrefix(http.DetectContentType(buf), "image/") {
		return uuid.UUID{}, "", imageInputError("only image uploads are allowed")
	}
	if _, err := input.File.Seek(0, io.SeekStart); err != nil {
		return uuid.UUID{}, "", imageInputError("could not seek file")
	}
	if err := s.ImageCache.SaveImage(id, input.File); err != nil {
		return uuid.UUID{}, "", imageInputError("could not save file")
	}
	return id, ImageSourceUserUpload, nil
}

// parses the image id from /image/{uuid}/size.webp style links
func parseOldImage(link string) *uuid.UUID {
	ss := strings.Split(link, "/")
	if len(ss) < 4 {
		return nil
	}
	parsed, err := uuid.Parse(ss[2])
	if err != nil {
		return nil
	}
	return &parsed
}

// GetImage returns the cached image, redownloading it from its source on a
// cache miss and falling back to the default SVG when the download fails.
func (s *ImageService) GetImage(ctx context.Context, imgid uuid.UUID, filename string) (*ImageServeResult, error) {
	if _, err := s.ImageCache.ParseImageSize(filename); err != nil {
		return nil, ErrNotFound
	}
	image, err := s.ImageCache.GetImage(imgid, filename)
	if errors.Is(err, fs.ErrNotExist) {
		return s.redownloadImage(ctx, imgid, filename)
	}
	if err != nil {
		return nil, err
	}
	return &ImageServeResult{Image: image}, nil
}

func (s *ImageService) redownloadImage(ctx context.Context, imgid uuid.UUID, filename string) (*ImageServeResult, error) {
	src, err := s.Repository.GetImageSource(ctx, imgid)
	if errors.Is(err, db.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, err, _ = s.downloadGroup.Do(imgid.String(), func() (any, error) {
		if err := s.ImageCache.DownloadImage(ctx, imgid, src); err != nil {
			return nil, err
		}
		return nil, nil
	})
	if err != nil {
		imageSize, parseErr := s.ImageCache.ParseImageSize(filename)
		if parseErr != nil {
			return nil, ErrNotFound
		}
		return &ImageServeResult{DefaultSVG: defaultSVG(imageSize)}, nil
	}
	image, err := s.ImageCache.GetImage(imgid, filename)
	if err != nil {
		return nil, err
	}
	return &ImageServeResult{Image: image}, nil
}

func defaultSVG(size ports.ImageSize) []byte {
	px := size.Width()

	icon := `<path d="M263.999786,3641.05125 L263.999786,3650.60392 C263.999786,3652.8603 262.302786,3654.83873 260.103786,3654.89616 C257.683786,3654.95873 255.733786,3652.8162 256.029786,3650.287 C256.233786,3648.54036 257.568786,3647.07167 259.257786,3646.7609 C260.262786,3646.57527 261.215786,3646.77629 261.999786,3647.2409 L261.999786,3642.07688 C261.999786,3641.51073 261.551786,3641.05125 260.999786,3641.05125 L252.999786,3641.05125 C252.447786,3641.05125 251.999786,3641.51073 251.999786,3642.07688 L251.999786,3654.70642 C251.999786,3656.9628 250.302786,3658.94123 248.103786,3658.99866 C245.683786,3659.06123 243.733786,3656.9187 244.029786,3654.3895 C244.233786,3652.64286 245.568786,3651.17417 247.257786,3650.86341 C248.262786,3650.67777 249.215786,3650.87879 249.999786,3651.3434 L249.999786,3641.05125 C249.999786,3639.91793 250.895786,3639 251.999786,3639 L261.999786,3639 C263.104786,3639 263.999786,3639.91793 263.999786,3641.05125" transform="scale(0.5) translate(-244, -3639) translate(9, 12)" fill="%s"/>`

	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg"
        width="%d"
        height="%d"
        viewBox="0 0 20 20"
        style="background:#eeeeee">
        %s
    </svg>`, px, px, fmt.Sprintf(icon, "#aaaaaa"))

	return []byte(svg)
}

// PruneOrphanedImages finds cached images not associated with any album or artist and deletes them.
func (s *ImageService) PruneOrphanedImages(ctx context.Context) error {
	var cachedIDs []uuid.UUID
	seen := make(map[uuid.UUID]struct{})
	var uniqueIDs []uuid.UUID
	err := s.ImageCache.ForEachCachedImageID(func(imageID uuid.UUID) {
		cachedIDs = append(cachedIDs, imageID)
		if _, ok := seen[imageID]; !ok {
			seen[imageID] = struct{}{}
			uniqueIDs = append(uniqueIDs, imageID)
		}
	})
	if err != nil {
		return fmt.Errorf("PruneOrphanedImages: %w", err)
	}
	if len(uniqueIDs) == 0 {
		return nil
	}
	associated, err := s.Repository.ImagesWithAssociations(ctx, uniqueIDs)
	if err != nil {
		// Preserve previous behavior: an association lookup failure treated every
		// image as orphaned instead of failing the prune.
		associated = nil
	}
	for _, imageID := range cachedIDs {
		if !associated[imageID] {
			_ = s.ImageCache.DeleteImage(imageID)
		}
	}
	return nil
}

func (s *ImageService) FetchMissingArtistImages(ctx context.Context) error {
	if s.ImageProvider == nil {
		return nil
	}

	var from int32 = 0
	for {
		artists, err := s.Repository.ArtistsWithoutImages(ctx, from)
		if err != nil {
			return fmt.Errorf("FetchMissingArtistImages: failed to fetch artists for image backfill: %w", err)
		}
		if len(artists) == 0 {
			return nil
		}
		for _, artist := range artists {
			from = artist.ID
			aliases := artist.Aliases
			if len(aliases) == 0 {
				aliases = []string{artist.Name}
			}
			imgUrl, imgErr := s.ImageProvider.GetArtistImage(ctx, ports.ArtistImageOpts{Aliases: aliases})
			if imgErr == nil && imgUrl != "" {
				imgid := uuid.New()
				if err := s.Repository.UpdateArtist(ctx, db.UpdateArtistOpts{
					ID:       artist.ID,
					Image:    imgid,
					ImageSrc: imgUrl,
				}); err != nil {
					continue
				}
			}
		}
	}
}

func (s *ImageService) FetchMissingAlbumImages(ctx context.Context) error {
	if s.ImageProvider == nil {
		return nil
	}

	var from int32 = 0
	for {
		albums, err := s.Repository.AlbumsWithoutImages(ctx, from)
		if err != nil {
			return fmt.Errorf("FetchMissingAlbumImages: failed to fetch albums for image backfill: %w", err)
		}
		if len(albums) == 0 {
			return nil
		}
		for _, album := range albums {
			from = album.ID
			imgUrl, imgErr := s.ImageProvider.GetAlbumImage(ctx, ports.AlbumImageOpts{
				Artists:      utils.FlattenSimpleArtistNames(album.Artists),
				Album:        album.Title,
				ReleaseMbzID: album.MbzID,
			})
			if imgErr == nil && imgUrl != "" {
				imgid := uuid.New()
				if err := s.Repository.UpdateAlbum(ctx, db.UpdateAlbumOpts{
					ID:       album.ID,
					Image:    imgid,
					ImageSrc: imgUrl,
				}); err != nil {
					continue
				}
			}
		}
	}
}

// MigrateImageCache moves legacy user-uploaded images into the current cache layout.
func (s *ImageService) MigrateImageCache(ctx context.Context) error {
	cacheDir := s.ImageCache.Dir()

	legacyLargeDir := path.Join(cacheDir, "large")
	if _, err := os.Stat(legacyLargeDir); os.IsNotExist(err) {
		return nil
	}

	uploadedImages, err := s.Repository.GetUserUploadedImageIDs(ctx)
	if err != nil {
		return fmt.Errorf("MigrateImageCache: failed to fetch uploaded image IDs: %w", err)
	}

	migrated := make(map[uuid.UUID]bool, len(uploadedImages))
	for _, id := range uploadedImages {
		migrated[id] = false
	}

	dirs := []string{"full", "large", "medium", "small"}
	for _, dir := range dirs {
		dirPath := path.Join(cacheDir, dir)
		entries, err := os.ReadDir(dirPath)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("MigrateImageCache: failed to read directory %s: %w", dirPath, err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			filename := entry.Name()
			filePath := path.Join(dirPath, entry.Name())

			if filename == "default_img" {
				_ = os.Remove(filePath)
				continue
			}

			imageid, _ := uuid.Parse(filename)
			alreadyMigrated, isUploaded := migrated[imageid]
			if isUploaded && !alreadyMigrated {
				destPath := s.ImageCache.BuildImagePath(imageid, ports.ImageSizeSource)
				if err := os.MkdirAll(filepath.Dir(destPath), 0755); err == nil {
					if err := os.Rename(filePath, destPath); err == nil {
						migrated[imageid] = true
					}
				}
			} else {
				_ = os.Remove(filePath)
			}
		}
	}

	for _, dir := range dirs {
		dirPath := path.Join(cacheDir, dir)
		_ = os.Remove(dirPath)
	}

	return nil
}
