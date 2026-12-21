// Package imageproc is a pure-Go proof of concept for image resizing and
// encoding behind the ImageProcessor interface. It is not wired into
// production yet (see docs/refactor/T123-image-processor-poc.md); D07 keeps
// WebP via github.com/deepteams/webp (docs/refactor/D07-image-format-decision.md).
package imageproc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	stddraw "image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"github.com/deepteams/webp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxImageBytes     int64 = 20 << 20
	maxImageDimension       = 8192
	maxImagePixels    int64 = 25_000_000
)

// Size is a cached image variant name, matching imagecache.ImageSize.
type Size string

const (
	SizeXS     Size = "64x64"
	SizeSmall  Size = "128x128"
	SizeMedium Size = "300x300"
	SizeLarge  Size = "640x640"
	SizeXL     Size = "1000x1000"
	SizeSource Size = "source"
)

// Width returns the target square side for named sizes and 1200 for source.
func (s Size) Width() int {
	switch s {
	case SizeXS:
		return 64
	case SizeSmall:
		return 128
	case SizeMedium:
		return 300
	case SizeLarge:
		return 640
	case SizeXL:
		return 1000
	case SizeSource:
		return 1200
	default:
		return 0
	}
}

// ImageProcessor produces an encoded image variant from an input stream.
type ImageProcessor interface {
	Process(ctx context.Context, input io.Reader, size Size) ([]byte, error)
}

var _ ImageProcessor = PureGo{}

// PureGo processes JPEG, PNG, GIF and WebP input with the standard library,
// x/image/webp and a pure-Go WebP encoder.
type PureGo struct{}

// Process mirrors compressImage behavior: center-crop the largest square when
// px <= max(width, height), upscale it to px x px, otherwise keep the original
// dimensions; re-encode as WebP at quality 85 (100 for source) without metadata.
func (PureGo) Process(ctx context.Context, input io.Reader, size Size) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}
	px := size.Width()
	if px == 0 {
		return nil, fmt.Errorf("imageproc: invalid image size %q", size)
	}
	data, err := readAllLimited(input, maxImageBytes)
	if err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("imageproc: decode config: %w", err)
	}
	if err := checkDimensions(cfg.Width, cfg.Height); err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}
	if size == SizeSource {
		px = min(cfg.Width, cfg.Height, SizeSource.Width())
	}
	quality := 85
	if size == SizeSource {
		quality = 100
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("imageproc: decode: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}
	if orientation := exifOrientation(data); orientation != 1 {
		img = applyOrientation(img, orientation)
	}
	b := img.Bounds()
	if px <= max(b.Dx(), b.Dy()) {
		side := min(b.Dx(), b.Dy())
		x0 := b.Min.X + (b.Dx()-side)/2
		y0 := b.Min.Y + (b.Dy()-side)/2
		crop := image.Rect(x0, y0, x0+side, y0+side)
		dst := image.NewRGBA(image.Rect(0, 0, px, px))
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, crop, xdraw.Src, nil)
		img = dst
	}
	if !isOpaque(img) {
		nrgba := image.NewNRGBA(img.Bounds())
		stddraw.Draw(nrgba, nrgba.Bounds(), img, img.Bounds().Min, stddraw.Src)
		img = nrgba
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("imageproc: %w", err)
	}

	var out bytes.Buffer
	if err := webp.Encode(&out, img, &webp.EncoderOptions{Quality: float32(quality), Method: 4}); err != nil {
		return nil, fmt.Errorf("imageproc: encode webp: %w", err)
	}
	if out.Len() == 0 {
		return nil, errors.New("imageproc: empty output")
	}
	return out.Bytes(), nil
}

func isOpaque(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

func readAllLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return data, nil
}

func checkDimensions(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", width, height)
	}
	if width > maxImageDimension || height > maxImageDimension {
		return fmt.Errorf("image dimensions %dx%d exceed limit %d", width, height, maxImageDimension)
	}
	if pixels := int64(width) * int64(height); pixels > maxImagePixels {
		return fmt.Errorf("image pixels %d exceed limit %d", pixels, maxImagePixels)
	}
	return nil
}
