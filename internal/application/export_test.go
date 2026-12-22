package application

import "time"

func SetArtistResolutionRetryForTest(initial, maximum time.Duration) func() {
	oldInitial, oldMaximum := artistResolutionRetryInitial, artistResolutionRetryMax
	artistResolutionRetryInitial = initial
	artistResolutionRetryMax = maximum
	return func() {
		artistResolutionRetryInitial = oldInitial
		artistResolutionRetryMax = oldMaximum
	}
}
