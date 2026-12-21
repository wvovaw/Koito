package imagecache

import (
	"bytes"
	"image/color"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

var benchmarkSink io.Reader

func BenchmarkCompressImage(b *testing.B) {
	const inputWidth, inputHeight = 1600, 1600
	input := encodeTestJPEG(b, inputWidth, inputHeight, func(x, y int) color.RGBA {
		return color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255}
	})

	sizes := []ImageSize{
		ImageSizeXS, ImageSizeSmall, ImageSizeMedium, ImageSizeLarge, ImageSizeXL, ImageSizeSource,
	}
	for _, size := range sizes {
		b.Run(string(size), func(b *testing.B) {
			out, err := compressImage(size, bytes.NewReader(input))
			require.NoError(b, err)
			data, err := readAllLimited(out, maxImageBytes)
			require.NoError(b, err)

			b.SetBytes(int64(len(input)))

			for b.Loop() {
				out, err := compressImage(size, bytes.NewReader(input))
				if err != nil {
					b.Fatal(err)
				}
				benchmarkSink = out
			}
			b.ReportMetric(float64(len(data)), "webp-bytes/op")
		})
	}
}
