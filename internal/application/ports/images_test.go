package ports_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/gabehf/koito/internal/application/ports"
)

func TestImageSizeWidth(t *testing.T) {
	tests := []struct {
		size ports.ImageSize
		want int
	}{
		{ports.ImageSizeXS, 64},
		{ports.ImageSizeSmall, 128},
		{ports.ImageSizeMedium, 300},
		{ports.ImageSizeLarge, 640},
		{ports.ImageSizeXL, 1000},
		{ports.ImageSizeSource, 1200},
		{ports.ImageSize("unknown"), 0},
	}
	for _, tt := range tests {
		t.Run(string(tt.size), func(t *testing.T) {
			assert.Equal(t, tt.want, tt.size.Width())
		})
	}
}
