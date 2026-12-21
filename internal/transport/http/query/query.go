// Package query validates and parses HTTP query parameters into application
// query options. Parsing errors are typed as HTTP 400 responses.
package query

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/gabehf/koito/internal/cfg"
	"github.com/gabehf/koito/internal/db"
	"github.com/gabehf/koito/internal/logger"
	"github.com/gabehf/koito/internal/transport/http/httperr"
)

type (
	Period             = db.Period
	Timeframe          = db.Timeframe
	GetItemsOpts       = db.GetItemsOpts
	ListenActivityOpts = db.ListenActivityOpts
	StepInterval       = db.StepInterval
)

const (
	DefaultLimitSize = 100
	MaximumLimit     = 500
)

func invalidParam(label string) error {
	return httperr.BadRequest(fmt.Sprintf("invalid %s parameter", label))
}

// parseQueryInt parses an optional integer query parameter. An empty value is
// treated as absent and returns 0. Non-empty values must be an integer in
// [min, max]; max <= 0 means no upper bound.
func parseQueryInt(r *http.Request, key, label string, min, max int) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || (max > 0 && v > max) {
		return 0, invalidParam(label)
	}
	return v, nil
}

func parseQueryInt64(r *http.Request, key, label string) (int64, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, invalidParam(label)
	}
	return v, nil
}

func parsePeriod(r *http.Request) (db.Period, error) {
	raw := r.URL.Query().Get("period")
	if raw == "" {
		return "", nil
	}
	period := db.Period(strings.ToLower(raw))
	switch period {
	case db.PeriodDay, db.PeriodWeek, db.PeriodMonth, db.PeriodYear, db.PeriodAllTime:
		return period, nil
	default:
		return "", invalidParam("period")
	}
}

func noTimeframeParams(r *http.Request) bool {
	q := r.URL.Query()
	return q.Get("period") == "" && q.Get("year") == "" && q.Get("month") == "" &&
		q.Get("week") == "" && q.Get("from") == "" && q.Get("to") == ""
}

func TimeframeDefaultAllTime(r *http.Request) (db.Timeframe, error) {
	tf, err := TimeframeFromRequest(r)
	if err != nil {
		return db.Timeframe{}, err
	}
	if noTimeframeParams(r) {
		tf.Period = db.PeriodAllTime
	}
	return tf, nil
}

func OptsDefaultAllTime(r *http.Request) (db.GetItemsOpts, error) {
	opts, err := OptsFromRequest(r)
	if err != nil {
		return db.GetItemsOpts{}, err
	}
	if noTimeframeParams(r) {
		opts.Timeframe.Period = db.PeriodAllTime
	}
	return opts, nil
}

func ParseBuckets(r *http.Request) (int, error) {
	buckets, err := strconv.Atoi(r.URL.Query().Get("buckets"))
	if err != nil {
		return 0, httperr.BadRequest("parameter 'buckets' must be an integer")
	}
	if buckets < 1 {
		return 0, httperr.BadRequest("parameter 'buckets' must be at least 1")
	}
	return buckets, nil
}

func parseStep(raw string) (db.StepInterval, bool) {
	switch strings.ToLower(raw) {
	case "", "day":
		return db.StepDay, true
	case "week":
		return db.StepWeek, true
	case "month":
		return db.StepMonth, true
	case "year":
		return db.StepYear, true
	default:
		return db.StepDefault, false
	}
}

func ListenActivityOptsFromRequest(r *http.Request) (db.ListenActivityOpts, error) {
	l := logger.FromContext(r.Context())

	activityRange := db.DefaultRange
	if raw := r.URL.Query().Get("range"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			l.Debug().AnErr("error", err).Msg("GetListenActivityHandler: Invalid range parameter")
			return db.ListenActivityOpts{}, invalidParam("range")
		}
		activityRange = v
	}

	month, err := parseQueryInt(r, "month", "month", 1, 12)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	year, err := parseQueryInt(r, "year", "year", 1, 0)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	if month != 0 && year == 0 {
		return db.ListenActivityOpts{}, httperr.BadRequest("month parameter requires year parameter")
	}

	artistID, err := parseQueryInt(r, "artist_id", "artist ID", 1, math.MaxInt32)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	albumID, err := parseQueryInt(r, "album_id", "album ID", 1, math.MaxInt32)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	trackID, err := parseQueryInt(r, "track_id", "track ID", 1, math.MaxInt32)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	step, ok := parseStep(r.URL.Query().Get("step"))
	if !ok {
		return db.ListenActivityOpts{}, invalidParam("step")
	}

	tz, err := parseTZ(r)
	if err != nil {
		return db.ListenActivityOpts{}, err
	}

	opts := db.ListenActivityOpts{
		Step:     step,
		Range:    activityRange,
		Month:    month,
		Year:     year,
		Timezone: tz,
		AlbumID:  int32(albumID),
		ArtistID: int32(artistID),
		TrackID:  int32(trackID),
	}

	if strings.ToLower(opts.Timezone.String()) == "local" {
		opts.Timezone, _ = time.LoadLocation("UTC")
		l.Warn().Msg("GetListenActivityHandler: Timezone is unset, using UTC")
	}

	return opts, nil
}

func OptsFromRequest(r *http.Request) (db.GetItemsOpts, error) {
	l := logger.FromContext(r.Context())

	l.Debug().Msg("OptsFromRequest: Parsing query parameters")

	limit := DefaultLimitSize
	if raw := r.URL.Query().Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > MaximumLimit {
			return db.GetItemsOpts{}, invalidParam("limit")
		}
		limit = v
	}

	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return db.GetItemsOpts{}, invalidParam("page")
		}
		// Transitional alias: the existing web UI sends page=0.
		if v == 0 {
			v = 1
		}
		page = v
	}

	artistID, err := parseQueryInt(r, "artist_id", "artist ID", 1, math.MaxInt32)
	if err != nil {
		return db.GetItemsOpts{}, err
	}
	albumID, err := parseQueryInt(r, "album_id", "album ID", 1, math.MaxInt32)
	if err != nil {
		return db.GetItemsOpts{}, err
	}
	trackID, err := parseQueryInt(r, "track_id", "track ID", 1, math.MaxInt32)
	if err != nil {
		return db.GetItemsOpts{}, err
	}

	tf, err := TimeframeFromRequest(r)
	if err != nil {
		return db.GetItemsOpts{}, err
	}

	l.Debug().Msgf("OptsFromRequest: Parsed options: limit=%d, page=%d, week=%d, month=%d, year=%d, from=%d, to=%d, artist_id=%d, album_id=%d, track_id=%d, period=%s",
		limit, page, tf.Week, tf.Month, tf.Year, tf.FromUnix, tf.ToUnix, artistID, albumID, trackID, tf.Period)

	return db.GetItemsOpts{
		Limit:     limit,
		Page:      page,
		Timeframe: tf,
		ArtistID:  artistID,
		AlbumID:   albumID,
		TrackID:   trackID,
	}, nil
}

func TimeframeFromRequest(r *http.Request) (db.Timeframe, error) {
	period, err := parsePeriod(r)
	if err != nil {
		return db.Timeframe{}, err
	}
	year, err := parseQueryInt(r, "year", "year", 1, 0)
	if err != nil {
		return db.Timeframe{}, err
	}
	month, err := parseQueryInt(r, "month", "month", 1, 12)
	if err != nil {
		return db.Timeframe{}, err
	}
	week, err := parseQueryInt(r, "week", "week", 1, 53)
	if err != nil {
		return db.Timeframe{}, err
	}
	fromUnix, err := parseQueryInt64(r, "from", "from")
	if err != nil {
		return db.Timeframe{}, err
	}
	toUnix, err := parseQueryInt64(r, "to", "to")
	if err != nil {
		return db.Timeframe{}, err
	}
	tz, err := parseTZ(r)
	if err != nil {
		return db.Timeframe{}, err
	}
	return db.Timeframe{
		Period:   period,
		Year:     year,
		Month:    month,
		Week:     week,
		FromUnix: fromUnix,
		ToUnix:   toUnix,
		Timezone: tz,
	}, nil
}

func parseTZ(r *http.Request) (*time.Location, error) {
	// this map is obviously AI.
	// i manually referenced as many links as I could and couldn't find any
	// incorrect entries here so hopefully it is all correct.
	overrides := map[string]string{
		// --- North America ---
		"America/Indianapolis":  "America/Indiana/Indianapolis",
		"America/Knoxville":     "America/Indiana/Knoxville",
		"America/Louisville":    "America/Kentucky/Louisville",
		"America/Montreal":      "America/Toronto",
		"America/Shiprock":      "America/Denver",
		"America/Fort_Wayne":    "America/Indiana/Indianapolis",
		"America/Virgin":        "America/Port_of_Spain",
		"America/Santa_Isabel":  "America/Tijuana",
		"America/Ensenada":      "America/Tijuana",
		"America/Rosario":       "America/Argentina/Cordoba",
		"America/Jujuy":         "America/Argentina/Jujuy",
		"America/Mendoza":       "America/Argentina/Mendoza",
		"America/Catamarca":     "America/Argentina/Catamarca",
		"America/Cordoba":       "America/Argentina/Cordoba",
		"America/Buenos_Aires":  "America/Argentina/Buenos_Aires",
		"America/Coral_Harbour": "America/Atikokan", //nolint:misspell // IANA tz name keeps the original spelling
		"America/Atka":          "America/Adak",
		"US/Alaska":             "America/Anchorage",
		"US/Aleutian":           "America/Adak",
		"US/Arizona":            "America/Phoenix",
		"US/Central":            "America/Chicago",
		"US/Eastern":            "America/New_York",
		"US/East-Indiana":       "America/Indiana/Indianapolis",
		"US/Hawaii":             "Pacific/Honolulu",
		"US/Indiana-Starke":     "America/Indiana/Knoxville",
		"US/Michigan":           "America/Detroit",
		"US/Mountain":           "America/Denver",
		"US/Pacific":            "America/Los_Angeles",
		"US/Samoa":              "Pacific/Pago_Pago",
		"Canada/Atlantic":       "America/Halifax",
		"Canada/Central":        "America/Winnipeg",
		"Canada/Eastern":        "America/Toronto",
		"Canada/Mountain":       "America/Edmonton",
		"Canada/Newfoundland":   "America/St_Johns",
		"Canada/Pacific":        "America/Vancouver",

		// --- Asia ---
		"Asia/Calcutta":      "Asia/Kolkata",
		"Asia/Saigon":        "Asia/Ho_Chi_Minh",
		"Asia/Katmandu":      "Asia/Kathmandu",
		"Asia/Rangoon":       "Asia/Yangon",
		"Asia/Ulan_Bator":    "Asia/Ulaanbaatar",
		"Asia/Macao":         "Asia/Macau",
		"Asia/Tel_Aviv":      "Asia/Jerusalem",
		"Asia/Ashkhabad":     "Asia/Ashgabat",
		"Asia/Chungking":     "Asia/Chongqing",
		"Asia/Dacca":         "Asia/Dhaka",
		"Asia/Istanbul":      "Europe/Istanbul",
		"Asia/Kashgar":       "Asia/Urumqi",
		"Asia/Thimbu":        "Asia/Thimphu",
		"Asia/Ujung_Pandang": "Asia/Makassar",
		"ROC":                "Asia/Taipei",
		"Iran":               "Asia/Tehran",
		"Israel":             "Asia/Jerusalem",
		"Japan":              "Asia/Tokyo",
		"Singapore":          "Asia/Singapore",
		"Hongkong":           "Asia/Hong_Kong",

		// --- Europe ---
		"Europe/Kiev":     "Europe/Kyiv",
		"Europe/Belfast":  "Europe/London",
		"Europe/Tiraspol": "Europe/Chisinau",
		"Europe/Nicosia":  "Asia/Nicosia",
		"Europe/Moscow":   "Europe/Moscow",
		"W-SU":            "Europe/Moscow",
		"GB":              "Europe/London",
		"GB-Eire":         "Europe/London",
		"Eire":            "Europe/Dublin",
		"Poland":          "Europe/Warsaw",
		"Portugal":        "Europe/Lisbon",
		"Turkey":          "Europe/Istanbul",

		// --- Australia / Pacific ---
		"Australia/ACT":        "Australia/Sydney",
		"Australia/Canberra":   "Australia/Sydney",
		"Australia/LHI":        "Australia/Lord_Howe",
		"Australia/North":      "Australia/Darwin",
		"Australia/NSW":        "Australia/Sydney",
		"Australia/Queensland": "Australia/Brisbane",
		"Australia/South":      "Australia/Adelaide",
		"Australia/Tasmania":   "Australia/Hobart",
		"Australia/Victoria":   "Australia/Melbourne",
		"Australia/West":       "Australia/Perth",
		"Australia/Yancowinna": "Australia/Broken_Hill",
		"Pacific/Samoa":        "Pacific/Pago_Pago",
		"Pacific/Yap":          "Pacific/Chuuk",
		"Pacific/Truk":         "Pacific/Chuuk",
		"Pacific/Ponape":       "Pacific/Pohnpei",
		"NZ":                   "Pacific/Auckland",
		"NZ-CHAT":              "Pacific/Chatham",

		// --- Africa ---
		"Africa/Asmera":   "Africa/Asmara",
		"Africa/Timbuktu": "Africa/Bamako",
		"Egypt":           "Africa/Cairo",
		"Libya":           "Africa/Tripoli",

		// --- Atlantic ---
		"Atlantic/Faeroe":    "Atlantic/Faroe",
		"Atlantic/Jan_Mayen": "Europe/Oslo",
		"Iceland":            "Atlantic/Reykjavik",

		// --- Etc / Misc ---
		"UTC":       "UTC",
		"Etc/UTC":   "UTC",
		"Etc/GMT":   "UTC",
		"GMT":       "UTC",
		"Zulu":      "UTC",
		"Universal": "UTC",
	}

	load := func(name string) (*time.Location, error) {
		if fixedTz, exists := overrides[name]; exists {
			name = fixedTz
		}
		return time.LoadLocation(name)
	}

	if forced := cfg.ForceTZ(); forced != nil {
		return forced, nil
	}

	if tz := r.URL.Query().Get("tz"); tz != "" {
		loc, err := load(tz)
		if err != nil {
			return nil, invalidParam("tz")
		}
		return loc, nil
	}

	if c, err := r.Cookie("tz"); err == nil && c.Value != "" {
		if loc, err := load(c.Value); err == nil {
			return loc, nil
		}
	}

	return time.Now().Location(), nil
}
