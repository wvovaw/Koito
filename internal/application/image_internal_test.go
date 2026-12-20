package application

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOldImage(t *testing.T) {
	id := uuid.New()

	t.Run("valid image link", func(t *testing.T) {
		got := parseOldImage("/image/" + id.String() + "/128x128.webp")
		require.NotNil(t, got)
		assert.Equal(t, id, *got)
	})

	t.Run("short link", func(t *testing.T) {
		assert.Nil(t, parseOldImage("/image/"+id.String()))
	})

	t.Run("invalid uuid", func(t *testing.T) {
		assert.Nil(t, parseOldImage("/image/not-a-uuid/128x128.webp"))
	})
}

func TestImageError(t *testing.T) {
	inputErr := imageInputError("bad input")
	internalErr := imageInternalError("backend failed")
	assert.Equal(t, "bad input", inputErr.Error())
	var ie *ImageError
	require.ErrorAs(t, inputErr, &ie)
	assert.False(t, ie.Internal)
	assert.Equal(t, "backend failed", internalErr.Error())
	require.ErrorAs(t, internalErr, &ie)
	assert.True(t, ie.Internal)
}
