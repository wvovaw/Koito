package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsValidArtistResolutionReason(t *testing.T) {
	for _, reason := range []ArtistResolutionReason{
		ArtistResolutionReasonNotFound,
		ArtistResolutionReasonAmbiguous,
		ArtistResolutionReasonNoCountry,
	} {
		assert.True(t, IsValidArtistResolutionReason(reason), reason)
	}
	assert.False(t, IsValidArtistResolutionReason(""))
	assert.False(t, IsValidArtistResolutionReason("unknown"))
}
