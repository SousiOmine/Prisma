package main

import (
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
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
		if !applyUpdateEvent(&st, step.name, step.data) {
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
	applyUpdateEvent(&st, updater.EventNoUpdate, nil)
	if st.State != string(updater.StateUpToDate) {
		t.Fatalf("state = %q", st.State)
	}
	if st.Version != "" || st.Notes != "" || st.PublishedAt != "" || st.Size != 0 || st.Progress != 0 || st.Error != "" {
		t.Fatalf("stale fields left: %+v", st)
	}
}

func TestApplyUpdateEventCheckErrorIsSilent(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateChecking), Error: "古いエラー"}
	applyUpdateEvent(&st, updater.EventError, updater.ErrorInfo{Stage: updater.StageCheck, Message: "offline"})
	if st.State != string(updater.StateIdle) || st.Error != "" {
		t.Fatalf("check error should be silent: %+v", st)
	}
}

func TestApplyUpdateEventInstallErrorShown(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateInstalling), Version: "0.2.0"}
	applyUpdateEvent(&st, updater.EventError, updater.ErrorInfo{Stage: updater.StageInstall, Message: "denied"})
	if st.State != string(updater.StateError) || st.Error != "更新を適用できませんでした" {
		t.Fatalf("install error not surfaced: %+v", st)
	}
	if st.Version != "0.2.0" {
		t.Fatalf("version lost on error: %+v", st)
	}
}

func TestApplyUpdateEventIgnoresUnknownAndBadPayloads(t *testing.T) {
	st := UpdateStatus{State: string(updater.StateIdle)}
	if applyUpdateEvent(&st, "something:else", nil) {
		t.Fatal("unknown event reported a change")
	}
	if applyUpdateEvent(&st, updater.EventUpdateAvailable, "not a release") {
		t.Fatal("bad payload reported a change")
	}
	if applyUpdateEvent(&st, updater.EventDownloadProgress, "not progress") {
		t.Fatal("bad progress payload reported a change")
	}
}
