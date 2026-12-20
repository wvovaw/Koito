package models

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestBuildImageList(t *testing.T) {
	const zero = "00000000-0000-0000-0000-000000000000"
	valid := uuid.MustParse("12345678-1234-1234-1234-123456789abc")

	expected := func(id string) ImageList {
		return ImageList{
			XS:     "/image/" + id + "/64x64.webp",
			Small:  "/image/" + id + "/128x128.webp",
			Medium: "/image/" + id + "/300x300.webp",
			Large:  "/image/" + id + "/640x640.webp",
			XL:     "/image/" + id + "/1000x1000.webp",
		}
	}

	t.Run("nil", func(t *testing.T) {
		assert.Equal(t, expected(zero), BuildImageList(nil))
	})

	t.Run("zero uuid", func(t *testing.T) {
		id := uuid.Nil
		assert.Equal(t, expected(zero), BuildImageList(&id))
	})

	t.Run("valid uuid", func(t *testing.T) {
		id := valid
		assert.Equal(t, expected(valid.String()), BuildImageList(&id))
	})
}
