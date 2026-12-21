package imageproc

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

var benchmarkSink []byte

func BenchmarkProcess(b *testing.B) {
	const inputWidth, inputHeight = 1600, 1600
	img := image.NewRGBA(image.Rect(0, 0, inputWidth, inputHeight))
	for y := range inputHeight {
		for x := range inputWidth {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: uint8(x + y), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	input := encoded.Bytes()

	sizes := []Size{SizeXS, SizeSmall, SizeMedium, SizeLarge, SizeXL, SizeSource}
	for _, size := range sizes {
		b.Run(string(size), func(b *testing.B) {
			data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(input)))
			b.ReportMetric(float64(len(data)), "webp-bytes/op")
			b.ResetTimer()
			for b.Loop() {
				out, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
				if err != nil {
					b.Fatal(err)
				}
				benchmarkSink = out
			}
			b.ReportMetric(float64(len(data)), "webp-bytes/op")
		})
	}
}
