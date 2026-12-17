//go:build darwin && !ios

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// On macOS Wails registers bundled apps with SMAppService, which cannot pass
// --autostart. Prisma writes its own LaunchAgent plist instead, so the login
// launch always carries the flag and starts with a hidden window. launchd
// loads files in ~/Library/LaunchAgents at login; no launchctl call is needed
// and the app is not started a second time while it is already running.
func autostartPlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("ホームフォルダを取得できません: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", autostartIdentifier+".plist"), nil
}

func enableAutostart(app *application.App) error {
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	path, err := autostartPlistPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	body := autostartPlistBody(autostartIdentifier, exe, []string{autostartFlag})
	tmp, err := os.CreateTemp(dir, ".prisma-autostart-*.tmp")
	if err != nil {
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		os.Remove(name)
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return fmt.Errorf("ログイン時の自動起動を登録できませんでした: %w", err)
	}
	return nil
}

func disableAutostart(app *application.App) error {
	path, err := autostartPlistPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("ログイン時の自動起動を解除できませんでした: %w", err)
	}
	return nil
}
