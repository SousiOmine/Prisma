//go:build android || ios || (!linux && !windows && !darwin)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// Mobile platforms manage app lifetime themselves; no login item exists.
func enableAutostart(app *application.App) error  { return nil }
func disableAutostart(app *application.App) error { return nil }
