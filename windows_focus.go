package main

import (
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// scheduleWindowsFocusRefresh re-applies WebView focus shortly after Windows
// finishes activating the window. Wails v3.1.0 calls MoveFocus(PROGRAMMATIC)
// synchronously from WM_ACTIVATE/WM_SETFOCUS. With TSF-based IMEs such as
// SweetIME that leaves the IME input state stale after Alt+Tab or switching
// virtual desktops: the preedit text is invisible until it is committed.
// Calling Focus from here after activation completes mirrors the deferred
// focus fix in wailsapp/wails#6596 until Wails includes it.
func (s *AppService) scheduleWindowsFocusRefresh(win *application.WebviewWindow) {
	if runtime.GOOS != "windows" || win == nil {
		return
	}
	s.refocusMu.Lock()
	if time.Since(s.lastRefocus) < 400*time.Millisecond {
		s.refocusMu.Unlock()
		return
	}
	s.lastRefocus = time.Now()
	s.refocusMu.Unlock()
	time.AfterFunc(40*time.Millisecond, func() {
		if win.IsFocused() {
			win.Focus()
		}
	})
}
