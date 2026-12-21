package main

import (
	"context"
	"errors"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	// androidUpdateAsset is the APK published on every GitHub release.
	androidUpdateAsset = "prisma_android_universal.apk"
	// downloadPageURL is where the Android app sends users to install a newer
	// APK. Android has no in-app installer; the system browser downloads it.
	downloadPageURL = "https://github.com/SousiOmine/Prisma/releases/latest"
)

// AndroidUpdateInfo is the result of checking GitHub Releases for a newer
// Android build.
type AndroidUpdateInfo struct {
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
}

// openMobileURL opens a URL in the system browser on Android. It is a
// variable so tests can replace the native call.
var openMobileURL = func(url string) {
	application.Mobile.OpenURL(url)
}

// matchAndroidUpdateAsset finds the Android APK among a release's assets.
func matchAndroidUpdateAsset(_ updater.CheckRequest, assets []github.ReleaseAsset) int {
	for i, a := range assets {
		if a.Name == androidUpdateAsset {
			return i
		}
	}
	return -1
}

// CheckAndroidUpdate asks GitHub Releases whether a build newer than this
// one exists. It only checks; the user continues on the download page.
func (s *AppService) CheckAndroidUpdate() (*AndroidUpdateInfo, error) {
	cfg := github.Config{
		Repository:   updaterRepository,
		AssetMatcher: matchAndroidUpdateAsset,
	}
	if base := strings.TrimSpace(os.Getenv("PRISMA_UPDATE_API_BASE")); base != "" {
		cfg.BaseURL = base
	}
	provider, err := github.New(cfg)
	if err != nil {
		return nil, errors.New("更新を確認できませんでした")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rel, err := provider.Check(ctx, updater.CheckRequest{
		CurrentVersion: appVersion(),
		Platform:       "android",
		Arch:           runtime.GOARCH,
	})
	if err != nil {
		log.Printf("prisma: Android 更新確認: %v", err)
		if strings.Contains(err.Error(), "api 403") {
			return nil, errors.New("更新を確認できませんでした。時間をおいて再試行してください")
		}
		return nil, errors.New("更新を確認できませんでした")
	}
	if rel == nil {
		return &AndroidUpdateInfo{Available: false}, nil
	}
	return &AndroidUpdateInfo{Available: true, Version: rel.Version}, nil
}

// OpenDownloadPage opens the GitHub Releases page in the browser so the user
// can download the newer APK. On Android it uses the system browser intent;
// desktop builds use the system default browser.
func (s *AppService) OpenDownloadPage() error {
	return s.openDownloadPage(runtime.GOOS)
}

func (s *AppService) openDownloadPage(goos string) error {
	if goos == "android" {
		openMobileURL(downloadPageURL)
		return nil
	}
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	return s.app.Browser.OpenURL(downloadPageURL)
}
