package main

import (
	"log"
	"time"

	"github.com/SousiOmine/Prisma/internal/core"
	"github.com/SousiOmine/Prisma/internal/watch"
)

// libraryChangedEvent tells the frontend that files in the active library
// changed outside the app, so its views can follow without a reload button.
const libraryChangedEvent = "prisma:library-changed"

// libraryWatchDelay is the quiet period before a burst of file system events
// triggers one rescan. Sync tools write many files at once.
const libraryWatchDelay = 600 * time.Millisecond

// androidPollInterval is how often the active library is rescanned on
// Android. Shared storage is mounted through FUSE, which does not deliver
// inotify events for writes made by other apps, so a timer stands in for the
// file watcher there.
const androidPollInterval = 3 * time.Second

// LibraryChange is the payload of "prisma:library-changed".
type LibraryChange struct {
	LibraryID        string `json:"libraryId"`
	Added            int    `json:"added"`
	Updated          int    `json:"updated"`
	Removed          int    `json:"removed"`
	NotebooksChanged bool   `json:"notebooksChanged"`
}

type libraryWatcher struct {
	libID string
	root  string
	w     *watch.Watcher
	poll  chan struct{}
}

// ensureLibraryWatch makes the file watcher follow libraryID. The watcher is
// replaced when another library becomes active.
func (s *AppService) ensureLibraryWatch(libraryID string) {
	info, err := s.core.OpenLibrary(libraryID)
	if err != nil {
		return
	}
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	if s.watch.current != nil && s.watch.current.libID == libraryID && s.watch.current.root == info.Path {
		return
	}
	s.stopWatchLocked()
	if isAndroid() {
		stop := make(chan struct{})
		s.watch.current = &libraryWatcher{libID: libraryID, root: info.Path, poll: stop}
		go s.pollLibraryWatch(libraryID, stop)
		return
	}
	w, err := watch.New(info.Path, libraryWatchDelay, func() {
		s.onLibraryFilesChanged(libraryID)
	})
	if err != nil {
		log.Printf("prisma: ライブラリの変更を監視できません: %v", err)
		return
	}
	s.watch.current = &libraryWatcher{libID: libraryID, root: info.Path, w: w}
}

// pollLibraryWatch rescans libraryID at a fixed interval until stop is closed.
func (s *AppService) pollLibraryWatch(libraryID string, stop <-chan struct{}) {
	t := time.NewTicker(androidPollInterval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.onLibraryFilesChanged(libraryID)
		}
	}
}

func (s *AppService) stopWatchLocked() {
	if s.watch.current != nil {
		if s.watch.current.w != nil {
			s.watch.current.w.Close()
		}
		if s.watch.current.poll != nil {
			close(s.watch.current.poll)
		}
		s.watch.current = nil
	}
}

// stopLibraryWatch stops watching when libraryID is no longer shown.
func (s *AppService) stopLibraryWatch(libraryID string) {
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	if s.watch.current != nil && s.watch.current.libID == libraryID {
		s.stopWatchLocked()
	}
}

// closeLibraryWatch stops the watcher when the app quits.
func (s *AppService) closeLibraryWatch() {
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	s.stopWatchLocked()
}

// onLibraryFilesChanged rescans the watched library and tells the frontend
// when the scan found anything the screen shows. It runs on the watcher
// goroutine.
func (s *AppService) onLibraryFilesChanged(libraryID string) {
	res, err := s.core.RefreshLibrary(libraryID)
	if err != nil {
		log.Printf("prisma: ライブラリの再読み込みに失敗しました: %v", err)
		return
	}
	if !res.Changed() {
		return
	}
	s.watch.mu.Lock()
	still := s.watch.current != nil && s.watch.current.libID == libraryID
	s.watch.mu.Unlock()
	if !still || s.app == nil {
		return
	}
	s.app.Event.Emit(libraryChangedEvent, LibraryChange{
		LibraryID:        libraryID,
		Added:            res.Added,
		Updated:          res.Updated,
		Removed:          res.Removed,
		NotebooksChanged: res.NotebooksChanged,
	})
}

// onClipSaved tells the frontend about a memo that the browser extension just
// added. The file watcher stays silent for that memo because ClipWeb already
// updated the index, so RefreshLibrary finds nothing new. Emitting the same
// event as the watcher makes the list follow even while the window is not in
// front. It runs on the bridge's HTTP handler goroutine.
func (s *AppService) onClipSaved(res core.WebClipResult) {
	if s.app == nil {
		return
	}
	// The frontend reloads notebooks and memos for this library on any
	// prisma:library-changed event, so only the library and the new memo
	// are reported.
	s.app.Event.Emit(libraryChangedEvent, LibraryChange{
		LibraryID: res.LibraryID,
		Added:     1,
	})
}
