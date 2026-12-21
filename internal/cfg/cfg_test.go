package cfg

import (
	"testing"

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
