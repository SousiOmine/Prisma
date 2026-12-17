// Package device locates Prisma's per-device folders and stores settings that
// belong to this device only (the list of libraries, later shortcuts and
// appearance choices). Library-level settings live inside the library folder.
package device

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

// SettingsVersion is the schema version of settings.json.
const SettingsVersion = 1

// LibraryRef is one library registered on this device.
type LibraryRef struct {
	Path    string `json:"path"`
	AddedAt string `json:"addedAt,omitempty"`
}

// Appearance is the device-local look: the theme and accent colour. The
// empty strings mean "not chosen yet"; core fills in the defaults.
type Appearance struct {
	Theme  string `json:"theme,omitempty"`
	Accent string `json:"accent,omitempty"`
}

// Settings is the content of the device settings file.
type Settings struct {
	Version       int          `json:"version"`
	Libraries     []LibraryRef `json:"libraries"`
	LastLibraryID string       `json:"lastLibraryId,omitempty"`
	Appearance    Appearance   `json:"appearance"`
}

// Device is the opened per-device configuration.
type Device struct {
	ConfigDir    string
	DataDir      string
	SettingsPath string
	Settings     Settings
}

// Open resolves the device folders and reads settings.json when present.
// PRISMA_CONFIG_DIR and PRISMA_DATA_DIR override the default locations; the
// tests and the automation harness use them.
func Open() (*Device, error) {
	cfg, err := configDir()
	if err != nil {
		return nil, err
	}
	data, err := dataDir()
	if err != nil {
		return nil, err
	}
	d := &Device{
		ConfigDir:    cfg,
		DataDir:      data,
		SettingsPath: filepath.Join(cfg, "settings.json"),
	}
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(d.SettingsPath)
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &d.Settings); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, err
	}
	if d.Settings.Version == 0 {
		d.Settings.Version = SettingsVersion
	}
	if d.Settings.Libraries == nil {
		d.Settings.Libraries = []LibraryRef{}
	}
	return d, nil
}

// Save writes settings.json atomically.
func (d *Device) Save() error {
	if err := os.MkdirAll(d.ConfigDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(d.Settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(d.ConfigDir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, d.SettingsPath); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func configDir() (string, error) {
	if v := os.Getenv("PRISMA_CONFIG_DIR"); v != "" {
		return v, nil
	}
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "Prisma"), nil
	case "windows":
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "Prisma"), nil
	default:
		if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
			return filepath.Join(v, "prisma"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config", "prisma"), nil
	}
}

func dataDir() (string, error) {
	if v := os.Getenv("PRISMA_DATA_DIR"); v != "" {
		return v, nil
	}
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "Prisma"), nil
	case "windows":
		base, err := os.UserCacheDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "Prisma"), nil
	default:
		if v := os.Getenv("XDG_DATA_HOME"); v != "" {
			return filepath.Join(v, "prisma"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".local", "share", "prisma"), nil
	}
}
