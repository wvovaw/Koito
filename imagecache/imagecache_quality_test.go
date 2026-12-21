package imagecache

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func compareRGB(t *testing.T, a, b image.Image) (psnr, mae float64) {
	t.Helper()
	ab, bb := a.Bounds(), b.Bounds()
	require.Equal(t, ab.Dx(), bb.Dx())
	require.Equal(t, ab.Dy(), bb.Dy())

	var sumAbs, sumSq, count float64
	for y := range ab.Dy() {
		for x := range ab.Dx() {
			ar, ag, abl, _ := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
			br, bg, bbl, _ := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			for _, diff := range []int{
				int(ar>>8) - int(br>>8),
				int(ag>>8) - int(bg>>8),
				int(abl>>8) - int(bbl>>8),
			} {
				f := float64(diff)
				sumAbs += math.Abs(f)
				sumSq += f * f
				count++
			}
		}
	}
	mse := sumSq / count
	mae = sumAbs / count
	if mse == 0 {
		return math.Inf(1), mae
	}
	return 10 * math.Log10(255*255/mse), mae
}

// TestPureGoMatchesLibvipsReferenceYuu checks that pure-Go output stays close
// to the legacy libvips/bimg WebP output recorded in testdata (T122 options:
// center crop, q85/q100, stripped metadata). The reference files were encoded
// once with libvips 8.19.0 / bimg v1.1.9 so the test stays CGO-free.
func TestPureGoMatchesLibvipsReferenceYuu(t *testing.T) {
	input, err := os.ReadFile(filepath.Join("testdata", "yuu.jpg"))
	require.NoError(t, err)

	tests := []struct {
		name    string
		size    ImageSize
		refFile string
		wantDim [2]int
		minPSNR float64
		maxMAE  float64
		minSize float64
		maxSize float64
	}{
		{name: "64x64", size: ImageSizeXS, refFile: "yuu-vips-64.webp", wantDim: [2]int{64, 64}, minPSNR: 27, maxMAE: 8, minSize: 1.0, maxSize: 1.6},
		{name: "128x128", size: ImageSizeSmall, refFile: "yuu-vips-128.webp", wantDim: [2]int{128, 128}, minPSNR: 33, maxMAE: 5, minSize: 0.85, maxSize: 1.35},
		{name: "300x300", size: ImageSizeMedium, refFile: "yuu-vips-300.webp", wantDim: [2]int{280, 280}, minPSNR: 36, maxMAE: 3.5, minSize: 0.85, maxSize: 1.15},
		{name: "source", size: ImageSizeSource, refFile: "yuu-vips-source.webp", wantDim: [2]int{280, 280}, minPSNR: 40, maxMAE: 2, minSize: 0.85, maxSize: 1.2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := compressImage(tt.size, bytes.NewReader(input))
			require.NoError(t, err)
			pureData, err := readAllLimited(out, maxImageBytes)
			require.NoError(t, err)
			refData, err := os.ReadFile(filepath.Join("testdata", tt.refFile))
			require.NoError(t, err)

			assert.Contains(t, webpChunkTypes(t, pureData), "VP8 ")
			pureW, pureH := webpDimensions(t, pureData)
			refW, refH := webpDimensions(t, refData)
			assert.Equal(t, tt.wantDim, [2]int{pureW, pureH})
			assert.Equal(t, tt.wantDim, [2]int{refW, refH})

			psnr, mae := compareRGB(t, decodeWebP(t, pureData), decodeWebP(t, refData))
			ratio := float64(len(pureData)) / float64(len(refData))
			t.Logf("pure=%dB vips=%dB ratio=%.2f PSNR=%.2f dB MAE=%.2f", len(pureData), len(refData), ratio, psnr, mae)

			assert.GreaterOrEqual(t, psnr, tt.minPSNR)
			assert.LessOrEqual(t, mae, tt.maxMAE)
			assert.GreaterOrEqual(t, ratio, tt.minSize)
			assert.LessOrEqual(t, ratio, tt.maxSize)
		})
	}
}
