package cfg

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCookieSecureModeFromEnv(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want CookieSecureSetting
	}{
		{name: "default auto", env: "", want: SecureCookieAuto},
		{name: "auto", env: "auto", want: SecureCookieAuto},
		{name: "true", env: "true", want: SecureCookieAlways},
		{name: "true uppercase", env: "TRUE", want: SecureCookieAlways},
		{name: "false", env: "false", want: SecureCookieNever},
		{name: "false mixed case with spaces", env: " FaLsE ", want: SecureCookieNever},
		{name: "unknown falls back to auto", env: "sometimes", want: SecureCookieAuto},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadConfig(func(key string) string {
				if key == COOKIE_SECURE_ENV {
					return tc.env
				}
				return ""
			}, "test")
			require.NoError(t, err)
			assert.Equal(t, tc.want, cfg.cookieSecureMode)
		})
	}
}

func TestCookieSecureModeGetterSetter(t *testing.T) {
	require.NoError(t, Load(func(string) string { return "" }, "test"))
	prev := CookieSecureMode()
	t.Cleanup(func() { SetCookieSecureMode(prev) })

	assert.Equal(t, SecureCookieAuto, prev)
	SetCookieSecureMode(SecureCookieAlways)
	assert.Equal(t, SecureCookieAlways, CookieSecureMode())
}

func TestConfigDirGetterSetter(t *testing.T) {
	require.NoError(t, Load(func(string) string { return "" }, "test"))
	prev := ConfigDir()
	t.Cleanup(func() { SetConfigDir(prev) })

	dir := t.TempDir()
	SetConfigDir(dir)
	assert.Equal(t, dir, ConfigDir())
}

func TestLoadConfigIgnoresRemovedFlags(t *testing.T) {
	cfg, err := loadConfig(func(key string) string {
		switch key {
		case "KOITO_SQLITE_ENABLED":
			return "true"
		case "KOITO_ALLOWED_HOSTS":
			return "*"
		default:
			return ""
		}
	}, "test")
	require.NoError(t, err)
	assert.Equal(t, defaultListenPort, cfg.listenPort)
	assert.Equal(t, defaultMusicBrainzUrl, cfg.musicBrainzUrl)
}

func TestLoadConfigRejectsDatabaseURL(t *testing.T) {
	_, err := loadConfig(func(key string) string {
		if key == DATABASE_URL_ENV {
			return "postgres://localhost/koito"
		}
		return ""
	}, "test")
	require.ErrorContains(t, err, DATABASE_URL_ENV)
}

func mapEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(mapEnv(nil), "v1.2.3")
	require.NoError(t, err)

	assert.Empty(t, cfg.bindAddr)
	assert.Equal(t, defaultListenPort, cfg.listenPort)
	assert.Equal(t, defaultMusicBrainzUrl, cfg.musicBrainzUrl)
	assert.Equal(t, 1, cfg.musicBrainzRateLimit)
	assert.Equal(t, "Koito v1.2.3 (contact@koito.io)", cfg.userAgent)
	assert.Equal(t, "admin", cfg.defaultUsername)
	assert.Equal(t, "changeme", cfg.defaultPw)
	assert.Empty(t, cfg.defaultTheme)
	assert.Equal(t, "/etc/koito", cfg.configDir)
	assert.Equal(t, []string{""}, cfg.allowedOrigins)
	assert.Equal(t, 1, cfg.logLevel)
	assert.Equal(t, SecureCookieAuto, cfg.cookieSecureMode)
	assert.Nil(t, cfg.forceTZ)
	assert.False(t, cfg.structuredLogging)
	assert.False(t, cfg.lbzRelayEnabled)
	assert.False(t, cfg.disableDeezer)
	assert.False(t, cfg.disableCAA)
	assert.False(t, cfg.disableMusicBrainz)
	assert.False(t, cfg.subsonicEnabled)
	assert.False(t, cfg.skipImport)
	assert.False(t, cfg.fetchImageDuringImport)
	assert.False(t, cfg.disableRateLimit)
	assert.False(t, cfg.loginGate)
	assert.Zero(t, cfg.importThrottleMs)
	assert.True(t, cfg.importBefore.IsZero())
	assert.True(t, cfg.importAfter.IsZero())
	require.Len(t, cfg.artistSeparators, 1)
	assert.True(t, cfg.artistSeparators[0].MatchString("A · B"))
}

func TestLoadConfigParsesEnvironment(t *testing.T) {
	env := map[string]string{
		BIND_ADDR_ENV:                  "127.0.0.1",
		LISTEN_PORT_ENV:                "9000",
		MUSICBRAINZ_URL_ENV:            "https://mb.example",
		MUSICBRAINZ_RATE_LIMIT_ENV:     "5",
		ENABLE_LBZ_RELAY_ENV:           "true",
		LBZ_RELAY_URL_ENV:              "https://relay.example",
		LBZ_RELAY_TOKEN_ENV:            "secret",
		IMPORT_BEFORE_UNIX_ENV:         "1700000000",
		IMPORT_AFTER_UNIX_ENV:          "1700000100",
		THROTTLE_IMPORTS_MS:            "25",
		DISABLE_RATE_LIMIT_ENV:         "TRUE",
		ENABLE_STRUCTURED_LOGGING_ENV:  "true",
		FETCH_IMAGES_DURING_IMPORT_ENV: "true",
		DISABLE_DEEZER_ENV:             "true",
		DISABLE_COVER_ART_ARCHIVE_ENV:  "true",
		DISABLE_MUSICBRAINZ_ENV:        "true",
		SUBSONIC_URL_ENV:               "https://subsonic.example",
		SUBSONIC_PARAMS_ENV:            "u=admin&p=secret",
		LASTFM_API_KEY_ENV:             "lastfm-key",
		SKIP_IMPORT_ENV:                "true",
		DEFAULT_USERNAME_ENV:           "me",
		DEFAULT_PASSWORD_ENV:           "pw",
		DEFAULT_THEME_ENV:              "yuu",
		CONFIG_DIR_ENV:                 "/tmp/koito-test",
		CORS_ORIGINS_ENV:               "https://a.example,https://b.example",
		ARTIST_SEPARATORS_ENV:          `\s+&\s+;;feat\.`,
		LOGIN_GATE_ENV:                 "TRUE",
		COOKIE_SECURE_ENV:              "true",
		FORCE_TZ:                       "America/New_York",
		LOG_LEVEL_ENV:                  "debug",
	}

	cfg, err := loadConfig(mapEnv(env), "v9.9.9")
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.1", cfg.bindAddr)
	assert.Equal(t, 9000, cfg.listenPort)
	assert.Equal(t, "https://mb.example", cfg.musicBrainzUrl)
	assert.Equal(t, 5, cfg.musicBrainzRateLimit)
	assert.True(t, cfg.lbzRelayEnabled)
	assert.Equal(t, "https://relay.example", cfg.lbzRelayUrl)
	assert.Equal(t, "secret", cfg.lbzRelayToken)
	assert.Equal(t, time.Unix(1700000000, 0), cfg.importBefore)
	assert.Equal(t, time.Unix(1700000100, 0), cfg.importAfter)
	assert.Equal(t, 25, cfg.importThrottleMs)
	assert.True(t, cfg.disableRateLimit)
	assert.True(t, cfg.structuredLogging)
	assert.True(t, cfg.fetchImageDuringImport)
	assert.True(t, cfg.disableDeezer)
	assert.True(t, cfg.disableCAA)
	assert.True(t, cfg.disableMusicBrainz)
	assert.True(t, cfg.subsonicEnabled)
	assert.Equal(t, "https://subsonic.example", cfg.subsonicUrl)
	assert.Equal(t, "u=admin&p=secret", cfg.subsonicParams)
	assert.Equal(t, "lastfm-key", cfg.lastfmApiKey)
	assert.True(t, cfg.skipImport)
	assert.Equal(t, "me", cfg.defaultUsername)
	assert.Equal(t, "pw", cfg.defaultPw)
	assert.Equal(t, "yuu", cfg.defaultTheme)
	assert.Equal(t, "/tmp/koito-test", cfg.configDir)
	assert.Equal(t, []string{"https://a.example", "https://b.example"}, cfg.allowedOrigins)
	require.Len(t, cfg.artistSeparators, 2)
	assert.True(t, cfg.artistSeparators[0].MatchString("A & B"))
	assert.True(t, cfg.artistSeparators[1].MatchString("feat."))
	assert.True(t, cfg.loginGate)
	assert.Equal(t, SecureCookieAlways, cfg.cookieSecureMode)
	require.NotNil(t, cfg.forceTZ)
	assert.Equal(t, "America/New_York", cfg.forceTZ.String())
	assert.Equal(t, 0, cfg.logLevel)
	assert.Equal(t, "Koito v9.9.9 (contact@koito.io)", cfg.userAgent)
}

func TestLoadConfigLogLevels(t *testing.T) {
	tests := []struct {
		env  string
		want int
	}{
		{env: "", want: 1},
		{env: "info", want: 1},
		{env: "debug", want: 0},
		{env: "DEBUG", want: 0},
		{env: "warn", want: 2},
		{env: "error", want: 3},
		{env: "fatal", want: 4},
	}
	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			cfg, err := loadConfig(mapEnv(map[string]string{LOG_LEVEL_ENV: tt.env}), "test")
			require.NoError(t, err)
			assert.Equal(t, tt.want, cfg.logLevel)
		})
	}
}

func TestLoadConfigErrors(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{
			name:    "rate limit with default musicbrainz url",
			env:     map[string]string{MUSICBRAINZ_RATE_LIMIT_ENV: "5"},
			wantErr: MUSICBRAINZ_RATE_LIMIT_ENV,
		},
		{
			name:    "invalid artist separator regex",
			env:     map[string]string{ARTIST_SEPARATORS_ENV: "["},
			wantErr: "failed to compile regex pattern",
		},
		{
			name:    "invalid forced timezone",
			env:     map[string]string{FORCE_TZ: "Not/A_Zone"},
			wantErr: "forced timezone 'Not/A_Zone' is not a valid timezone",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := loadConfig(mapEnv(tt.env), "test")
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestParseBool(t *testing.T) {
	assert.True(t, parseBool("true"))
	assert.True(t, parseBool("TRUE"))
	assert.True(t, parseBool("True"))
	assert.False(t, parseBool(""))
	assert.False(t, parseBool("1"))
	assert.False(t, parseBool("false"))
}

func TestGettersAndSetters(t *testing.T) {
	require.NoError(t, Load(func(string) string { return "" }, "test"))

	prevLoginGate := LoginGate()
	prevLbzEnabled := LbzRelayEnabled()
	prevLbzURL, prevLbzToken := LbzRelayUrl(), LbzRelayToken()
	prevOrigins := append([]string(nil), AllowedOrigins()...)
	t.Cleanup(func() {
		SetLoginGate(prevLoginGate)
		SetLbzRelay(prevLbzEnabled, prevLbzURL, prevLbzToken)
		SetAllowedOrigins(prevOrigins)
	})

	assert.Equal(t, ":4110", ListenAddr())
	assert.Equal(t, "Koito test (contact@koito.io)", UserAgent())
	assert.Equal(t, defaultMusicBrainzUrl, MusicBrainzUrl())
	assert.Equal(t, 1, MusicBrainzRateLimit())
	assert.Equal(t, 1, LogLevel())
	assert.False(t, StructuredLogging())
	assert.False(t, LbzRelayEnabled())
	assert.Empty(t, LbzRelayUrl())
	assert.Empty(t, LbzRelayToken())
	assert.Equal(t, "changeme", DefaultPassword())
	assert.Equal(t, "admin", DefaultUsername())
	assert.Empty(t, DefaultTheme())
	assert.False(t, DeezerDisabled())
	assert.False(t, CoverArtArchiveDisabled())
	assert.False(t, MusicBrainzDisabled())
	assert.False(t, SubsonicEnabled())
	assert.Empty(t, SubsonicUrl())
	assert.Empty(t, SubsonicParams())
	assert.Empty(t, LastFMApiKey())
	assert.False(t, SkipImport())
	assert.Equal(t, []string{""}, AllowedOrigins())
	assert.False(t, RateLimitDisabled())
	assert.Zero(t, ThrottleImportMs())
	before, after := ImportWindow()
	assert.True(t, before.IsZero())
	assert.True(t, after.IsZero())
	assert.False(t, FetchImagesDuringImport())
	require.Len(t, ArtistSeparators(), 1)
	assert.False(t, LoginGate())
	assert.Nil(t, ForceTZ())

	SetLoginGate(true)
	assert.True(t, LoginGate())
	SetLbzRelay(true, "https://relay.example", "token")
	assert.True(t, LbzRelayEnabled())
	assert.Equal(t, "https://relay.example", LbzRelayUrl())
	assert.Equal(t, "token", LbzRelayToken())
	origins := []string{"https://a.example", "https://b.example"}
	SetAllowedOrigins(origins)
	origins[0] = "changed"
	assert.Equal(t, []string{"https://a.example", "https://b.example"}, AllowedOrigins())
}
