//go:build (linux || windows) && !android && !ios

package main

import (
	"errors"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// enableAutostart registers the app to start at login with --autostart.
func enableAutostart(app *application.App) error {
	if app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	if err := app.Autostart.EnableWithOptions(application.AutostartOptions{
		Identifier: autostartIdentifier,
		Arguments:  []string{autostartFlag},
	}); err != nil {
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	return nil
}

// disableAutostart removes the login registration for this app.
func disableAutostart(app *application.App) error {
	if app == nil {
		return nil
	}
	if err := app.Autostart.Disable(); err != nil {
		return fmt.Errorf("ログイン時の自動起動を解除できませんでした: %w", err)
	}
	return nil
}
