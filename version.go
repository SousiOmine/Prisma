package main

import (
	_ "embed"
	"strings"
)

// version.txt is the single source of truth for the version the app reports.
// The release workflow overwrites it from the pushed tag before building, so
// the version compared by the updater always matches the release.
//
//go:embed version.txt
var versionText string

// appVersion returns the running application's version without a leading v.
func appVersion() string {
	return strings.TrimSpace(versionText)
}
