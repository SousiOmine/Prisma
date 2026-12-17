//go:build android

package main

import (
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// prepareDeviceDirs puts the device settings, the index and the default
// library folder inside the app's private files directory on Android.
// Per-device folders cannot live in the user's home directory there.
func prepareDeviceDirs() {
	base := application.Mobile.StoragePath()
	if base == "" {
		return
	}
	os.Setenv("PRISMA_CONFIG_DIR", filepath.Join(base, "config"))
	os.Setenv("PRISMA_DATA_DIR", filepath.Join(base, "data"))
	os.Setenv("PRISMA_LIBRARY_DIR", filepath.Join(base, "libraries"))
}
