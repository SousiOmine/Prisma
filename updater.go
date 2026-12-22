package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"

	"github.com/SousiOmine/Prisma/internal/release"
)

const (
	updaterRepository    = release.Repository
	updaterChecksumAsset = release.ChecksumAsset
	// updateEvent carries UpdateStatus snapshots to the frontend.
	updateEvent = "prisma:update"
	// updateCheckInterval is how often a running app looks for a new release.
	updateCheckInterval = 6 * time.Hour
)

// UpdateStatus is a snapshot of the in-app updater. It is sent to the
// frontend through the "prisma:update" event and returned by
// GetUpdateStatus. State uses the updater package's state names: idle,
// checking, up-to-date, available, downloading, verifying, installing,
// ready, error.
type UpdateStatus struct {
	CurrentVersion string `json:"currentVersion"`
	State          string `json:"state"`
	Version        string `json:"version,omitempty"`
	Notes          string `json:"notes,omitempty"`
	PublishedAt    string `json:"publishedAt,omitempty"`
	Size           int64  `json:"size,omitempty"`
	Progress       int    `json:"progress"`
	Error          string `json:"error,omitempty"`
}

// updatesSupported reports whether the in-app updater applies to this
// platform. It replaces a desktop executable in place; Android builds are
// APKs installed by the system, so update checks are off there.
func updatesSupported() bool {
	return !isAndroid()
}

// updaterAssetName is the release asset the in-app updater installs on a
// platform. A release also carries installer packages (.deb, .dmg, .exe) whose
// names contain the platform and architecture as well, so the updater looks
// for this archive by its exact name instead of a substring match.
func updaterAssetName(goos, arch string) string {
	switch goos {
	case "linux":
		return "prisma_linux_" + arch + ".tar.gz"
	case "windows":
		return "prisma_windows_" + arch + ".zip"
	case "darwin":
		return "prisma_darwin_" + arch + ".zip"
	}
	return ""
}

// matchUpdaterAsset returns the index of the updater archive in a release
// asset list, or -1 when the release has none for this platform.
func matchUpdaterAsset(req updater.CheckRequest, assets []github.ReleaseAsset) int {
	want := updaterAssetName(req.Platform, req.Arch)
	if want == "" {
		return -1
	}
	for i, a := range assets {
		if a.Name == want {
			return i
		}
	}
	return -1
}

// setupUpdater configures Wails' in-app updater against GitHub Releases of
// this repository. The release's SHA256SUMS sidecar is verified against the
// downloaded artifact. The built-in update window stays off; the frontend
// shows its own notice.
func (s *AppService) setupUpdater() error {
	if !updatesSupported() {
		return nil
	}
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	ghConfig := github.Config{
		Repository:    updaterRepository,
		ChecksumAsset: updaterChecksumAsset,
		AssetMatcher:  matchUpdaterAsset,
	}
	if base := strings.TrimSpace(os.Getenv("PRISMA_UPDATE_API_BASE")); base != "" {
		ghConfig.BaseURL = base
	}
	gh, err := github.New(ghConfig)
	if err != nil {
		return err
	}
	if err := s.app.Updater.Init(updater.Config{
		CurrentVersion: appVersion(),
		Providers:      []updater.Provider{gh},
		Window:         updater.WindowNone,
	}); err != nil {
		return err
	}
	s.updates.mu.Lock()
	s.updates.status = UpdateStatus{
		CurrentVersion: appVersion(),
		State:          string(s.app.Updater.State()),
	}
	s.updates.mu.Unlock()

	for _, name := range []string{
		updater.EventCheckStarted,
		updater.EventUpdateAvailable,
		updater.EventNoUpdate,
		updater.EventDownloadStarted,
		updater.EventDownloadProgress,
		updater.EventVerifying,
		updater.EventInstalling,
		updater.EventUpdateReady,
		updater.EventError,
	} {
		eventName := name
		s.app.Event.On(eventName, func(e *application.CustomEvent) {
			var data any
			if e != nil {
				data = e.Data
			}
			if info, ok := data.(updater.ErrorInfo); ok {
				log.Printf("prisma: 更新エラー (%s): %s", info.Stage, info.Message)
			}
			manual := s.updates.manual.Load()
			s.mutateUpdate(func(st *UpdateStatus) {
				applyUpdateEvent(st, eventName, data, manual)
			})
		})
	}
	return nil
}

// startUpdateChecks runs a background loop that looks for updates every
// updateCheckInterval. The frontend kicks off the first check after it has
// subscribed to update events.
func (s *AppService) startUpdateChecks() {
	if !updatesSupported() {
		return
	}
	go func() {
		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for range ticker.C {
			s.runUpdateFlow(false)
		}
	}()
}

// runUpdateFlow checks for a new release and, when one exists, downloads and
// verifies it. Only one flow runs at a time, and a flow that is already busy
// or waiting for a restart is left alone. manual is true when the user asked
// for the check: a failure of the check stage is then shown in the status.
func (s *AppService) runUpdateFlow(manual bool) {
	if !updatesSupported() || s.app == nil {
		return
	}
	if !s.updates.flow.TryLock() {
		return
	}
	if s.updaterBusy() {
		s.updates.flow.Unlock()
		return
	}
	s.updates.manual.Store(manual)
	s.finishUpdateFlow()
}

// finishUpdateFlow runs the updater while updateFlow is held and releases the
// lock when the flow ends.
func (s *AppService) finishUpdateFlow() {
	defer s.updates.flow.Unlock()
	if err := s.app.Updater.CheckAndInstall(context.Background()); err != nil {
		log.Printf("prisma: 更新確認: %v", err)
	}
}

// updaterBusy reports the updater states in which a new check must not
// start: a flow is running, or a verified update waits for a restart.
func (s *AppService) updaterBusy() bool {
	switch s.app.Updater.State() {
	case updater.StateChecking, updater.StateDownloading, updater.StateVerifying, updater.StateInstalling, updater.StateReady:
		return true
	}
	return false
}

// mutateUpdate applies fn to the status and emits the snapshot when it changed.
func (s *AppService) mutateUpdate(fn func(*UpdateStatus)) {
	s.updates.mu.Lock()
	before := s.updates.status
	fn(&s.updates.status)
	after := s.updates.status
	s.updates.mu.Unlock()
	if after != before && s.app != nil {
		s.app.Event.Emit(updateEvent, after)
	}
}

// GetUpdateStatus returns the latest update snapshot.
func (s *AppService) GetUpdateStatus() UpdateStatus {
	s.updates.mu.Lock()
	defer s.updates.mu.Unlock()
	return s.updates.status
}

// CheckForUpdates starts an update check in the background. When a newer
// release exists it is downloaded and verified automatically; changes arrive
// as "prisma:update" events. A failure of the check itself stays out of the
// status and is retried by the next periodic check.
func (s *AppService) CheckForUpdates() error {
	if !updatesSupported() {
		return nil
	}
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	go s.runUpdateFlow(false)
	return nil
}

// CheckForUpdatesManually starts the update check the user asked for. It
// returns at once; progress and the result arrive as "prisma:update" events.
// When the check fails, the status becomes error and keeps the message so
// the screen that started it can show the result. A background check stays
// silent on the same failure.
func (s *AppService) CheckForUpdatesManually() error {
	if !updatesSupported() {
		return nil
	}
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	if !s.updates.flow.TryLock() {
		return nil
	}
	if s.updaterBusy() {
		s.updates.flow.Unlock()
		return nil
	}
	s.updates.manual.Store(true)
	s.mutateUpdate(func(st *UpdateStatus) {
		st.State = string(updater.StateChecking)
		st.Version = ""
		st.Notes = ""
		st.PublishedAt = ""
		st.Size = 0
		st.Progress = 0
		st.Error = ""
	})
	go s.finishUpdateFlow()
	return nil
}

// RestartToUpdate replaces the application with the verified update and
// relaunches it. The caller should save pending edits first.
func (s *AppService) RestartToUpdate() error {
	if !updatesSupported() {
		return errors.New("この端末ではアプリ内更新に対応していません")
	}
	if s.app == nil {
		return errors.New("アプリがまだ起動していません")
	}
	if s.app.Updater.State() != updater.StateReady {
		return errors.New("更新の準備ができていません")
	}
	if err := s.app.Updater.Restart(context.Background()); err != nil {
		return fmt.Errorf("更新を適用できませんでした: %w", err)
	}
	return nil
}

// applyUpdateEvent folds one updater event into st and reports whether the
// snapshot changed. data is the event payload, nil when the event has none.
// manual is true when the user started the check: a check-stage failure is
// then kept in the status so the user sees why nothing was found.
func applyUpdateEvent(st *UpdateStatus, name string, data any, manual bool) bool {
	switch name {
	case updater.EventCheckStarted:
		st.State = string(updater.StateChecking)
		st.Version = ""
		st.Notes = ""
		st.PublishedAt = ""
		st.Size = 0
		st.Progress = 0
		st.Error = ""
		return true
	case updater.EventUpdateAvailable, updater.EventDownloadStarted:
		rel, ok := data.(*updater.Release)
		if !ok || rel == nil {
			return false
		}
		setRelease(st, rel)
		if name == updater.EventDownloadStarted {
			st.State = string(updater.StateDownloading)
			st.Progress = 0
		} else {
			st.State = string(updater.StateAvailable)
		}
		st.Error = ""
		return true
	case updater.EventNoUpdate:
		st.State = string(updater.StateUpToDate)
		st.Version = ""
		st.Notes = ""
		st.PublishedAt = ""
		st.Size = 0
		st.Progress = 0
		st.Error = ""
		return true
	case updater.EventDownloadProgress:
		p, ok := data.(updater.Progress)
		if !ok {
			return false
		}
		st.State = string(updater.StateDownloading)
		pct := 0
		if p.Total > 0 {
			pct = int(p.Written * 100 / p.Total)
		}
		if pct < 0 {
			pct = 0
		}
		if pct > 100 {
			pct = 100
		}
		st.Progress = pct
		return true
	case updater.EventVerifying:
		st.State = string(updater.StateVerifying)
		return true
	case updater.EventInstalling:
		st.State = string(updater.StateInstalling)
		return true
	case updater.EventUpdateReady:
		if rel, ok := data.(*updater.Release); ok && rel != nil {
			setRelease(st, rel)
		}
		st.State = string(updater.StateReady)
		st.Progress = 100
		st.Error = ""
		return true
	case updater.EventError:
		info, ok := data.(updater.ErrorInfo)
		if !ok {
			return false
		}
		if info.Stage == updater.StageCheck && !manual {
			// 起動時や定期確認の通信失敗は画面に出さず、静かにやり直す。
			if st.State == string(updater.StateChecking) {
				st.State = string(updater.StateIdle)
			}
			st.Error = ""
			return true
		}
		st.State = string(updater.StateError)
		st.Error = updateErrorMessage(info.Stage)
		return true
	}
	return false
}

func setRelease(st *UpdateStatus, rel *updater.Release) {
	st.Version = rel.Version
	st.Notes = rel.Notes
	st.Size = rel.Artifact.Size
	if rel.PublishedAt.IsZero() {
		st.PublishedAt = ""
	} else {
		st.PublishedAt = rel.PublishedAt.UTC().Format(time.RFC3339)
	}
}

func updateErrorMessage(stage updater.Stage) string {
	switch stage {
	case updater.StageDownload:
		return "更新をダウンロードできませんでした"
	case updater.StageVerify:
		return "更新ファイルを検証できませんでした"
	case updater.StageInstall:
		return "更新を適用できませんでした"
	default:
		return "更新を確認できませんでした"
	}
}
