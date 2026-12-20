package application

import "time"

// SetArtistCountryRetryPauseForTest overrides artistCountryRetryPause for tests
// and returns a function that restores the previous value.
func SetArtistCountryRetryPauseForTest(pause time.Duration) func() {
	old := artistCountryRetryPause
	artistCountryRetryPause = pause
	return func() { artistCountryRetryPause = old }
}
