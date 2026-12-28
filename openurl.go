package main

import (
	"errors"
	"net/url"
	"runtime"
	"strings"
)

// desktopOpenURL opens a URL in the desktop's default browser. It is a
// variable so tests can replace the native call.
var desktopOpenURL = func(s *AppService, target string) error {
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	return s.app.Browser.OpenURL(target)
}

// OpenExternalURL opens an http or https link from a memo in the system
// browser. Android uses the browser intent, desktop uses the default browser.
func (s *AppService) OpenExternalURL(raw string) error {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("このリンクは開けません")
	}
	if runtime.GOOS == "android" {
		openMobileURL(raw)
		return nil
	}
	return desktopOpenURL(s, raw)
}
