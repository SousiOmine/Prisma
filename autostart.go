package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// autostartFlag is on the login item's command line. A launch with it starts
// with the window hidden and keeps Prisma in the background.
const autostartFlag = "--autostart"

// appIdentifier names Prisma to the OS. It is the login item's identifier on
// every platform and the single-instance key on desktop.
const appIdentifier = "com.sousiomine.prisma"

// AutostartStatus is the login autostart setting shown in the settings screen.
type AutostartStatus struct {
	Enabled   bool `json:"enabled"`
	Supported bool `json:"supported"`
}

func autostartSupported() bool {
	return desktopSupported()
}

// launchedAtLogin reports whether this process was started by the login item.
// args is os.Args, including the program name.
func launchedAtLogin(args []string) bool {
	for _, arg := range args[1:] {
		if arg == autostartFlag {
			return true
		}
	}
	return false
}

// GetAutostart returns the stored login autostart preference.
func (s *AppService) GetAutostart() AutostartStatus {
	return AutostartStatus{Enabled: s.core.AutostartEnabled(), Supported: autostartSupported()}
}

// SetAutostart turns the login item on or off and stores the preference.
func (s *AppService) SetAutostart(enabled bool) (AutostartStatus, error) {
	if !autostartSupported() {
		return AutostartStatus{}, errors.New("この端末では自動起動に対応していません")
	}
	var err error
	if enabled {
		err = enableAutostart(s.app)
	} else {
		err = disableAutostart(s.app)
	}
	if err != nil {
		return AutostartStatus{}, err
	}
	if err := s.core.SetAutostartEnabled(enabled); err != nil {
		return AutostartStatus{}, err
	}
	return AutostartStatus{Enabled: enabled, Supported: true}, nil
}

// applyAutostart makes the OS registration match the stored preference when
// the app starts. Enabling again also refreshes the registered path after an
// update or after the app folder moved.
func (s *AppService) applyAutostart() {
	if !autostartSupported() {
		return
	}
	if s.core.AutostartEnabled() {
		if err := enableAutostart(s.app); err != nil {
			log.Printf("prisma: ログイン時の自動起動を登録できませんでした: %v", err)
		}
		return
	}
	if err := disableAutostart(s.app); err != nil {
		log.Printf("prisma: ログイン時の自動起動を解除できませんでした: %v", err)
	}
}

// autostartExecutable returns the running executable with symlinks resolved,
// so the login item keeps pointing at the real binary.
func autostartExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("実行ファイルの場所を取得できません: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		return resolved, nil
	}
	return exe, nil
}
