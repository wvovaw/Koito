package imageproc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/deepteams/webp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	xwebp "golang.org/x/image/webp"
)

func encodeTestJPEG(t testing.TB, width, height int, pixel func(x, y int) color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, pixel(x, y))
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}))
	return buf.Bytes()
}

func detailedPixel(x, y int) color.RGBA {
	return color.RGBA{R: uint8(x*7 + y*3), G: uint8(y*5 + x*2), B: uint8(x*x + y*y), A: 255}
}

func horizontalBandsPixel(width int) func(int, int) color.RGBA {
	return func(x, _ int) color.RGBA {
		switch {
		case x < width/3:
			return color.RGBA{R: 255, A: 255}
		case x >= 2*width/3:
			return color.RGBA{B: 255, A: 255}
		default:
			return color.RGBA{G: 255, A: 255}
		}
	}
}

func verticalBandsPixel(height int) func(int, int) color.RGBA {
	return func(_, y int) color.RGBA {
		switch {
		case y < height/3:
			return color.RGBA{R: 255, A: 255}
		case y >= 2*height/3:
			return color.RGBA{B: 255, A: 255}
		default:
			return color.RGBA{G: 255, A: 255}
		}
	}
}

func leftRightPixel(width int) func(int, int) color.RGBA {
	return func(x, _ int) color.RGBA {
		if x < width/2 {
			return color.RGBA{G: 255, A: 255}
		}
		return color.RGBA{R: 255, A: 255}
	}
}

func jpegWithExifOrientation(t testing.TB, jpg []byte, orientation uint16) []byte {
	t.Helper()
	tiff := new(bytes.Buffer)
	tiff.WriteString("II")
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint16(42)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint32(8)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint16(1)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint16(0x0112)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint16(3)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint32(1)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, orientation))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint16(0)))
	require.NoError(t, binary.Write(tiff, binary.LittleEndian, uint32(0)))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	segment := new(bytes.Buffer)
	segment.Write([]byte{0xFF, 0xE1})
	require.NoError(t, binary.Write(segment, binary.BigEndian, uint16(len(payload)+2)))
	segment.Write(payload)

	out := append([]byte{}, jpg[:2]...)
	out = append(out, segment.Bytes()...)
	out = append(out, jpg[2:]...)
	return out
}

func webpChunkTypes(t *testing.T, data []byte) []string {
	t.Helper()
	require.GreaterOrEqual(t, len(data), 12)
	require.Equal(t, "RIFF", string(data[:4]))
	require.Equal(t, "WEBP", string(data[8:12]))

	var chunks []string
	for offset := 12; offset < len(data); {
		require.GreaterOrEqual(t, len(data)-offset, 8, "truncated WebP chunk header at %d", offset)
		chunkType := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		require.GreaterOrEqual(t, len(data)-offset-8, size, "truncated WebP chunk %q", chunkType)
		chunks = append(chunks, chunkType)
		offset += 8 + size + size%2
	}
	return chunks
}

func webpDimensions(t *testing.T, data []byte) (int, int) {
	t.Helper()
	webpChunkTypes(t, data)

	var width, height int
	found := false
	for offset := 12; offset < len(data); {
		chunkType := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		payload := data[offset+8 : offset+8+size]
		switch chunkType {
		case "VP8X":
			require.GreaterOrEqual(t, len(payload), 10)
			width = 1 + int(payload[4]) + int(payload[5])<<8 + int(payload[6])<<16
			height = 1 + int(payload[7]) + int(payload[8])<<8 + int(payload[9])<<16
			found = true
		case "VP8 ":
			if found {
				break
			}
			require.GreaterOrEqual(t, len(payload), 10)
			require.Equal(t, []byte{0x9d, 0x01, 0x2a}, payload[3:6])
			width = int(binary.LittleEndian.Uint16(payload[6:8]) & 0x3FFF)
			height = int(binary.LittleEndian.Uint16(payload[8:10]) & 0x3FFF)
			found = true
		case "VP8L":
			if found {
				break
			}
			require.GreaterOrEqual(t, len(payload), 5)
			require.Equal(t, byte(0x2f), payload[0])
			bits := binary.LittleEndian.Uint32(payload[1:5])
			width = 1 + int(bits&0x3FFF)
			height = 1 + int((bits>>14)&0x3FFF)
			found = true
		}
		offset += 8 + size + size%2
	}
	require.True(t, found, "no WebP dimension chunk found")
	return width, height
}

func decodeWebP(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := xwebp.Decode(bytes.NewReader(data))
	require.NoError(t, err)
	return img
}

func requireGreen(t *testing.T, c color.Color) {
	t.Helper()
	r, g, b, _ := c.RGBA()
	assert.Greater(t, g>>8, uint32(180), "expected green-dominant pixel, got r=%d g=%d b=%d", r>>8, g>>8, b>>8)
	assert.Less(t, r>>8, uint32(80))
	assert.Less(t, b>>8, uint32(80))
}

func requireRed(t *testing.T, c color.Color) {
	t.Helper()
	r, g, b, _ := c.RGBA()
	assert.Greater(t, r>>8, uint32(180), "expected red-dominant pixel, got r=%d g=%d b=%d", r>>8, g>>8, b>>8)
	assert.Less(t, g>>8, uint32(80))
	assert.Less(t, b>>8, uint32(80))
}

func TestProcessSizes(t *testing.T) {
	type inputCase struct {
		name      string
		width     int
		height    int
		dimension map[Size][2]int
	}
	sizes := []Size{SizeXS, SizeSmall, SizeMedium, SizeLarge, SizeXL, SizeSource}
	cases := []inputCase{
		{
			name: "large square", width: 1300, height: 1300,
			dimension: map[Size][2]int{
				SizeXS: {64, 64}, SizeSmall: {128, 128}, SizeMedium: {300, 300},
				SizeLarge: {640, 640}, SizeXL: {1000, 1000}, SizeSource: {1200, 1200},
			},
		},
		{
			name: "wide", width: 1200, height: 600,
			dimension: map[Size][2]int{
				SizeXS: {64, 64}, SizeSmall: {128, 128}, SizeMedium: {300, 300},
				SizeLarge: {640, 640}, SizeXL: {1000, 1000}, SizeSource: {600, 600},
			},
		},
		{
			name: "ultra wide", width: 2500, height: 800,
			dimension: map[Size][2]int{
				SizeXS: {64, 64}, SizeSmall: {128, 128}, SizeMedium: {300, 300},
				SizeLarge: {640, 640}, SizeXL: {1000, 1000}, SizeSource: {800, 800},
			},
		},
		{
			name: "below all targets", width: 300, height: 100,
			dimension: map[Size][2]int{
				SizeXS: {64, 64}, SizeSmall: {128, 128}, SizeMedium: {300, 300},
				SizeLarge: {300, 100}, SizeXL: {300, 100}, SizeSource: {100, 100},
			},
		},
		{
			name: "small 100", width: 100, height: 100,
			dimension: map[Size][2]int{
				SizeXS: {64, 64}, SizeSmall: {100, 100}, SizeMedium: {100, 100},
				SizeLarge: {100, 100}, SizeXL: {100, 100}, SizeSource: {100, 100},
			},
		},
		{
			name: "tiny", width: 50, height: 50,
			dimension: map[Size][2]int{
				SizeXS: {50, 50}, SizeSmall: {50, 50}, SizeMedium: {50, 50},
				SizeLarge: {50, 50}, SizeXL: {50, 50}, SizeSource: {50, 50},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := encodeTestJPEG(t, tc.width, tc.height, detailedPixel)
			for _, size := range sizes {
				t.Run(string(size), func(t *testing.T) {
					data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
					require.NoError(t, err)
					require.NotEmpty(t, data)
					chunks := webpChunkTypes(t, data)
					assert.Contains(t, chunks, "VP8 ", "expected lossy WebP output")
					width, height := webpDimensions(t, data)
					assert.Equal(t, tc.dimension[size][0], width)
					assert.Equal(t, tc.dimension[size][1], height)
				})
			}
		})
	}
}

func TestProcessCenterCrop(t *testing.T) {
	sizes := []Size{SizeSmall, SizeSource}

	t.Run("horizontal bands", func(t *testing.T) {
		input := encodeTestJPEG(t, 300, 100, horizontalBandsPixel(300))
		for _, size := range sizes {
			t.Run(string(size), func(t *testing.T) {
				data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
				require.NoError(t, err)
				img := decodeWebP(t, data)
				b := img.Bounds()
				requireGreen(t, img.At(b.Dx()/2, b.Dy()/2))
				requireGreen(t, img.At(2, 2))
				requireGreen(t, img.At(b.Dx()-3, b.Dy()-3))
			})
		}
	})

	t.Run("vertical bands", func(t *testing.T) {
		input := encodeTestJPEG(t, 100, 300, verticalBandsPixel(300))
		for _, size := range sizes {
			t.Run(string(size), func(t *testing.T) {
				data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
				require.NoError(t, err)
				img := decodeWebP(t, data)
				b := img.Bounds()
				requireGreen(t, img.At(b.Dx()/2, b.Dy()/2))
				requireGreen(t, img.At(2, 2))
				requireGreen(t, img.At(b.Dx()-3, b.Dy()-3))
			})
		}
	})
}

func TestProcessQuality(t *testing.T) {
	input := encodeTestJPEG(t, 128, 128, detailedPixel)
	small, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), SizeSmall)
	require.NoError(t, err)
	source, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), SizeSource)
	require.NoError(t, err)

	smallW, smallH := webpDimensions(t, small)
	sourceW, sourceH := webpDimensions(t, source)
	require.Equal(t, [2]int{128, 128}, [2]int{smallW, smallH})
	require.Equal(t, [2]int{128, 128}, [2]int{sourceW, sourceH})
	assert.Greater(t, len(source), len(small), "source quality 100 should encode larger than quality 85")
}

func TestProcessSizeOrdering(t *testing.T) {
	input := encodeTestJPEG(t, 1300, 1300, detailedPixel)
	sizes := []Size{SizeXS, SizeSmall, SizeMedium, SizeLarge, SizeXL, SizeSource}
	outputSizes := make(map[Size]int, len(sizes))
	for _, size := range sizes {
		data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
		require.NoError(t, err)
		outputSizes[size] = len(data)
	}
	for i := 1; i < len(sizes); i++ {
		assert.Less(t, outputSizes[sizes[i-1]], outputSizes[sizes[i]], "%s should be smaller than %s", sizes[i-1], sizes[i])
	}
}

func TestProcessStripsMetadataAndAppliesOrientation(t *testing.T) {
	sizes := []Size{SizeSmall, SizeSource}
	base := encodeTestJPEG(t, 400, 200, leftRightPixel(400))

	t.Run("orientation 1", func(t *testing.T) {
		input := jpegWithExifOrientation(t, base, 1)
		require.Contains(t, string(input), "Exif")
		for _, size := range sizes {
			t.Run(string(size), func(t *testing.T) {
				data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
				require.NoError(t, err)
				chunks := webpChunkTypes(t, data)
				assert.NotContains(t, chunks, "EXIF")
				assert.NotContains(t, chunks, "XMP ")
				assert.NotContains(t, chunks, "ICCP")
				assert.NotContains(t, string(data), "Exif\x00\x00")

				img := decodeWebP(t, data)
				b := img.Bounds()
				requireGreen(t, img.At(5, b.Dy()/2))
				requireRed(t, img.At(b.Dx()-6, b.Dy()/2))
			})
		}
	})

	t.Run("orientation 6 rotates and strips EXIF", func(t *testing.T) {
		input := jpegWithExifOrientation(t, base, 6)
		require.Contains(t, string(input), "Exif")
		for _, size := range sizes {
			t.Run(string(size), func(t *testing.T) {
				data, err := PureGo{}.Process(context.Background(), bytes.NewReader(input), size)
				require.NoError(t, err)
				chunks := webpChunkTypes(t, data)
				assert.NotContains(t, chunks, "EXIF")
				assert.NotContains(t, chunks, "XMP ")
				assert.NotContains(t, chunks, "ICCP")
				assert.NotContains(t, string(data), "Exif\x00\x00")

				img := decodeWebP(t, data)
				b := img.Bounds()
				requireGreen(t, img.At(b.Dx()/2, 5))
				requireRed(t, img.At(b.Dx()/2, b.Dy()-6))
			})
		}
	})
}

func TestProcessFormats(t *testing.T) {
	const width, height = 200, 100
	pixel := detailedPixel
	jpegData := encodeTestJPEG(t, width, height, pixel)

	src := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			src.SetRGBA(x, y, pixel(x, y))
		}
	}
	var pngBuf bytes.Buffer
	require.NoError(t, png.Encode(&pngBuf, src))

	palette := color.Palette{color.Black, color.White, color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}}
	paletted := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	for y := range height {
		for x := range width {
			paletted.SetColorIndex(x, y, uint8((x+y)%len(palette)))
		}
	}
	var gifBuf bytes.Buffer
	require.NoError(t, gif.Encode(&gifBuf, paletted, nil))

	var webpBuf bytes.Buffer
	require.NoError(t, webp.Encode(&webpBuf, src, &webp.EncoderOptions{Quality: 85}))
	// The fixed T122 WebP fixture is also decoded by x/image/webp.
	fixture, err := base64.StdEncoding.DecodeString(webpFixture)
	require.NoError(t, err)

	tests := []struct {
		name string
		data []byte
	}{
		{name: "jpeg", data: jpegData},
		{name: "png", data: pngBuf.Bytes()},
		{name: "gif", data: gifBuf.Bytes()},
		{name: "webp", data: webpBuf.Bytes()},
		{name: "webp fixture", data: fixture},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := PureGo{}.Process(context.Background(), bytes.NewReader(tt.data), SizeSmall)
			require.NoError(t, err)
			webpChunkTypes(t, out)
			width, height := webpDimensions(t, out)
			assert.Equal(t, [2]int{128, 128}, [2]int{width, height})
		})
	}
}

func TestProcessPreservesAlpha(t *testing.T) {
	const width, height = 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, src))

	out, err := PureGo{}.Process(context.Background(), bytes.NewReader(buf.Bytes()), SizeSmall)
	require.NoError(t, err)
	assert.Contains(t, webpChunkTypes(t, out), "ALPH")
	img := decodeWebP(t, out)
	r, g, b, a := img.At(width/2, height/2).RGBA()
	assert.InDelta(t, 128, int(a>>8), 4)
	assert.Greater(t, int(r>>8), 90)
	assert.Less(t, int(g>>8), 20)
	assert.Less(t, int(b>>8), 20)
}

func TestProcessCorruptInputs(t *testing.T) {
	valid := encodeTestJPEG(t, 200, 100, detailedPixel)
	var webpBuf bytes.Buffer
	require.NoError(t, webp.Encode(&webpBuf, image.NewRGBA(image.Rect(0, 0, 200, 100)), nil))
	webpData := webpBuf.Bytes()

	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "plain text", data: []byte("not an image")},
		{name: "truncated jpeg header", data: valid[:100]},
		{name: "truncated jpeg body", data: valid[:len(valid)/2]},
		{name: "truncated webp", data: webpData[:len(webpData)/2]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := PureGo{}.Process(context.Background(), bytes.NewReader(tt.data), SizeSmall)
			require.ErrorContains(t, err, "imageproc")
			assert.Nil(t, out)
		})
	}
}

func pngHeaderWithDimensions(width, height uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], 13)
	buf.Write(b[:])
	buf.WriteString("IHDR")
	binary.BigEndian.PutUint32(b[:], width)
	buf.Write(b[:])
	binary.BigEndian.PutUint32(b[:], height)
	buf.Write(b[:])
	buf.Write([]byte{8, 2, 0, 0, 0})
	crc := crc32.ChecksumIEEE(buf.Bytes()[8+4:])
	binary.BigEndian.PutUint32(b[:], crc)
	buf.Write(b[:])
	return buf.Bytes()
}

func TestCheckDimensions(t *testing.T) {
	tests := []struct {
		name    string
		width   int
		height  int
		wantErr string
	}{
		{name: "small", width: 1, height: 1},
		{name: "max dimension", width: maxImageDimension, height: 1},
		{name: "square at pixel limit", width: 5000, height: 5000},
		{name: "width over dimension", width: maxImageDimension + 1, height: 1, wantErr: "dimensions"},
		{name: "height over dimension", width: 1, height: maxImageDimension + 1, wantErr: "dimensions"},
		{name: "pixels over limit", width: 5001, height: 5001, wantErr: "pixels"},
		{name: "zero width", width: 0, height: 10, wantErr: "invalid image dimensions"},
		{name: "negative height", width: 10, height: -1, wantErr: "invalid image dimensions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkDimensions(tt.width, tt.height)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}

	for _, tt := range []struct {
		name    string
		width   uint32
		height  uint32
		wantErr string
	}{
		{name: "dimension", width: maxImageDimension + 1, height: 1, wantErr: "exceed limit"},
		{name: "pixels", width: 5001, height: 5001, wantErr: "exceed limit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PureGo{}.Process(context.Background(), bytes.NewReader(pngHeaderWithDimensions(tt.width, tt.height)), SizeSmall)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestProcessErrors(t *testing.T) {
	valid := encodeTestJPEG(t, 64, 64, detailedPixel)

	t.Run("invalid size", func(t *testing.T) {
		_, err := PureGo{}.Process(context.Background(), bytes.NewReader(valid), Size("bogus"))
		require.ErrorContains(t, err, "invalid image size")
	})

	t.Run("canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := PureGo{}.Process(ctx, bytes.NewReader(valid), SizeSmall)
		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("input exceeds limit", func(t *testing.T) {
		_, err := readAllLimited(strings.NewReader("abcde"), 4)
		require.ErrorContains(t, err, "exceeds")
	})

	t.Run("reader error", func(t *testing.T) {
		_, err := readAllLimited(errorReader{}, 4)
		require.ErrorContains(t, err, "read failed")
	})
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestApplyOrientation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	r := color.NRGBA{R: 255, A: 255}
	g := color.NRGBA{G: 255, A: 255}
	b := color.NRGBA{B: 255, A: 255}
	w := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	// row 0: R G B; row 1: W W W
	src.SetNRGBA(0, 0, r)
	src.SetNRGBA(1, 0, g)
	src.SetNRGBA(2, 0, b)
	for x := range 3 {
		src.SetNRGBA(x, 1, w)
	}

	tests := []struct {
		orientation int
		width       int
		height      int
		check       func(t *testing.T, img image.Image)
	}{
		{orientation: 1, width: 3, height: 2, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(2, 0)))
		}},
		{orientation: 2, width: 3, height: 2, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(2, 0)))
		}},
		{orientation: 3, width: 3, height: 2, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(2, 1)))
		}},
		{orientation: 4, width: 3, height: 2, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(0, 1)))
		}},
		{orientation: 5, width: 2, height: 3, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, g, color.NRGBAModel.Convert(img.At(0, 1)))
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(0, 2)))
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(1, 2)))
		}},
		{orientation: 6, width: 2, height: 3, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(1, 0)))
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(1, 2)))
		}},
		{orientation: 7, width: 2, height: 3, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(1, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(1, 2)))
		}},
		{orientation: 8, width: 2, height: 3, check: func(t *testing.T, img image.Image) {
			assert.Equal(t, b, color.NRGBAModel.Convert(img.At(0, 0)))
			assert.Equal(t, w, color.NRGBAModel.Convert(img.At(1, 0)))
			assert.Equal(t, r, color.NRGBAModel.Convert(img.At(0, 2)))
		}},
	}
	for _, tt := range tests {
		t.Run(string(rune('0'+tt.orientation)), func(t *testing.T) {
			got := applyOrientation(src, tt.orientation)
			assert.Equal(t, image.Pt(tt.width, tt.height), image.Pt(got.Bounds().Dx(), got.Bounds().Dy()))
			tt.check(t, got)
		})
	}
}

const webpFixture = "UklGRmADAABXRUJQVlA4IFQDAABwGgCdASrIAGQAPlEmjkYysaGmItv7QlAKCWNuLf+9+4CV+Icx8ezWTTsp/u8v/9VVz1O7QLzv1j+AFuPwD/AfYBvAH0AX2rpTP7K/Bz5EsR/821jpA6BZDdKzP4j50uVHiQn7565ckz03VhN/9xrdB//+4/90sf/Ndxn4kbr/v/jf//0mX/89jr//1lcn2xEMz2O/7LKHOz/9x////qgC2ewJEVDpLOv25X/zeO/8rhv//qlaH0tnCrZRX//9R/63QZXDQX4ORYZny50aKwN/uT/+lis5EyD4KADAAP78p8Lq0/+P49i/YjqQp10pa4yyESS7zPJZ+VIYIHU/7SLoC0H4Q9sGotOhiJyOcB8Xdh1lDEqv5ZB0fNHOU/MCqhOowplRd+aLsCanUM73p+g4wGpveuSLluVIrdahIeFuyUj0qVzz6UONMoE/U5lKXgl8gGzGuHgK4q3fazKzpeCXPHUoLdrYZYmAwaFUKQTCiUDLKRA8uajj4TccZ1PFH5Ce4nmzGWDgtnqHJ9GWit9RSqnHIhacFLY2dKlr0NZQWmtCCor7eFe6za6cnjMAJ+vqCaHRciKNx1819w8U/CUxnZoH8OiUruQjqOLEin3FF2ptoUiGzKyljw4ANBQu2EgxnxH+GHaSrfigFZGBw3a0B+wFvrKrAthKIONKFOoJMcf/1rbe1mkpaz5EnG/5nH4d/gilhPKhWPyeXvW+85y2smjYJMkupONhNZ1PQkwetYwMk2r1vPEAgkDVf4kp3i3Seaxc/dBAQFmNhyL2KgfrTSm46fs+qD3d3b8zPqVOrGO9U89S1nyJON/5rytyxOvAFcBSW0/M2A/Ffs5HZqLDL5QVF8mVZ/dJ/UCdV/Kd4uXsLrXpZEF1sDGbI5Gyn3z6/ChEmleKajgF3KvVsJmb/duJ+H1V1RX2eU/MRHUiA8KG8knuz2W7fmZ9Sp1Yx3qnnqWs+RJxv/NdxCvPpGoJPF6hrmDl/T83Hur4UptAlNlrj2rqkFFaukvFyQ4jxIAVdsmlsJyTGJhmpo1etiTWdVqjOIDULwh1fW+Mv5BusNwbUSsdCi0VxUGv99ZW/v8x52ATn4epfcFb2Ip521vCzdTA2Sc8dm6G1Iq7rhovFbEDwAA="
