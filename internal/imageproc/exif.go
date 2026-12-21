package imageproc

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
)

// exifOrientation extracts the EXIF orientation tag from JPEG, PNG or WebP
// input, returning 1 when no valid orientation is present.
func exifOrientation(data []byte) int {
	tiff := findExifTIFF(data)
	if tiff == nil {
		return 1
	}
	orientation, ok := parseTIFFOrientation(tiff)
	if !ok || orientation < 1 || orientation > 8 {
		return 1
	}
	return orientation
}

func findExifTIFF(data []byte) []byte {
	switch {
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xD8:
		return jpegExif(data)
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return webpExif(data)
	case len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return pngExif(data)
	default:
		return nil
	}
}

func jpegExif(data []byte) []byte {
	for i := 2; i+1 < len(data); {
		if data[i] != 0xFF {
			return nil
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			return nil
		}
		marker := data[i]
		i++
		if marker == 0xD9 || marker == 0xDA {
			return nil
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if i+2 > len(data) {
			return nil
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return nil
		}
		payload := data[i+2 : i+segLen]
		if marker == 0xE1 {
			if tiff, ok := trimExifPrefix(payload); ok {
				return tiff
			}
		}
		i += segLen
	}
	return nil
}

func webpExif(data []byte) []byte {
	for off := 12; off+8 <= len(data); {
		chunkType := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		if size < 0 || off+8+size > len(data) {
			return nil
		}
		payload := data[off+8 : off+8+size]
		if chunkType == "EXIF" {
			if tiff, ok := trimExifPrefix(payload); ok {
				return tiff
			}
			return nil
		}
		off += 8 + size + size%2
	}
	return nil
}

func pngExif(data []byte) []byte {
	for off := 8; off+12 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[off : off+4]))
		if size < 0 || off+12+size > len(data) {
			return nil
		}
		chunkType := string(data[off+4 : off+8])
		payload := data[off+8 : off+8+size]
		if chunkType == "eXIf" {
			if tiff, ok := trimExifPrefix(payload); ok {
				return tiff
			}
			return nil
		}
		if chunkType == "IEND" {
			return nil
		}
		off += 12 + size
	}
	return nil
}

func trimExifPrefix(payload []byte) ([]byte, bool) {
	payload = bytes.TrimPrefix(payload, []byte("Exif\x00\x00"))
	if len(payload) >= 4 && ((string(payload[:4]) == "II*\x00") || (string(payload[:4]) == "MM\x00*")) {
		return payload, true
	}
	return nil, false
}

func parseTIFFOrientation(tiff []byte) (int, bool) {
	if len(tiff) < 8 {
		return 0, false
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0, false
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 0, false
	}
	off := int(order.Uint32(tiff[4:8]))
	if off < 0 || off+2 > len(tiff) {
		return 0, false
	}
	count := int(order.Uint16(tiff[off : off+2]))
	for i := range count {
		entry := off + 2 + i*12
		if entry+12 > len(tiff) {
			return 0, false
		}
		if order.Uint16(tiff[entry:entry+2]) != 0x0112 {
			continue
		}
		if order.Uint16(tiff[entry+2:entry+4]) != 3 {
			return 0, false
		}
		return int(order.Uint16(tiff[entry+8 : entry+10])), true
	}
	return 0, false
}

func applyOrientation(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			c := color.NRGBAModel.Convert(src.At(b.Min.X+sx, b.Min.Y+sy)).(color.NRGBA)
			dst.SetNRGBA(x, y, c)
		}
	}
	return dst
}
