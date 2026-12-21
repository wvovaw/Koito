package application

import "time"

func SetArtistCountryRetryPauseForTest(pause time.Duration) func() {
	old := artistCountryRetryPause
	artistCountryRetryPause = pause
	return func() { artistCountryRetryPause = old }
}
