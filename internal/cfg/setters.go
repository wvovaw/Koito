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
