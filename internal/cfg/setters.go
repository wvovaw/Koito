package cfg

func SetLoginGate(val bool) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.loginGate = val
}

func SetCookieSecureMode(mode CookieSecureSetting) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.cookieSecureMode = mode
}

func SetLbzRelay(enabled bool, relayURL, token string) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.lbzRelayEnabled = enabled
	globalConfig.lbzRelayUrl = relayURL
	globalConfig.lbzRelayToken = token
}

func SetAllowedOrigins(origins []string) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.allowedOrigins = append([]string(nil), origins...)
}

func SetConfigDir(dir string) {
	lock.Lock()
	defer lock.Unlock()
	globalConfig.configDir = dir
}
