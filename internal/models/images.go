package models

import (
	"fmt"

	"github.com/google/uuid"
)

const (
	ImageSizeXS     = "64x64"
	ImageSizeSmall  = "128x128"
	ImageSizeMedium = "300x300"
	ImageSizeLarge  = "640x640"
	ImageSizeXL     = "1000x1000"
)

// BuildImageList returns the public URL of each cached size of an image.
// A nil id or uuid.Nil maps to the zero UUID.
func BuildImageList(imageid *uuid.UUID) ImageList {
	if imageid == nil || *imageid == uuid.Nil {
		imageid = &uuid.Nil
	}
	id := imageid.String()
	return ImageList{
		XS:     fmt.Sprintf("/image/%s/%s.webp", id, ImageSizeXS),
		Small:  fmt.Sprintf("/image/%s/%s.webp", id, ImageSizeSmall),
		Medium: fmt.Sprintf("/image/%s/%s.webp", id, ImageSizeMedium),
		Large:  fmt.Sprintf("/image/%s/%s.webp", id, ImageSizeLarge),
		XL:     fmt.Sprintf("/image/%s/%s.webp", id, ImageSizeXL),
	}
}
