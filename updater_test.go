package main

import (
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestApplyUpdateEventFlow(t *testing.T) {
	st := UpdateStatus{CurrentVersion: "0.1.0", State: string(updater.StateIdle)}
	rel := &updater.Release{
		Version:     "0.2.0",
		Notes:       "テスト用の更新",
		PublishedAt: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC),
		Artifact:    updater.Artifact{Filename: "prisma_linux_amd64.tar.gz", Size: 1234},
	}

	steps := []struct {
		name string
		data any
		want string
	}{
		{updater.EventCheckStarted, nil, string(updater.StateChecking)},
		{updater.EventUpdateAvailable, rel, string(updater.StateAvailable)},
		{updater.EventDownloadStarted, rel, string(updater.StateDownloading)},
		{updater.EventDownloadProgress, updater.Progress{Written: 617, Total: 1234}, string(updater.StateDownloading)},
		{updater.EventVerifying, rel, string(updater.StateVerifying)},
		{updater.EventInstalling, rel, string(updater.StateInstalling)},
		{updater.EventUpdateReady, rel, string(updater.StateReady)},
	}
	for _, step := range steps {
		if !applyUpdateEvent(&st, step.name, step.data, false) {
			t.Fatalf("%s: changed = false", step.name)
		}
		if st.State != step.want {
			t.Fatalf("%s: state = %q, want %q", step.name, st.State, step.want)
		}
	}
	if st.Version != "0.2.0" || st.Notes != "テスト用の更新" {
		t.Fatalf("release info not kept: %+v", st)
	}
	if st.Size != 1234 || st.PublishedAt != "2026-12-16T09:00:00Z" {
		t.Fatalf("release metadata not kept: %+v", st)
	}
	if st.Progress != 100 || st.Error != "" {
		t.Fatalf("ready snapshot = %+v", st)
	}
}

func TestApplyUpdateEventNoUpdateClearsRelease(t *testing.T) {
	st := UpdateStatus{
		CurrentVersion: "0.1.0",
		State:          string(updater.StateAvailable),
		Version:        "0.2.0",
		Notes:          "メモ",
		PublishedAt:    "2026-12-16T09:00:00Z",
		Size:           1234,
		Progress:       40,
	}
	applyUpdateEvent(&st, updater.EventNoUpdate, nil, false)
	if st.State != string(updater.StateUpToDate) {
		t.Fatalf("state = %q", st.State)
	}
	if st.Version != "" || st.Notes != "" || st.PublishedAt != "" || st.Size != 0 || st.Progress != 0 || st.Error != "" {
		t.Fatalf("stale fields left: %+v", st)
	}
}

func TestApplyUpdateEventCheckErrorIsSilent(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateChecking), Error: "古いエラー"}
	applyUpdateEvent(&st, updater.EventError, updater.ErrorInfo{Stage: updater.StageCheck, Message: "offline"}, false)
	if st.State != string(updater.StateIdle) || st.Error != "" {
		t.Fatalf("check error should be silent: %+v", st)
	}
}

func TestApplyUpdateEventInstallErrorShown(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateInstalling), Version: "0.2.0"}
	applyUpdateEvent(&st, updater.EventError, updater.ErrorInfo{Stage: updater.StageInstall, Message: "denied"}, false)
	if st.State != string(updater.StateError) || st.Error != "更新を適用できませんでした" {
		t.Fatalf("install error not surfaced: %+v", st)
	}
	if st.Version != "0.2.0" {
		t.Fatalf("version lost on error: %+v", st)
	}
}

func TestApplyUpdateEventIgnoresUnknownAndBadPayloads(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateIdle)}
	if applyUpdateEvent(&st, "something:else", nil, false) {
		t.Fatal("unknown event reported a change")
	}
	if applyUpdateEvent(&st, updater.EventUpdateAvailable, "not a release", false) {
		t.Fatal("bad payload reported a change")
	}
	if applyUpdateEvent(&st, updater.EventDownloadProgress, "not progress", false) {
		t.Fatal("bad progress payload reported a change")
	}
}

func TestMatchUpdaterAssetPicksArchiveOverInstallers(t *testing.T) {
	assets := []github.ReleaseAsset{
		{Name: "prisma_linux_amd64.AppImage"},
		{Name: "prisma_linux_amd64.deb"},
		{Name: "prisma_linux_amd64.rpm"},
		{Name: "prisma_linux_amd64.tar.gz"},
		{Name: "prisma_windows_amd64_installer.exe"},
		{Name: "prisma_windows_amd64.zip"},
		{Name: "prisma_darwin_arm64.dmg"},
		{Name: "prisma_darwin_arm64.zip"},
		{Name: "prisma_darwin_amd64.dmg"},
		{Name: "prisma_darwin_amd64.zip"},
	}
	cases := []struct {
		platform, arch, want string
	}{
		{"linux", "amd64", "prisma_linux_amd64.tar.gz"},
		{"windows", "amd64", "prisma_windows_amd64.zip"},
		{"darwin", "arm64", "prisma_darwin_arm64.zip"},
		{"darwin", "amd64", "prisma_darwin_amd64.zip"},
	}
	for _, c := range cases {
		idx := matchUpdaterAsset(updater.CheckRequest{Platform: c.platform, Arch: c.arch}, assets)
		if idx < 0 || assets[idx].Name != c.want {
			t.Errorf("%s/%s: got index %d, want %s", c.platform, c.arch, idx, c.want)
		}
	}
	if idx := matchUpdaterAsset(updater.CheckRequest{Platform: "linux", Arch: "arm64"}, assets); idx != -1 {
		t.Errorf("linux/arm64: got %d, want -1", idx)
	}
	if idx := matchUpdaterAsset(updater.CheckRequest{Platform: "plan9", Arch: "amd64"}, assets); idx != -1 {
		t.Errorf("plan9: got %d, want -1", idx)
	}
}

func TestApplyUpdateEventManualCheckErrorIsShown(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateChecking)}
	applyUpdateEvent(&st, updater.EventError, updater.ErrorInfo{Stage: updater.StageCheck, Message: "offline"}, true)
	if st.State != string(updater.StateError) || st.Error != "更新を確認できませんでした" {
		t.Fatalf("manual check error not surfaced: %+v", st)
	}
}

func TestApplyUpdateEventCheckStartedClearsPreviousRelease(t *testing.T) {
	st := UpdateStatus{
		State:       string(updater.StateError),
		Version:     "0.2.0",
		Notes:       "メモ",
		PublishedAt: "2026-12-16T09:00:00Z",
		Size:        1234,
		Progress:    80,
		Error:       "更新をダウンロードできませんでした",
	}
	if !applyUpdateEvent(&st, updater.EventCheckStarted, nil, true) {
		t.Fatal("check started reported no change")
	}
	if st.State != string(updater.StateChecking) || st.Version != "" || st.Notes != "" || st.PublishedAt != "" || st.Size != 0 || st.Progress != 0 || st.Error != "" {
		t.Fatalf("stale release left after check started: %+v", st)
	}
}
