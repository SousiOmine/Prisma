package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestMatchAndroidUpdateAsset(t *testing.T) {
	assets := []github.ReleaseAsset{
		{Name: "prisma_linux_amd64.tar.gz"},
		{Name: "prisma_android_universal.apk"},
		{Name: "SHA256SUMS"},
	}
	idx := matchAndroidUpdateAsset(updater.CheckRequest{}, assets)
	if idx != 1 {
		t.Fatalf("idx = %d, want 1", idx)
	}
	if got := matchAndroidUpdateAsset(updater.CheckRequest{}, assets[:1]); got != -1 {
		t.Fatalf("missing asset idx = %d, want -1", got)
	}
}

func nextTestVersion(t *testing.T) (tag, version string) {
	t.Helper()
	parts := strings.Split(appVersion(), ".")
	if len(parts) != 3 {
		t.Fatalf("appVersion() = %q, want x.y.z", appVersion())
	}
	patch, err := strconv.Atoi(parts[2])
	if err != nil {
		t.Fatalf("appVersion() = %q: %v", appVersion(), err)
	}
	version = fmt.Sprintf("%s.%s.%d", parts[0], parts[1], patch+1)
	return "v" + version, version
}

func releaseBody(tag string, withAPK bool) string {
	assets := []map[string]any{
		{"id": 1, "name": "prisma_linux_amd64.tar.gz", "content_type": "application/gzip", "size": 10, "url": "https://example.invalid/linux"},
	}
	if withAPK {
		assets = append(assets, map[string]any{
			"id": 2, "name": "prisma_android_universal.apk",
			"content_type": "application/vnd.android.package-archive",
			"size":         100, "url": "https://example.invalid/apk",
		})
	}
	data, _ := json.Marshal(map[string]any{
		"tag_name":     tag,
		"name":         "Prisma",
		"body":         "release notes",
		"draft":        false,
		"prerelease":   false,
		"published_at": "2026-12-21T00:00:00Z",
		"html_url":     "https://github.com/SousiOmine/Prisma/releases/tag/" + tag,
		"assets":       assets,
	})
	return string(data)
}

func TestCheckAndroidUpdate(t *testing.T) {
	newTag, newVersion := nextTestVersion(t)
	status := http.StatusOK
	body := releaseBody(newTag, true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/SousiOmine/Prisma/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	t.Setenv("PRISMA_UPDATE_API_BASE", srv.URL+"/")

	svc := &AppService{}
	got, err := svc.CheckAndroidUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if !got.Available || got.Version != newVersion {
		t.Fatalf("update = %+v, want available %s", got, newVersion)
	}

	body = releaseBody("v"+appVersion(), true)
	got, err = svc.CheckAndroidUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if got.Available || got.Version != "" {
		t.Fatalf("same version = %+v, want up to date", got)
	}

	body = releaseBody(newTag, false)
	if _, err := svc.CheckAndroidUpdate(); err == nil || err.Error() != "更新を確認できませんでした" {
		t.Fatalf("missing APK error = %v", err)
	}

	status = http.StatusForbidden
	body = "rate limit"
	if _, err := svc.CheckAndroidUpdate(); err == nil || err.Error() != "更新を確認できませんでした。時間をおいて再試行してください" {
		t.Fatalf("403 error = %v", err)
	}

	status = http.StatusInternalServerError
	body = "boom"
	if _, err := svc.CheckAndroidUpdate(); err == nil || err.Error() != "更新を確認できませんでした" {
		t.Fatalf("500 error = %v", err)
	}

	srv.Close()
	if _, err := svc.CheckAndroidUpdate(); err == nil || err.Error() != "更新を確認できませんでした" {
		t.Fatalf("offline error = %v", err)
	}
}

func TestOpenDownloadPage(t *testing.T) {
	old := openMobileURL
	t.Cleanup(func() { openMobileURL = old })
	var opened string
	openMobileURL = func(url string) { opened = url }

	var nilApp *AppService = &AppService{}
	if err := nilApp.openDownloadPage("android"); err != nil {
		t.Fatal(err)
	}
	if opened != downloadPageURL {
		t.Fatalf("opened URL = %q, want %q", opened, downloadPageURL)
	}
	if err := nilApp.openDownloadPage("linux"); err == nil || err.Error() != "アプリがまだ起動していません" {
		t.Fatalf("desktop without app error = %v", err)
	}
}
